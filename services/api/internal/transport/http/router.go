// Package http wires HTTP transport adapters to application use cases.
// It must not contain business logic (see docs/MASTER_PLAN.md §5.3).
package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"time"

	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	appcontinuous "github.com/sshreyx1/cyberditto/services/api/internal/app/continuous"
	appcopilot "github.com/sshreyx1/cyberditto/services/api/internal/app/copilot"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appgaps "github.com/sshreyx1/cyberditto/services/api/internal/app/gaps"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	appremediation "github.com/sshreyx1/cyberditto/services/api/internal/app/remediation"
	appreports "github.com/sshreyx1/cyberditto/services/api/internal/app/reports"
	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	apptwins "github.com/sshreyx1/cyberditto/services/api/internal/app/twins"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// maxRequestBodyBytes caps JSON request bodies (docs/MASTER_PLAN.md §6.3:
// "request size/time limits"). Snapshot uploads get asset.MaxDocumentBytes
// instead (see bodyLimit).
const maxRequestBodyBytes = 1 << 20 // 1 MiB

// authRateLimit bounds setup/login attempts per caller IP
// (docs/MASTER_PLAN.md §6.3, docs/PROGRESS.md's "Phase 1 next action" item).
// 10 attempts per minute is generous enough for a real user who mistypes a
// password a few times, tight enough to make online password guessing or
// setup-race attempts expensive.
const (
	authRateLimitAttempts = 10
	authRateLimitWindow   = time.Minute
)

// Deps are the application services the HTTP transport depends on. Deps
// hold ports/app-layer types only — no adapters are constructed here
// (docs/MASTER_PLAN.md §5.1: transport depends on app, not on adapters).
type Deps struct {
	IAM            *appiam.Service
	Assets         *appassets.Service
	Twins          *apptwins.Service
	Assessments    *appassessments.Service
	Emulation      *appemulation.Service
	Gaps           *appgaps.Service
	Remediation    *appremediation.Service
	Reports        *appreports.Service
	Copilot        *appcopilot.Service // nil or disabled: Copilot routes 404, status says disabled
	Secure         bool                // true in prod (HTTPS); controls cookie Secure/__Host- and HSTS
	AllowedOrigins []string
	// Scans runs "Scan this PC" in the background (nil: not offered).
	// ScanHelperKey lets the helper on the PC claim scans (CD_SCAN_HELPER_KEY;
	// empty: no helper routes). CollectorPath is served to other machines.
	Scans         *appscans.Service
	ScanHelperKey string
	CollectorPath string
	// ThisPCURL: where a collector on this PC uploads (CD_THIS_PC_URL).
	ThisPCURL string
	// TrustedProxies are reverse proxies whose X-Forwarded-For is believed
	// (CD_TRUSTED_PROXIES); empty means use the TCP peer address only.
	TrustedProxies []netip.Prefix
	// Ready reports whether this process can serve traffic (its database
	// answers); /readyz returns 503 while it can't, so a load balancer
	// sends requests elsewhere. Nil means always ready.
	Ready func(context.Context) error
	// LoginThrottle counts failed sign-ins across replicas; nil keeps the
	// count in this process only.
	LoginThrottle ports.LoginThrottle
	// Continuous runs scan schedules and standing re-test authorisations
	// (docs/adr/0026); nil: those routes answer 404.
	Continuous *appcontinuous.Service
}

