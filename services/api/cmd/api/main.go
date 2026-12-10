// Command api runs the CyberDitto control plane.
//
// CD_ROLE picks what this process does (docs/adr/0019):
//
//	all     HTTP API and job worker in one process (default; one machine)
//	api     HTTP API only: stateless, run as many replicas as you like
//	worker  job worker only: twin builds and attack runs
//
// Every role shuts down gracefully on SIGTERM/SIGINT: the API stops taking
// requests and drains, the worker stops claiming and lets running jobs end.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/envelope"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/localscan"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/ollama"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/postgres"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/qemulab"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	appcontinuous "github.com/sshreyx1/cyberditto/services/api/internal/app/continuous"
	appcopilot "github.com/sshreyx1/cyberditto/services/api/internal/app/copilot"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appgaps "github.com/sshreyx1/cyberditto/services/api/internal/app/gaps"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	appjobs "github.com/sshreyx1/cyberditto/services/api/internal/app/jobs"
	appremediation "github.com/sshreyx1/cyberditto/services/api/internal/app/remediation"
	appreports "github.com/sshreyx1/cyberditto/services/api/internal/app/reports"
	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	apptwins "github.com/sshreyx1/cyberditto/services/api/internal/app/twins"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot/intent"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	transporthttp "github.com/sshreyx1/cyberditto/services/api/internal/transport/http"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	role := getenv("CD_ROLE", "all")
	if role != "all" && role != "api" && role != "worker" {
		slog.Error("unsupported CD_ROLE (all, api or worker)", "role", role)
		os.Exit(1)
	}
	runHTTP, runWorker := role != "worker", role != "api"

	addr := getenv("CD_API_ADDR", ":8080")
	databaseURL := os.Getenv("CD_APP_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = appDatabaseURLFromParts()
	}
	if databaseURL == "" {
		slog.Error("CD_APP_DATABASE_URL is required (the cyberditto_app role; see .env.example)")
		os.Exit(1)
	}
	// Secure by default: only an explicit CD_ENV=dev turns off Secure/
	// __Host- cookies and HSTS, so a deploy that forgets CD_ENV fails safe.
	env := getenv("CD_ENV", "prod")
	secure := env != "dev"
	var allowedOrigins []string
	for _, o := range strings.Split(getenv("CD_ALLOWED_ORIGINS", "http://localhost:3000"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowedOrigins = append(allowedOrigins, o)
		}
	}
	trustedProxies, err := transporthttp.ParseTrustedProxies(os.Getenv("CD_TRUSTED_PROXIES"))
	if err != nil {
		slog.Error("invalid CD_TRUSTED_PROXIES (comma-separated IPs or CIDRs)", "error", err)
		os.Exit(1)
	}
	snapshotKeys := loadSnapshotKeys(env)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, databaseURL)
	if err != nil {
		slog.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	auditRepo := postgres.NewAuditRepo(pool)
	if err := postgres.CheckAppRole(ctx, pool); err != nil {
		slog.Error("unsafe database role", "error", err)
		os.Exit(1)
	}

	// At most CD_HASH_SLOTS Argon2id hashes (~19 MiB each) run at once, so
	// a flood of sign-in attempts sheds load instead of exhausting memory.
	hasher := appiam.NewBoundedHasher(argon2.New(), envInt("CD_HASH_SLOTS", 4), 3*time.Second)
	iamSvc := appiam.NewService(postgres.NewIAMRepo(pool), auditRepo, hasher, token.New()).
		WithAPITokens(postgres.NewAPITokenRepo(pool)).
		WithSetupCode(setupCode(ctx, secure, role, pool)).
		WithPasskeys(postgres.NewPasskeyRepo(pool), passkeyRP(allowedOrigins))

	assetRepo := postgres.NewAssetRepo(pool).WithSnapshotKeys(snapshotKeys)
	assetsSvc := appassets.NewService(assetRepo, auditRepo).WithSignatures(postgres.NewSignatureRepo(pool))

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
		q, err := qemulab.NewWithTLS(getenv("CD_LAB_URL", "http://127.0.0.1:7070"), os.Getenv("CD_LAB_TOKEN"),
			getenv("CD_LAB_SIGNING_KEY_FILE", "./.secrets/lab-signing.key"),
			qemulab.TLSFiles{CA: os.Getenv("CD_LAB_CA_FILE"), Cert: os.Getenv("CD_LAB_CLIENT_CERT_FILE"), Key: os.Getenv("CD_LAB_CLIENT_KEY_FILE")},
			logger)
		if err != nil {
			slog.Error("lab provider", "error", err)
			os.Exit(1)
		}
		provider = q
	default:
		slog.Error("unsupported CD_LAB_PROVIDER (fake or qemu)", "provider", labProvider)
		os.Exit(1)
	}
	jobQueue := postgres.NewJobQueue(pool)
	twinsSvc := apptwins.NewService(twinRepo, assetRepo, provider, labProvider, auditRepo).WithJobs(jobQueue)

	catalog := atomic.Load()
	if ok, detail := catalog.Verified(); !ok {
		// Not fatal: the API still serves everything else, and preflight
		// refuses every run while the catalog is unverified.
		slog.Error("attack catalog failed verification; emulation runs will be refused", "detail", detail)
	}
	runRepo := postgres.NewRunRepo(pool)
	emulationSvc := appemulation.NewService(catalog, runRepo, twinRepo, provider, labProvider, auditRepo).WithJobs(jobQueue).WithBaselines(postgres.NewBaselineRepo(pool))
	assessmentRepo := postgres.NewAssessmentRepo(pool)
	assessmentsSvc := appassessments.NewService(assessmentRepo, assetRepo, twinRepo, auditRepo)
	gapsSvc := appgaps.NewService(assessmentRepo, twinRepo, runRepo)
	remediationSvc := appremediation.NewService(assessmentRepo, auditRepo).WithEvidence(twinRepo, runRepo)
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
		slog.Info("scanning this machine from the API is unavailable", "reason", reason)
	}
	// When the API runs in a container, the CyberDitto helper on the PC
	// performs the scans instead, authenticated by this key.
	helperKey := os.Getenv("CD_SCAN_HELPER_KEY")
	if helperKey != "" && len(helperKey) < 32 {
		slog.Error("CD_SCAN_HELPER_KEY must be at least 32 characters")
		os.Exit(1)
	}
	scansSvc := &appscans.Service{
		Queue:         postgres.NewScanQueue(pool),
		Assets:        assetsSvc,
		Assessments:   assessmentsSvc,
		Local:         scanner,
		HelperEnabled: helperKey != "",
		Logger:        logger,
	}

	// Scan schedules and standing re-test authorisations (docs/adr/0026).
	continuousSvc := &appcontinuous.Service{
		Repo: postgres.NewContinuousRepo(pool), Scans: scansSvc, Assets: assetRepo, Assessments: assessmentsSvc,
		Twins: twinRepo, Runs: runRepo, Starter: emulationSvc, Members: iamSvc, Audit: auditRepo, Logger: logger,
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
		Scans:          scansSvc,
		ScanHelperKey:  helperKey,
		CollectorPath:  collectorPath,
		ThisPCURL:      strings.TrimRight(os.Getenv("CD_THIS_PC_URL"), "/"),
		Ready:          pool.Ping,
		LoginThrottle:  postgres.NewLoginThrottle(pool),
		Continuous:     continuousSvc,
	})

	if !runHTTP {
		// A worker still answers health probes, on its own address.
		addr = getenv("CD_HEALTH_ADDR", ":8081")
		mux := http.NewServeMux()
		mux.Handle("GET /healthz", router)
		mux.Handle("GET /readyz", router)
		router = mux
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		// No WriteTimeout: run progress and Copilot answers are long-lived
		// server-sent event streams. Reads and idle keep-alives are bounded.
		ReadTimeout: 60 * time.Second,
		IdleTimeout: 120 * time.Second,
	}

	stop, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stopSignals()

	if runHTTP {
		// On Windows the API scans its own PC; elsewhere this returns.
		go scansSvc.RunLocal(stop)
	}

	workerDone := make(chan struct{})
	if runWorker {
		w := &appjobs.Worker{
			Queue: jobQueue,
			Handlers: map[string]appjobs.Handler{
				ports.JobTwinBuild:    apptwins.BuildJob{S: twinsSvc},
				ports.JobEmulationRun: appemulation.RunJob{S: emulationSvc},
			},
			Concurrency: envInt("CD_WORKER_CONCURRENCY", 4),
			Grace:       time.Duration(envInt("CD_WORKER_GRACE_SECONDS", 30)) * time.Second,
			Logger:      logger,
		}
		// Scheduled scans, their checks and "keep validating" re-runs. Due
		// rows are claimed in the database, so every worker can tick.
		scheduler := &appjobs.Periodic{Name: "continuous-validation", Every: time.Minute, Tick: continuousSvc.Tick, Logger: logger}
		schedulerDone := make(chan struct{})
		go func() { scheduler.Run(stop); close(schedulerDone) }()
		go func() { w.Run(stop); <-schedulerDone; close(workerDone) }()
	} else {
		close(workerDone)
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("starting cyberditto control plane", "role", role, "addr", addr, "secure_cookies", secure)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server exited", "error", err)
			os.Exit(1)
		}
	case <-stop.Done():
		slog.Info("shutting down", "role", role)
	}
	// Stop taking requests and let the ones in flight finish. Open event
	// streams end here; browsers reconnect to another replica and resume
	// from their last event.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelShutdown()
	_ = srv.Shutdown(shutdownCtx)
	<-workerDone
	// Runs started without the queue (none in this binary today) finish
	// their revert before the process exits.
	emulationSvc.Wait()
	slog.Info("stopped")
}

