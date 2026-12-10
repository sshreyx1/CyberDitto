package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

const memberPassword = "a long enough password"

type inviteCreated struct {
	Invite struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		Role      string `json:"role"`
		Approver  bool   `json:"approver"`
		ExpiresAt string `json:"expires_at"`
	} `json:"invite"`
	Token string `json:"token"`
}

type memberJSON struct {
	UserID   string `json:"user_id"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Approver bool   `json:"approver"`
	JoinedAt string `json:"joined_at"`
	You      bool   `json:"you"`
}

type membersJSON struct {
	Members []memberJSON      `json:"members"`
	Invites []json.RawMessage `json:"invites"`
}

func problemTitle(t *testing.T, body string) string {
	t.Helper()
	var p struct {
		Title string `json:"title"`
	}
	_ = json.Unmarshal([]byte(body), &p)
	return p.Title
}

func createInvite(t *testing.T, router http.Handler, cookies []*http.Cookie, email string, role iam.Role, approver bool) inviteCreated {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/invites", map[string]any{"email": email, "role": role, "approver": approver}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("invite response is cacheable")
	}
	var out inviteCreated
	_ = json.NewDecoder(rec.Body).Decode(&out)
	return out
}

func acceptInvite(t *testing.T, router http.Handler, token string) []*http.Cookie {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/invites/accept", map[string]any{"token": token, "password": memberPassword}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("accept = %d %s", rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()
}

func listMembers(t *testing.T, router http.Handler, cookies []*http.Cookie, headers map[string]string) (membersJSON, string) {
	t.Helper()
	rec := doRaw(t, router, http.MethodGet, "/api/v1/members", nil, headers, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("members = %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	var out membersJSON
	_ = json.Unmarshal([]byte(body), &out)
	return out, body
}

func TestChangePassword_HTTP(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true) // setup + login
	// A second session for the same user.
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", loginRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil)
	other := rec.Result().Cookies()

	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/password", map[string]any{"current_password": "nope nope nope", "new_password": "another long passphrase"}, cookies)
	if rec.Code != http.StatusUnauthorized || problemTitle(t, rec.Body.String()) != "wrong password" {
		t.Fatalf("wrong current = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/password", map[string]any{"current_password": "correct horse battery staple", "new_password": "short"}, cookies)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("weak new = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/password", map[string]any{"current_password": "x", "new_password": "another long passphrase"}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no session = %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/password", map[string]any{"current_password": "correct horse battery staple", "new_password": "another long passphrase"}, cookies)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("change = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, cookies); rec.Code != http.StatusOK {
		t.Fatalf("current session lost: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, other); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session kept: %d", rec.Code)
	}
}

// Session-only routes refuse an API token, even the owner's.
func TestMemberRoutes_APITokenForbidden(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	tok := createAPIToken(t, router, cookies)
	bearer := map[string]string{"Authorization": "Bearer " + tok}
	id := uuid.NewString()
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/me/password", `{"current_password":"correct horse battery staple","new_password":"another long passphrase"}`},
		{http.MethodPost, "/api/v1/invites", `{"email":"x@example.com","role":"viewer"}`},
		{http.MethodDelete, "/api/v1/invites/" + id, ``},
		{http.MethodPatch, "/api/v1/members/" + id, `{"role":"viewer"}`},
		{http.MethodDelete, "/api/v1/members/" + id, ``},
	} {
		if rec := doRaw(t, router, c.method, c.path, []byte(c.body), bearer, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with an API token = %d, want 403", c.method, c.path, rec.Code)
		}
	}
	// Reading members is a view capability: allowed, without invites.
	_ = createInvite(t, router, cookies, "pending@example.com", iam.RoleViewer, false)
	list, body := listMembers(t, router, nil, bearer)
	if len(list.Members) != 1 || !strings.Contains(body, `"invites":[]`) {
		t.Fatalf("token members = %s", body)
	}
}

func TestInviteFlow_HTTP(t *testing.T) {
	router, owner := setupAs(t, iam.RoleOwner, true) // 2 auth-limited calls
	inv := createInvite(t, router, owner, "Analyst@Example.com", iam.RoleAnalyst, true)
	if inv.Token == "" || inv.Invite.Email != "analyst@example.com" || inv.Invite.Role != "analyst" || !inv.Invite.Approver {
		t.Fatalf("invite = %+v", inv)
	}

	if rec := doJSON(t, router, http.MethodPost, "/api/v1/invites", map[string]any{"email": "analyst@example.com", "role": "viewer"}, owner); rec.Code != http.StatusConflict {
		t.Fatalf("second open invite = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/invites", map[string]any{"email": "owner@example.com", "role": "viewer"}, owner); rec.Code != http.StatusConflict {
		t.Fatalf("existing account = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/invites", map[string]any{"email": "x@example.com", "role": "root"}, owner); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid role = %d", rec.Code)
	}

	list, _ := listMembers(t, router, owner, nil)
	if len(list.Invites) != 1 {
		t.Fatalf("owner sees %d invites", len(list.Invites))
	}

	rec := doJSON(t, router, http.MethodPost, "/api/v1/invites/lookup", map[string]any{"token": inv.Token}, nil)
	var preview struct {
		Email, Role, WorkspaceName, ExpiresAt string
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &struct {
		Email         *string `json:"email"`
		Role          *string `json:"role"`
		WorkspaceName *string `json:"workspace_name"`
		ExpiresAt     *string `json:"expires_at"`
	}{&preview.Email, &preview.Role, &preview.WorkspaceName, &preview.ExpiresAt})
	if rec.Code != http.StatusOK || preview.Email != "analyst@example.com" || preview.Role != "analyst" || preview.WorkspaceName != "Default" || preview.ExpiresAt == "" {
		t.Fatalf("lookup = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/invites/lookup", map[string]any{"token": "not-a-token"}, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("lookup unknown = %d", rec.Code)
	}
	unknownBody := rec.Body.String()

	rec = doJSON(t, router, http.MethodPost, "/api/v1/invites/accept", map[string]any{"token": inv.Token, "password": "short"}, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("accept weak = %d %s", rec.Code, rec.Body.String())
	}
	cookies := acceptInvite(t, router, inv.Token)
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, cookies)
	var me struct {
		Email    string `json:"email"`
		Role     string `json:"role"`
		Approver bool   `json:"approver"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&me)
	if rec.Code != http.StatusOK || me.Email != "analyst@example.com" || me.Role != "analyst" || !me.Approver {
		t.Fatalf("/me after accept = %d %+v", rec.Code, me)
	}

	// Used: the same 404 as a token that never existed (no enumeration).
	rec = doJSON(t, router, http.MethodPost, "/api/v1/invites/accept", map[string]any{"token": inv.Token, "password": memberPassword}, nil)
	if rec.Code != http.StatusNotFound || rec.Body.String() != unknownBody {
		t.Fatalf("accept twice = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/invites/lookup", map[string]any{"token": inv.Token}, nil)
	if rec.Code != http.StatusNotFound || rec.Body.String() != unknownBody {
		t.Fatalf("lookup used = %d %s", rec.Code, rec.Body.String())
	}

	// The analyst sees members (marked "you") but no invites.
	list, body := listMembers(t, router, cookies, nil)
	if len(list.Members) != 2 || list.Members[0].Role != "owner" || !list.Members[1].You || list.Members[0].You ||
		list.Members[1].JoinedAt == "" || !strings.Contains(body, `"invites":[]`) {
		t.Fatalf("analyst members = %s", body)
	}
}