// NewRouter builds the control-plane's HTTP routes.
func NewRouter(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(deps.Ready))

	// One per-IP budget shared by setup and login (alternating between them
	// gains nothing), plus a per-account budget on login, so guessing one
	// account's password from many addresses is bounded too.
	throttle := deps.LoginThrottle
	if throttle == nil {
		throttle = &memoryThrottle{}
	}
	auth := &authHandlers{svc: deps.IAM, secure: deps.Secure, throttle: throttle, trustedProxies: deps.TrustedProxies}
	authLimiter := newRateLimiter(authRateLimitAttempts, authRateLimitWindow)
	mux.HandleFunc("GET /api/v1/auth/setup-status", handleSetupStatus(deps.IAM))
	mux.HandleFunc("POST /api/v1/auth/setup", rateLimit(authLimiter, deps.TrustedProxies, auth.setup))
	mux.HandleFunc("POST /api/v1/auth/login", rateLimit(authLimiter, deps.TrustedProxies, auth.login))
	mux.HandleFunc("POST /api/v1/auth/logout", auth.logout)
	mux.Handle("GET /api/v1/me", requireAuth(http.HandlerFunc(auth.me)))

	// Password change, members and invite links. Changing a password and
	// managing members need a signed-in session (the app layer refuses an
	// API token); opening and accepting an invite link is public and
	// shares the sign-in rate limit.
	mh := &memberHandlers{svc: deps.IAM, secure: deps.Secure}
	mux.Handle("POST /api/v1/me/password", requireAuth(rateLimit(authLimiter, deps.TrustedProxies, mh.changePassword)))
	mux.Handle("GET /api/v1/members", requireCapability(iam.CapViewWorkspace)(http.HandlerFunc(mh.list)))
	mux.Handle("PATCH /api/v1/members/{user_id}", requireCapability(iam.CapManageMembers)(http.HandlerFunc(mh.update)))
	mux.Handle("DELETE /api/v1/members/{user_id}", requireCapability(iam.CapManageMembers)(http.HandlerFunc(mh.remove)))
	mux.Handle("POST /api/v1/invites", requireCapability(iam.CapManageMembers)(http.HandlerFunc(mh.createInvite)))
	mux.Handle("DELETE /api/v1/invites/{id}", requireCapability(iam.CapManageMembers)(http.HandlerFunc(mh.revokeInvite)))
	mux.HandleFunc("POST /api/v1/invites/lookup", rateLimit(authLimiter, deps.TrustedProxies, mh.lookupInvite))
	mux.HandleFunc("POST /api/v1/invites/accept", rateLimit(authLimiter, deps.TrustedProxies, mh.acceptInvite))

	// Passkeys (ADR 0022): managed from a signed-in session only (the app
	// layer refuses an API token); signing in with one is public and
	// shares the sign-in rate limit, as do the registration steps.
	pk := &passkeyHandlers{svc: deps.IAM, secure: deps.Secure}
	mux.Handle("GET /api/v1/me/passkeys", requireAuth(http.HandlerFunc(pk.list)))
	mux.Handle("POST /api/v1/me/passkeys/register/begin", requireAuth(rateLimit(authLimiter, deps.TrustedProxies, pk.registerBegin)))
	mux.Handle("POST /api/v1/me/passkeys/register/finish", requireAuth(rateLimit(authLimiter, deps.TrustedProxies, pk.registerFinish)))
	mux.Handle("DELETE /api/v1/me/passkeys/{id}", requireAuth(http.HandlerFunc(pk.remove)))
	mux.HandleFunc("POST /api/v1/auth/passkey/begin", rateLimit(authLimiter, deps.TrustedProxies, pk.loginBegin))
	mux.HandleFunc("POST /api/v1/auth/passkey/finish", rateLimit(authLimiter, deps.TrustedProxies, pk.loginFinish))

	as := &assetHandlers{svc: deps.Assets, assessments: deps.Assessments}
	mux.Handle("POST /api/v1/assets", requireCapability(iam.CapManageAssets)(http.HandlerFunc(as.create)))
	mux.Handle("GET /api/v1/assets", requireCapability(iam.CapViewAssets)(http.HandlerFunc(as.list)))
	mux.Handle("GET /api/v1/assets/{id}", requireCapability(iam.CapViewAssets)(http.HandlerFunc(as.get)))
	mux.Handle("PATCH /api/v1/assets/{id}", requireCapability(iam.CapManageAssets)(http.HandlerFunc(as.rename)))
	mux.Handle("DELETE /api/v1/assets/{id}", requireCapability(iam.CapManageAssets)(http.HandlerFunc(as.delete)))
	mux.Handle("POST /api/v1/assets/{id}/snapshots", requireCapability(iam.CapUploadSnapshots)(http.HandlerFunc(as.uploadSnapshot)))
	mux.Handle("GET /api/v1/assets/{id}/snapshots", requireCapability(iam.CapViewAssets)(http.HandlerFunc(as.listSnapshots)))
	mux.Handle("POST /api/v1/assets/{id}/snapshots/{snapshot_id}/trust-key", requireCapability(iam.CapTrustSigningKeys)(http.HandlerFunc(as.trustKey)))
	mux.Handle("GET /api/v1/snapshots/{id}", requireCapability(iam.CapViewAssets)(http.HandlerFunc(as.getSnapshot)))

	sc := &scanHandlers{svc: deps.Scans, helperKey: deps.ScanHelperKey, collectorPath: deps.CollectorPath, thisPCURL: deps.ThisPCURL}
	mux.Handle("GET /api/v1/scan/status", requireCapability(iam.CapViewAssets)(http.HandlerFunc(sc.status)))
	mux.Handle("POST /api/v1/assets/{id}/scan-local", requireCapability(iam.CapManageAssets)(http.HandlerFunc(sc.scanLocal)))
	mux.Handle("GET /api/v1/scans", requireCapability(iam.CapViewAssets)(http.HandlerFunc(sc.list)))
	mux.Handle("GET /api/v1/scans/{id}", requireCapability(iam.CapViewAssets)(http.HandlerFunc(sc.get)))
	// The helper authenticates with its own key, not a session or token.
	mux.HandleFunc("POST /api/v1/scan-helper/claim", sc.helperClaim)
	mux.HandleFunc("POST /api/v1/scan-helper/scans/{id}/result", sc.helperResult)
	mux.HandleFunc("POST /api/v1/scan-helper/scans/{id}/fail", sc.helperFail)
	mux.Handle("GET /api/v1/collector/download", requireCapability(iam.CapUploadSnapshots)(http.HandlerFunc(sc.collector)))

	ah := &assessmentHandlers{svc: deps.Assessments}
	mux.Handle("POST /api/v1/assessments", requireCapability(iam.CapRunAssessment)(http.HandlerFunc(ah.run)))
	mux.Handle("GET /api/v1/assessments", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(ah.list)))
	mux.Handle("GET /api/v1/assessments/{id}", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(ah.get)))
	mux.Handle("GET /api/v1/assessments/{id}/diff", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(ah.diff)))
	gh := &gapHandlers{svc: deps.Gaps}
	mux.Handle("GET /api/v1/assessments/{id}/gaps", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(gh.forAssessment)))
	rh := &remediationHandlers{svc: deps.Remediation}
	mux.Handle("GET /api/v1/assessments/{id}/remediation", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(rh.plan)))
	mux.Handle("GET /api/v1/assessments/{id}/remediation.ps1", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(rh.script)))
	rp := &reportHandlers{svc: deps.Reports}
	mux.Handle("GET /api/v1/assessments/{id}/report", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(rp.export)))
	mux.Handle("GET /api/v1/assets/{id}/assessments", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(ah.listForAsset)))
	mux.Handle("GET /api/v1/controls", requireCapability(iam.CapViewAssessments)(http.HandlerFunc(ah.controls)))

	em := &emulationHandlers{svc: deps.Emulation}
	mux.Handle("GET /api/v1/attack/catalog", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(em.catalog)))
	mux.Handle("POST /api/v1/runs", requireCapability(iam.CapRunEmulation)(http.HandlerFunc(em.start)))
	mux.Handle("GET /api/v1/runs", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(em.list)))
	mux.Handle("GET /api/v1/runs/{id}", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(em.get)))
	mux.Handle("POST /api/v1/runs/{id}/abort", requireCapability(iam.CapRunEmulation)(http.HandlerFunc(em.abort)))

	tw := &twinHandlers{svc: deps.Twins}
	mux.Handle("POST /api/v1/twins", requireCapability(iam.CapManageTwins)(http.HandlerFunc(tw.create)))
	mux.Handle("GET /api/v1/twins", requireCapability(iam.CapViewTwins)(http.HandlerFunc(tw.list)))
	mux.Handle("GET /api/v1/twins/{id}", requireCapability(iam.CapViewTwins)(http.HandlerFunc(tw.get)))
	mux.Handle("PATCH /api/v1/twins/{id}", requireCapability(iam.CapManageTwins)(http.HandlerFunc(tw.rename)))
	mux.Handle("GET /api/v1/twins/{id}/events", requireCapability(iam.CapViewTwins)(http.HandlerFunc(tw.events)))
	mux.Handle("POST /api/v1/twins/{id}/start", requireCapability(iam.CapManageTwins)(http.HandlerFunc(tw.start)))
	mux.Handle("POST /api/v1/twins/{id}/stop", requireCapability(iam.CapManageTwins)(http.HandlerFunc(tw.stop)))
	mux.Handle("POST /api/v1/twins/{id}/destroy", requireCapability(iam.CapManageTwins)(http.HandlerFunc(tw.destroy)))

	// API tokens are minted and revoked only from a signed-in session
	// (the app layer refuses a token acting on tokens; tokens:manage is
	// also outside the read scope).
	tk := &tokenHandlers{svc: deps.IAM}
	mux.Handle("POST /api/v1/tokens", requireCapability(iam.CapManageTokens)(http.HandlerFunc(tk.create)))
	mux.Handle("GET /api/v1/tokens", requireCapability(iam.CapManageTokens)(http.HandlerFunc(tk.list)))
	mux.Handle("DELETE /api/v1/tokens/{id}", requireCapability(iam.CapManageTokens)(http.HandlerFunc(tk.revoke)))

	// Ditto Copilot (docs/adr/0015). Proposing a run needs only
	// copilot:use because it starts nothing; deciding one needs the same
	// approver-gated emulation:run as POST /api/v1/runs.
	cp := &copilotHandlers{svc: deps.Copilot}
	useCopilot := func(h http.HandlerFunc) http.Handler {
		return cp.requireCopilot(requireCapability(iam.CapUseCopilot)(h))
	}
	decideRun := func(h http.HandlerFunc) http.Handler {
		return cp.requireCopilot(requireCapability(iam.CapRunEmulation)(h))
	}
	mux.Handle("GET /api/v1/copilot/status", requireCapability(iam.CapUseCopilot)(http.HandlerFunc(cp.status)))
	mux.Handle("POST /api/v1/copilot/threads", useCopilot(cp.createThread))
	mux.Handle("GET /api/v1/copilot/threads", useCopilot(cp.listThreads))
	mux.Handle("GET /api/v1/copilot/threads/{id}", useCopilot(cp.getThread))
	mux.Handle("POST /api/v1/copilot/threads/{id}/messages", useCopilot(cp.sendMessage))
	mux.Handle("POST /api/v1/copilot/approvals/{id}/approve", decideRun(cp.approve))
	mux.Handle("POST /api/v1/copilot/approvals/{id}/deny", decideRun(cp.deny))

	// Public detection rules replayed on a run's evidence, and time to
	// alert (docs/adr/0025).
	dh := newDetectionHandlers(deps.Emulation)
	mux.Handle("GET /api/v1/runs/{id}/detections", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(dh.forRun)))
	// Scan schedules, proven fixes and standing authorisations.
	registerContinuousRoutes(mux, deps)
	// "Test a baseline" (docs/adr/0028). Proposing one (templates or an
	// upload, parsed and checked, never executed) needs twins:manage;
	// approving an upload and applying a baseline to a twin need the same
	// approver-gated emulation:run as any other run.
	bl := &baselineHandlers{svc: deps.Emulation}
	mux.Handle("GET /api/v1/baselines/templates", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.templates)))
	mux.Handle("GET /api/v1/baselines", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.list)))
	mux.Handle("POST /api/v1/baselines", requireCapability(iam.CapManageTwins)(http.HandlerFunc(bl.create)))
	mux.Handle("GET /api/v1/baselines/regression-pack", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.regressionPack)))
	mux.Handle("GET /api/v1/baselines/{id}", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.get)))
	mux.Handle("POST /api/v1/baselines/{id}/approve", requireCapability(iam.CapRunEmulation)(http.HandlerFunc(bl.approve)))
	mux.Handle("POST /api/v1/baselines/{id}/validations", requireCapability(iam.CapRunEmulation)(http.HandlerFunc(bl.validate)))
	mux.Handle("GET /api/v1/baselines/validations", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.listValidations)))
	mux.Handle("GET /api/v1/baselines/validations/{run_id}", requireCapability(iam.CapViewEmulation)(http.HandlerFunc(bl.getValidation)))

	var handler http.Handler = mux
	handler = sessionAuth(deps.IAM, deps.Secure)(handler)
	handler = csrfOriginCheck(deps.AllowedOrigins)(handler)
	handler = limitRequestBody(handler)
	handler = securityHeaders(deps.Secure)(handler)
	handler = accessLog(deps.TrustedProxies)(handler)
	handler = cors(deps.AllowedOrigins)(handler)
	return handler
}

func limitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit(r))
		next.ServeHTTP(w, r)
	})
}

// bodyLimit is the one place a route gets a larger body cap than the
// default: snapshot uploads (POST /api/v1/assets/{id}/snapshots).
func bodyLimit(r *http.Request) int64 {
	if r.Method == http.MethodPost && (strings.HasPrefix(r.URL.Path, "/api/v1/assets/") && strings.HasSuffix(r.URL.Path, "/snapshots") ||
		strings.HasPrefix(r.URL.Path, "/api/v1/scan-helper/scans/") && strings.HasSuffix(r.URL.Path, "/result")) {
		return asset.MaxDocumentBytes
	}
	return maxRequestBodyBytes
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(domain.NewHealth())
}

// handleReadyz is the readiness probe: /healthz says the process is alive,
// /readyz that it can do useful work. It reveals nothing beyond yes or no.
func handleReadyz(ready func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := ready(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"unavailable"}`))
				return
			}
		}
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	}
}

// handleSetupStatus lets the web app decide whether to show the first-run
// wizard or the login page, without needing a session.
func handleSetupStatus(svc *appiam.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		initialized, err := svc.IsInitialized(r.Context())
		if err != nil {
			serverError(w, err, "setup status check failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"initialized": initialized, "setup_code_required": !initialized && svc.SetupCodeRequired()})
	}
}