// passkeyRP is the WebAuthn relying party (ADR 0022). Its id is
// CD_WEBAUTHN_RP_ID, by default the host of the console's origin (the
// first of CD_ALLOWED_ORIGINS); passkeys work from every allowed origin on
// that host or its subdomains. Invalid configuration stops the API.
func passkeyRP(origins []string) *webauthn.RP {
	rpID := strings.ToLower(strings.TrimSpace(os.Getenv("CD_WEBAUTHN_RP_ID")))
	if rpID == "" {
		var err error
		if rpID, err = webauthn.DefaultRPID(origins); err != nil {
			slog.Error("cannot derive the passkey relying party id; set CD_WEBAUTHN_RP_ID", "error", err)
			os.Exit(1)
		}
	}
	rp, err := webauthn.New(webauthn.Config{RPID: rpID, RPName: "CyberDitto", Origins: origins, Timeout: appiam.PasskeyCeremonyTTL})
	if err != nil {
		slog.Error("invalid passkey configuration (CD_WEBAUTHN_RP_ID, CD_ALLOWED_ORIGINS)", "error", err)
		os.Exit(1)
	}
	if outside := webauthn.OriginsOutside(rpID, origins); len(outside) > 0 {
		slog.Warn("passkeys cannot be used from these allowed origins: they are not on the relying party id",
			"rp_id", rpID, "origins", outside)
	}
	return rp
}

