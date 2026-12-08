// Command api runs the CyberDitto control-plane HTTP server.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/localscan"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/ollama"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/postgres"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/qemulab"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	appcopilot "github.com/sshreyx1/cyberditto/services/api/internal/app/copilot"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appgaps "github.com/sshreyx1/cyberditto/services/api/internal/app/gaps"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	appremediation "github.com/sshreyx1/cyberditto/services/api/internal/app/remediation"
	appreports "github.com/sshreyx1/cyberditto/services/api/internal/app/reports"
	apptwins "github.com/sshreyx1/cyberditto/services/api/internal/app/twins"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot/intent"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	transporthttp "github.com/sshreyx1/cyberditto/services/api/internal/transport/http"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	addr := getenv("CD_API_ADDR", ":8080")
	databaseURL := os.Getenv("CD_APP_DATABASE_URL")
	if databaseURL == "" {
		slog.Error("CD_APP_DATABASE_URL is required (the cyberditto_app role; see .env.example)")
		os.Exit(1)
	}
	secure := getenv("CD_ENV", "dev") != "dev"
	allowedOrigins := strings.Split(getenv("CD_ALLOWED_ORIGINS", "http://localhost:3000"), ",")
	trustedProxies, err := transporthttp.ParseTrustedProxies(os.Getenv("CD_TRUSTED_PROXIES"))
	if err != nil {
		slog.Error("invalid CD_TRUSTED_PROXIES (comma-separated IPs or CIDRs)", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		slog.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	auditRepo := postgres.NewAuditRepo(pool)
	iamSvc := appiam.NewService(postgres.NewIAMRepo(pool), auditRepo, argon2.New(), token.New()).
		WithAPITokens(postgres.NewAPITokenRepo(pool))

	assetRepo := postgres.NewAssetRepo(pool)
	assetsSvc := appassets.NewService(assetRepo, auditRepo)

	// CD_LAB_PROVIDER: "fake" (default; CI, demo mode, no VMs) or "qemu"
	// (real twins on QEMU/KVM through labd, docs/lab.md).
	labProvider := getenv("CD_LAB_PROVIDER", "fake")
	twinRepo := postgres.NewTwinRepo(pool)
	var provider ports.LabProvider
	switch labProvider {
	case "fake":
		// ExecDelay gives each (not-)executed test a visible duration so a
		// run's progress and the kill switch can be exercised from the console.
		provider = &fake.LabProvider{ExecDelay: 750 * time.Millisecond}
	case "qemu":
		q, err := qemulab.New(getenv("CD_LAB_URL", "http://127.0.0.1:7070"), os.Getenv("CD_LAB_TOKEN"),
			getenv("CD_LAB_SIGNING_KEY_FILE", "./.secrets/lab-signing.key"), logger)
		if err != nil {
			slog.Error("lab provider", "error", err)
			os.Exit(1)
		}
		provider = q
	default:
		slog.Error("unsupported CD_LAB_PROVIDER (fake or qemu)", "provider", labProvider)
		os.Exit(1)
	}
	twinsSvc := apptwins.NewService(twinRepo, assetRepo, provider, labProvider, auditRepo)

	catalog := atomic.Load()
	if ok, detail := catalog.Verified(); !ok {
		// Not fatal: the API still serves everything else, and preflight
		// refuses every run while the catalog is unverified.
		slog.Error("attack catalog failed verification; emulation runs will be refused", "detail", detail)
	}
	runRepo := postgres.NewRunRepo(pool)
	emulationSvc := appemulation.NewService(catalog, runRepo, twinRepo, provider, labProvider, auditRepo)
	assessmentRepo := postgres.NewAssessmentRepo(pool)
	assessmentsSvc := appassessments.NewService(assessmentRepo, assetRepo, twinRepo, auditRepo)
	gapsSvc := appgaps.NewService(assessmentRepo, twinRepo, runRepo)
	remediationSvc := appremediation.NewService(assessmentRepo, auditRepo)
	reportsSvc := appreports.NewService(gapsSvc, assetRepo, auditRepo)

	copilotSvc := appcopilot.NewService(appcopilot.Deps{
		Repo: postgres.NewCopilotRepo(pool), Audit: auditRepo, LLM: copilotLLM(), Classifier: intent.Load(),
		Assessments: assessmentsSvc, Gaps: gapsSvc, Remediation: remediationSvc,
		Runs: emulationSvc, Twins: twinsSvc, Assets: assetsSvc, Catalog: catalog, Starter: emulationSvc,
	}, copilotConfig())

	// "Scan this PC": the collector, run elevated after the person at this
	// machine approves the Windows prompt. Off with CD_LOCAL_SCAN=false.
	collectorPath := localscan.FindCollector(os.Getenv("CD_COLLECTOR_PATH"))
	scanner := localscan.Scanner{
		CollectorPath: collectorPath,
		DataDir:       getenv("CD_DATA_DIR", ".data"),
		Disabled:      os.Getenv("CD_LOCAL_SCAN") == "false",
	}
	if ok, reason := scanner.Available(); !ok {
		slog.Info("scan this PC unavailable", "reason", reason)
	}

	router := transporthttp.NewRouter(transporthttp.Deps{
		IAM:            iamSvc,
		Assets:         assetsSvc,
		Twins:          twinsSvc,
		Assessments:    assessmentsSvc,
		Emulation:      emulationSvc,
		Gaps:           gapsSvc,
		Remediation:    remediationSvc,
		Reports:        reportsSvc,
		Copilot:        copilotSvc,
		Secure:         secure,
		AllowedOrigins: allowedOrigins,
		TrustedProxies: trustedProxies,
		LocalScan:      scanner,
		CollectorPath:  collectorPath,
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		// No WriteTimeout: run progress and Copilot answers are long-lived
		// server-sent event streams. Reads and idle keep-alives are bounded.
		ReadTimeout: 60 * time.Second,
		IdleTimeout: 120 * time.Second,
	}

	slog.Info("starting cyberditto control plane", "addr", addr, "secure_cookies", secure)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// copilotConfig reads the Copilot's switches (docs/adr/0015). It is off
// unless CD_AI_ENABLED=true.
func copilotConfig() appcopilot.Config {
	cfg := appcopilot.Config{Enabled: envBool("CD_AI_ENABLED")}
	if n, err := strconv.Atoi(os.Getenv("CD_AI_DAILY_TOKEN_BUDGET")); err == nil && n > 0 {
		cfg.DailyTokenBudget = n
	}
	if n, err := strconv.Atoi(os.Getenv("CD_AI_TIMEOUT_SECONDS")); err == nil && n > 0 {
		cfg.Timeout = time.Duration(n) * time.Second
	}
	if cfg.Enabled {
		if ok, detail := intent.Load().Verified(); !ok {
			slog.Error("Copilot intent model failed verification; messages will be refused", "detail", detail)
		}
	}
	return cfg
}

// copilotLLM returns the local model, or nil for the template narrator.
// Only a local Ollama is supported: no hosted API is ever called.
func copilotLLM() ports.LLM {
	if !envBool("CD_AI_ENABLED") {
		return nil
	}
	switch p := getenv("CD_AI_PROVIDER", "local"); p {
	case "off":
		slog.Info("Copilot enabled with the template narrator only (CD_AI_PROVIDER=off)")
		return nil
	case "local":
		llm, err := ollama.New(ollama.Config{
			URL:         getenv("CD_AI_LOCAL_URL", ollama.DefaultURL),
			Model:       getenv("CD_AI_MODEL", ollama.DefaultModel),
			AllowRemote: envBool("CD_AI_ALLOW_REMOTE_LLM"),
		})
		if err != nil {
			slog.Error("invalid local model configuration", "error", err)
			os.Exit(1)
		}
		slog.Info("Copilot using a local model", "url", getenv("CD_AI_LOCAL_URL", ollama.DefaultURL), "model", llm.Model())
		// Load the model now rather than on the first question.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if err := llm.Warm(ctx); err != nil {
				slog.Info("local model warm-up skipped", "error", err)
			}
		}()
		return llm
	default:
		slog.Error("unsupported CD_AI_PROVIDER (local or off)", "provider", p)
		os.Exit(1)
		return nil
	}
}

func envBool(key string) bool {
	v, _ := strconv.ParseBool(os.Getenv(key))
	return v
}
