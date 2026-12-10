package http

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// routeCase is one capability-gated route. Path placeholders {id} are
// filled with a random UUID: authorisation runs before the handler looks
// anything up, so a forbidden role gets 403 regardless, and an allowed
// role gets whatever the handler returns (400/404/…) — anything but 403.
type routeCase struct {
	method, path string
	capability   iam.Capability
}

// authzRoutes must list every capability-gated route registered in
// NewRouter; add a row whenever a gated route is added. The capability
// column is restated here on purpose rather than read from the router, so
// a route wired to the wrong capability shows up as a failing cell.
var authzRoutes = []routeCase{
	{http.MethodPost, "/api/v1/assets", iam.CapManageAssets},
	{http.MethodGet, "/api/v1/assets", iam.CapViewAssets},
	{http.MethodGet, "/api/v1/assets/{id}", iam.CapViewAssets},
	{http.MethodPatch, "/api/v1/assets/{id}", iam.CapManageAssets},
	{http.MethodPost, "/api/v1/assets/{id}/snapshots", iam.CapManageAssets},
	{http.MethodGet, "/api/v1/assets/{id}/snapshots", iam.CapViewAssets},
	{http.MethodPost, "/api/v1/assets/{id}/snapshots/{id}/trust-key", iam.CapTrustSigningKeys},
	{http.MethodGet, "/api/v1/snapshots/{id}", iam.CapViewAssets},
	{http.MethodPost, "/api/v1/assessments", iam.CapRunAssessment},
	{http.MethodGet, "/api/v1/assessments", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}/diff", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}/gaps", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}/remediation", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}/remediation.ps1", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assessments/{id}/report", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/assets/{id}/assessments", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/controls", iam.CapViewAssessments},
	{http.MethodGet, "/api/v1/attack/catalog", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/runs", iam.CapRunEmulation},
	{http.MethodGet, "/api/v1/runs", iam.CapViewEmulation},
	{http.MethodGet, "/api/v1/runs/{id}", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/runs/{id}/abort", iam.CapRunEmulation},
	{http.MethodGet, "/api/v1/runs/{id}/detections", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/twins", iam.CapManageTwins},
	{http.MethodGet, "/api/v1/twins", iam.CapViewTwins},
	{http.MethodGet, "/api/v1/twins/{id}", iam.CapViewTwins},
	{http.MethodGet, "/api/v1/twins/{id}/events", iam.CapViewTwins},
	{http.MethodPost, "/api/v1/twins/{id}/start", iam.CapManageTwins},
	{http.MethodPost, "/api/v1/twins/{id}/stop", iam.CapManageTwins},
	{http.MethodPost, "/api/v1/twins/{id}/destroy", iam.CapManageTwins},
	{http.MethodPost, "/api/v1/tokens", iam.CapManageTokens},
	{http.MethodGet, "/api/v1/tokens", iam.CapManageTokens},
	{http.MethodDelete, "/api/v1/tokens/{id}", iam.CapManageTokens},
	{http.MethodGet, "/api/v1/members", iam.CapViewWorkspace},
	{http.MethodPatch, "/api/v1/members/{id}", iam.CapManageMembers},
	{http.MethodDelete, "/api/v1/members/{id}", iam.CapManageMembers},
	{http.MethodPost, "/api/v1/invites", iam.CapManageMembers},
	{http.MethodDelete, "/api/v1/invites/{id}", iam.CapManageMembers},
	{http.MethodGet, "/api/v1/copilot/status", iam.CapUseCopilot},
	{http.MethodPost, "/api/v1/copilot/threads", iam.CapUseCopilot},
	{http.MethodGet, "/api/v1/copilot/threads", iam.CapUseCopilot},
	{http.MethodGet, "/api/v1/copilot/threads/{id}", iam.CapUseCopilot},
	{http.MethodPost, "/api/v1/copilot/threads/{id}/messages", iam.CapUseCopilot},
	{http.MethodPost, "/api/v1/copilot/approvals/{id}/approve", iam.CapRunEmulation},
	{http.MethodPost, "/api/v1/copilot/approvals/{id}/deny", iam.CapRunEmulation},
	{http.MethodGet, "/api/v1/assets/{id}/scan-schedule", iam.CapViewAssets},
	{http.MethodPut, "/api/v1/assets/{id}/scan-schedule", iam.CapManageAssets},
	{http.MethodDelete, "/api/v1/assets/{id}/scan-schedule", iam.CapManageAssets},
	{http.MethodGet, "/api/v1/assets/{id}/proven-fixes", iam.CapViewEmulation},
	{http.MethodGet, "/api/v1/standing-authorisations", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/standing-authorisations", iam.CapRunEmulation},
	{http.MethodPost, "/api/v1/standing-authorisations/{id}/revoke", iam.CapRunEmulation},
	{http.MethodGet, "/api/v1/baselines/templates", iam.CapViewEmulation},
	{http.MethodGet, "/api/v1/baselines", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/baselines", iam.CapManageTwins},
	{http.MethodGet, "/api/v1/baselines/{id}", iam.CapViewEmulation},
	{http.MethodPost, "/api/v1/baselines/{id}/approve", iam.CapRunEmulation},
	{http.MethodPost, "/api/v1/baselines/{id}/validations", iam.CapRunEmulation},
	{http.MethodGet, "/api/v1/baselines/validations", iam.CapViewEmulation},
	{http.MethodGet, "/api/v1/baselines/validations/{id}", iam.CapViewEmulation},
}

// TestAuthZMatrix is the HTTP-level "every route × every role" matrix
// (docs/MASTER_PLAN.md §6.2, §9.4), driven through the real middleware
// chain so it also catches a route wired to the wrong capability. The
// expected outcome per cell comes from iam.Can, whose own table is pinned
// separately by internal/domain/iam's TestAuthZMatrix.
func TestAuthZMatrix(t *testing.T) {
	for _, role := range []iam.Role{iam.RoleOwner, iam.RoleAdmin, iam.RoleAnalyst, iam.RoleViewer} {
		for _, approver := range []bool{true, false} {
			router, cookies := setupAs(t, role, approver)
			m := iam.Membership{Role: role, Approver: approver}
			for _, rc := range authzRoutes {
				path := strings.ReplaceAll(rc.path, "{id}", uuid.NewString())
				var rec = doRaw(t, router, rc.method, path, []byte(`{}`), nil, cookies)
				allowed := rec.Code != http.StatusForbidden
				if want := iam.Can(m, rc.capability); allowed != want {
					t.Errorf("role=%s approver=%v %s %s: status %d (allowed=%v), want allowed=%v",
						role, approver, rc.method, rc.path, rec.Code, allowed, want)
				}
			}
		}
	}
}

// TestAuthZMatrix_UnauthenticatedGetsUnauthorized: no session → 401 on
// every gated route, never 403 or a handler response.
func TestAuthZMatrix_UnauthenticatedGetsUnauthorized(t *testing.T) {
	router, _ := setupAs(t, iam.RoleOwner, true)
	for _, rc := range authzRoutes {
		path := strings.ReplaceAll(rc.path, "{id}", uuid.NewString())
		if rec := doRaw(t, router, rc.method, path, []byte(`{}`), nil, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: status %d, want 401", rc.method, rc.path, rec.Code)
		}
	}
}

// TestAuthZMatrix_ReadScopedToken drives every gated route with a
// read-scoped API token instead of a session: only the view capabilities
// the role grants get through; everything else (including minting more
// tokens, the Copilot and deciding runs) is 403.
func TestAuthZMatrix_ReadScopedToken(t *testing.T) {
	for _, role := range []iam.Role{iam.RoleOwner, iam.RoleViewer} {
		router, cookies := setupAs(t, role, true)
		tok := createAPIToken(t, router, cookies)
		m := iam.Membership{Role: role, Approver: true}
		for _, rc := range authzRoutes {
			path := strings.ReplaceAll(rc.path, "{id}", uuid.NewString())
			rec := doRaw(t, router, rc.method, path, []byte(`{}`), map[string]string{"Authorization": "Bearer " + tok}, nil)
			allowed := rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized
			if want := iam.CanScoped(m, iam.ScopeRead, rc.capability); allowed != want {
				t.Errorf("role=%s token %s %s: status %d (allowed=%v), want allowed=%v", role, rc.method, rc.path, rec.Code, allowed, want)
			}
		}
	}
}

// sessionRoutes are open to every role but only from a signed-in browser
// session: a user's own credentials (password, passkeys). An API token
// gets 403 whatever its owner's role, no session gets 401.
var sessionRoutes = []struct{ method, path string }{
	{http.MethodPost, "/api/v1/me/password"},
	{http.MethodGet, "/api/v1/me/passkeys"},
	{http.MethodPost, "/api/v1/me/passkeys/register/begin"},
	{http.MethodPost, "/api/v1/me/passkeys/register/finish"},
	{http.MethodDelete, "/api/v1/me/passkeys/{id}"},
}

func TestAuthZMatrix_SessionOnlyRoutes(t *testing.T) {
	for _, role := range []iam.Role{iam.RoleOwner, iam.RoleAdmin, iam.RoleAnalyst, iam.RoleViewer} {
		router, cookies := setupAs(t, role, false)
		tok := createAPIToken(t, router, cookies)
		for _, rc := range sessionRoutes {
			path := strings.ReplaceAll(rc.path, "{id}", uuid.NewString())
			if rec := doRaw(t, router, rc.method, path, []byte(`{}`), nil, cookies); rec.Code == http.StatusForbidden || problemTitle(t, rec.Body.String()) == "authentication required" {
				t.Errorf("role=%s session %s %s: status %d, want allowed", role, rc.method, rc.path, rec.Code)
			}
			if rec := doRaw(t, router, rc.method, path, []byte(`{}`), map[string]string{"Authorization": "Bearer " + tok}, nil); rec.Code != http.StatusForbidden {
				t.Errorf("role=%s token %s %s: status %d, want 403", role, rc.method, rc.path, rec.Code)
			}
			if rec := doRaw(t, router, rc.method, path, []byte(`{}`), nil, nil); rec.Code != http.StatusUnauthorized {
				t.Errorf("no session %s %s: status %d, want 401", rc.method, rc.path, rec.Code)
			}
		}
	}
}