// setupCode is the one-time code first-run setup requires, so whoever
// reaches a fresh public instance first cannot claim it. CD_SETUP_TOKEN
// sets it; otherwise, outside dev, a random one is generated at start and
// written to this process's log while the instance has no owner. In dev
// (localhost) no code is needed.
//
// A generated code belongs to one process. A worker serves no setup page,
// so it neither makes nor prints one. Several API replicas would each make
// their own, so set CD_SETUP_TOKEN when running more than one.
func setupCode(ctx context.Context, secure bool, role string, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) string {
	if v := os.Getenv("CD_SETUP_TOKEN"); v != "" {
		if len(v) < 16 || isPlaceholder(v) {
			slog.Error("CD_SETUP_TOKEN must be at least 16 random characters")
			os.Exit(1)
		}
		return v
	}
	if !secure || role == "worker" {
		return ""
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		slog.Error("generate setup code", "error", err)
		os.Exit(1)
	}
	code := hex.EncodeToString(b)
	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err == nil && users == 0 {
		slog.Warn("this instance has no owner yet: open the console and enter this one-time setup code", "setup_code", code)
		if role == "api" {
			slog.Warn("this code works only on this replica; with more than one API replica, set CD_SETUP_TOKEN instead")
		}
	}
	return code
}

// loadSnapshotKeys reads the snapshot key-encryption keys (docs/adr/0021).
// Outside dev and test the API refuses to start without one; in dev and
// test it stores new snapshots in plaintext and says so once.
func loadSnapshotKeys(env string) *envelope.Keyring {
	keys, err := envelope.FromEnv(os.Getenv)
	if err != nil {
		slog.Error("invalid snapshot encryption keys", "error", err)
		os.Exit(1)
	}
	if keys == nil {
		if envelope.Required(env) {
			slog.Error("snapshot encryption key required: set CD_SNAPSHOT_KEYS (k1:<openssl rand -base64 32>) or CD_SNAPSHOT_KEYS_FILE; see docs/deploy.md",
				"env", env)
			os.Exit(1)
		}
		slog.Warn("no snapshot encryption key configured: new snapshots are stored UNENCRYPTED (allowed only in dev and test); set CD_SNAPSHOT_KEYS to encrypt them",
			"env", env)
		return nil
	}
	slog.Info("snapshots are encrypted at rest", "primary_key_id", keys.PrimaryID())
	return keys
}

// appDatabaseURLFromParts builds the cyberditto_app connection from
// CD_DB_HOST, CD_DB_PORT, CD_DB_NAME and CD_APP_DB_PASSWORD, for hosts
// (Render) that hand out the database's parts but only the owner's full
// URL. TLS is required (CD_DB_SSLMODE, default require).
func appDatabaseURLFromParts() string {
	host, name, pw := os.Getenv("CD_DB_HOST"), os.Getenv("CD_DB_NAME"), os.Getenv("CD_APP_DB_PASSWORD")
	if host == "" || name == "" || pw == "" {
		return ""
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("cyberditto_app", pw),
		Host:     host + ":" + getenv("CD_DB_PORT", "5432"),
		Path:     "/" + name,
		RawQuery: "sslmode=" + url.QueryEscape(getenv("CD_DB_SSLMODE", "require")),
	}
	return u.String()
}

// isPlaceholder reports an example value left in a secret.
func isPlaceholder(v string) bool {
	return strings.Contains(strings.ToUpper(v), "CHANGE_ME") || strings.Contains(strings.ToLower(v), "changeme")
}

func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return n
	}
	return fallback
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
			KeepAlive:   time.Duration(envInt("CD_AI_KEEP_ALIVE_MINUTES", 30)) * time.Minute,
		})
		if err != nil {
			slog.Error("invalid local model configuration", "error", err)
			os.Exit(1)
		}
		slog.Info("Copilot using a local model", "url", getenv("CD_AI_LOCAL_URL", ollama.DefaultURL), "model", llm.Model())
		// Load the model now rather than on the first question, unless
		// memory is better left to twins (CD_AI_WARM=false).
		if v, err := strconv.ParseBool(getenv("CD_AI_WARM", "true")); err == nil && !v {
			return llm
		}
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