func TestInviteRevoke_HTTP(t *testing.T) {
	router, owner := setupAs(t, iam.RoleOwner, true)
	inv := createInvite(t, router, owner, "x@example.com", iam.RoleViewer, false)
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/invites/"+inv.Invite.ID, nil, owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/invites/"+inv.Invite.ID, nil, owner); rec.Code != http.StatusNotFound {
		t.Fatalf("revoke again = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/invites/lookup", map[string]any{"token": inv.Token}, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("lookup revoked = %d", rec.Code)
	}
	list, _ := listMembers(t, router, owner, nil)
	if len(list.Invites) != 0 {
		t.Fatalf("revoked invite still listed")
	}
}

func TestMemberManagement_HTTP(t *testing.T) {
	router, owner := setupAs(t, iam.RoleOwner, true)
	admin := acceptInvite(t, router, createInvite(t, router, owner, "admin@example.com", iam.RoleAdmin, false).Token)
	viewer := acceptInvite(t, router, createInvite(t, router, owner, "viewer@example.com", iam.RoleViewer, false).Token)

	list, _ := listMembers(t, router, owner, nil)
	ids := map[string]string{}
	for _, m := range list.Members {
		ids[m.Email] = m.UserID
	}
	if got := []string{list.Members[0].Role, list.Members[1].Role, list.Members[2].Role}; strings.Join(got, ",") != "owner,admin,viewer" {
		t.Fatalf("order = %v", got)
	}

	// Admin may not invite an owner, change an owner, or change itself.
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/invites", map[string]any{"email": "o2@example.com", "role": "owner"}, admin); rec.Code != http.StatusForbidden {
		t.Fatalf("admin invites owner = %d", rec.Code)
	}
	for _, c := range []struct {
		method, who string
		body        any
	}{
		{http.MethodPatch, "owner@example.com", map[string]any{"approver": false}},
		{http.MethodDelete, "owner@example.com", nil},
		{http.MethodPatch, "admin@example.com", map[string]any{"role": "viewer"}},
		{http.MethodDelete, "admin@example.com", nil},
		{http.MethodPatch, "viewer@example.com", map[string]any{"role": "owner"}},
	} {
		rec := doJSON(t, router, c.method, "/api/v1/members/"+ids[c.who], c.body, admin)
		if rec.Code != http.StatusForbidden {
			t.Errorf("admin %s %s = %d %s", c.method, c.who, rec.Code, rec.Body.String())
		}
	}
	// The owner may not change itself either.
	if rec := doJSON(t, router, http.MethodPatch, "/api/v1/members/"+ids["owner@example.com"], map[string]any{"role": "admin"}, owner); rec.Code != http.StatusForbidden {
		t.Fatalf("owner self = %d", rec.Code)
	}
	// A viewer cannot manage members at all.
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/members/"+ids["admin@example.com"], nil, viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer delete = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPatch, "/api/v1/members/"+ids["viewer@example.com"], map[string]any{}, admin); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty patch = %d", rec.Code)
	}

	rec := doJSON(t, router, http.MethodPatch, "/api/v1/members/"+ids["viewer@example.com"], map[string]any{"role": "analyst", "approver": true}, admin)
	var m memberJSON
	_ = json.NewDecoder(rec.Body).Decode(&m)
	if rec.Code != http.StatusOK || m.Role != "analyst" || !m.Approver || m.Email != "viewer@example.com" || m.You {
		t.Fatalf("admin updates viewer = %d %+v", rec.Code, m)
	}

	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/members/"+ids["viewer@example.com"], nil, admin); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, viewer); rec.Code != http.StatusUnauthorized {
		t.Fatalf("removed member still signed in: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/members/"+ids["viewer@example.com"], nil, admin); rec.Code != http.StatusNotFound {
		t.Fatalf("remove again = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/members/not-a-uuid", nil, admin); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d", rec.Code)
	}
}

// The public invite routes share the sign-in rate limit.
func TestInviteLookup_RateLimited(t *testing.T) {
	router := NewRouter(testDeps())
	limited := false
	for i := 0; i < authRateLimitAttempts+1; i++ {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/invites/lookup", map[string]any{"token": "x"}, nil)
		if rec.Code == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("invite lookup is not rate limited")
	}
}
