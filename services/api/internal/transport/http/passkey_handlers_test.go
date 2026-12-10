package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn/webauthntest"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

type passkeyJSON struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func listPasskeys(t *testing.T, router http.Handler, cookies []*http.Cookie) []passkeyJSON {
	t.Helper()
	rec := doJSON(t, router, http.MethodGet, "/api/v1/me/passkeys", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("list passkeys = %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Passkeys []passkeyJSON `json:"passkeys"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out.Passkeys
}

// registerPasskey runs register/begin and register/finish with auth.
func registerPasskey(t *testing.T, router http.Handler, cookies []*http.Cookie, auth *webauthntest.Authenticator, name string) passkeyJSON {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/begin", map[string]any{"current_password": "correct horse battery staple"}, cookies)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("register begin = %d %s", rec.Code, rec.Body.String())
	}
	resp, err := auth.Create(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish",
		map[string]any{"name": name, "credential": json.RawMessage(resp)}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register finish = %d %s", rec.Code, rec.Body.String())
	}
	var pk passkeyJSON
	_ = json.NewDecoder(rec.Body).Decode(&pk)
	return pk
}

// passkeyLogin runs auth/passkey/begin and auth/passkey/finish.
func passkeyLogin(t *testing.T, router http.Handler, auth *webauthntest.Authenticator) (int, string, []*http.Cookie) {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/passkey/begin", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login begin = %d %s", rec.Code, rec.Body.String())
	}
	resp, err := auth.Get(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/passkey/finish", map[string]any{"credential": json.RawMessage(resp)}, nil)
	return rec.Code, rec.Body.String(), rec.Result().Cookies()
}

func TestPasskeys_HTTPFlow(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleAnalyst, false)
	auth := webauthntest.New("http://localhost:3000")

	if got := listPasskeys(t, router, cookies); len(got) != 0 {
		t.Fatalf("initial passkeys = %+v", got)
	}
	pk := registerPasskey(t, router, cookies, auth, "Work laptop")
	if pk.ID == "" || pk.Name != "Work laptop" || pk.CreatedAt == "" || pk.LastUsedAt != nil {
		t.Fatalf("registered = %+v", pk)
	}

	code, body, loginCookies := passkeyLogin(t, router, auth)
	if code != http.StatusOK || !strings.Contains(body, `"email":"owner@example.com"`) || !strings.Contains(body, `"role":"analyst"`) {
		t.Fatalf("passkey login = %d %s", code, body)
	}
	var session *http.Cookie
	for _, c := range loginCookies {
		if c.Name == sessionCookieNameInsecure {
			session = c
		}
	}
	if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v", loginCookies)
	}
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, []*http.Cookie{session}); rec.Code != http.StatusOK {
		t.Fatalf("/me with the passkey session = %d", rec.Code)
	}
	list := listPasskeys(t, router, cookies)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("after login = %+v", list)
	}

	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/me/passkeys/"+pk.ID, nil, cookies); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/me/passkeys/"+pk.ID, nil, cookies); rec.Code != http.StatusNotFound {
		t.Fatalf("second delete = %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/me/passkeys/not-a-uuid", nil, cookies); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d", rec.Code)
	}
	if code, body, cookies := passkeyLogin(t, router, auth); code != http.StatusUnauthorized || len(cookies) != 0 ||
		problemTitle(t, body) != "invalid credentials" {
		t.Fatalf("login with a removed passkey = %d %s", code, body)
	}
}

func TestPasskeys_HTTPRegisterErrors(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)

	// A name that is too long, and a missing credential.
	rec := doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish",
		map[string]any{"name": strings.Repeat("n", 65), "credential": map[string]any{}}, cookies)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("long name = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish", map[string]any{"name": "x"}, cookies)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("no credential = %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish", map[string]any{"name": "x", "credential": map[string]any{}, "extra": 1}, cookies)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d", rec.Code)
	}

	// An answer from another site (phishing page) is not accepted.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/begin", map[string]any{"current_password": "correct horse battery staple"}, cookies)
	resp, _ := webauthntest.New("https://evil.example").Create(rec.Body.Bytes())
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish", map[string]any{"name": "x", "credential": json.RawMessage(resp)}, cookies)
	if rec.Code != http.StatusBadRequest || problemTitle(t, rec.Body.String()) != "passkey not accepted" {
		t.Fatalf("wrong origin = %d %s", rec.Code, rec.Body.String())
	}
	// The challenge was used up by that attempt.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/finish", map[string]any{"name": "x", "credential": json.RawMessage(resp)}, cookies)
	if rec.Code != http.StatusBadRequest || problemTitle(t, rec.Body.String()) != "passkey request expired" {
		t.Fatalf("replay = %d %s", rec.Code, rec.Body.String())
	}

}

func TestPasskeys_HTTPSignInErrorsAndDefaultName(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	auth := webauthntest.New("http://localhost:3000")

	// Sign-in with garbage or nothing is a plain 401 / 400.
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/passkey/finish", map[string]any{"credential": map[string]any{"id": "x"}}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("garbage sign-in = %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/passkey/finish", map[string]any{"email": "owner@example.com"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field sign-in = %d", rec.Code)
	}

	// An empty name gets the default.
	registerPasskey(t, router, cookies, auth, "")
	if got := listPasskeys(t, router, cookies); len(got) != 1 || got[0].Name != iam.DefaultPasskeyName {
		t.Fatalf("default name = %+v", got)
	}
}

// Sign-in begin and finish share the sign-in rate limit.
func TestPasskeys_LoginRateLimited(t *testing.T) {
	router := NewRouter(testDeps())
	limited := false
	for i := 0; i < authRateLimitAttempts+1; i++ {
		if rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/passkey/begin", nil, nil); rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("passkey sign-in is not rate limited")
	}
}

// Passkeys can't be seen or changed with an API token, even the owner's.
func TestPasskeys_APITokenForbidden(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	tok := createAPIToken(t, router, cookies)
	bearer := map[string]string{"Authorization": "Bearer " + tok}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/me/passkeys", ``},
		{http.MethodPost, "/api/v1/me/passkeys/register/begin", ``},
		{http.MethodPost, "/api/v1/me/passkeys/register/finish", `{"name":"x","credential":{}}`},
		{http.MethodDelete, "/api/v1/me/passkeys/" + uuid.NewString(), ``},
	} {
		if rec := doRaw(t, router, c.method, c.path, []byte(c.body), bearer, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with an API token = %d, want 403", c.method, c.path, rec.Code)
		}
	}
}

// Adding a passkey needs the current password, so a stolen session alone
// can't add a way back in.
func TestPasskeys_RegisterNeedsCurrentPassword(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	for _, body := range []map[string]any{{}, {"current_password": "wrong password here"}} {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/begin", body, cookies)
		if rec.Code != http.StatusUnauthorized || problemTitle(t, rec.Body.String()) != "wrong password" {
			t.Fatalf("register begin with %v = %d %s, want 401 wrong password", body, rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, router, http.MethodPost, "/api/v1/me/passkeys/register/begin", map[string]any{"current_password": "correct horse battery staple"}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("register begin with the password = %d %s", rec.Code, rec.Body.String())
	}
}
