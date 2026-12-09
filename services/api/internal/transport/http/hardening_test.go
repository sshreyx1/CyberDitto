package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
)

func TestClientIP_TrustedProxies(t *testing.T) {
	trusted, err := ParseTrustedProxies("172.30.77.0/24, 10.0.0.5")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remote, xff, want string
		trusted                 []netip.Prefix
	}{
		{"no proxies configured ignores XFF", "203.0.113.9:5000", "198.51.100.1", "203.0.113.9", nil},
		{"untrusted peer ignores XFF", "203.0.113.9:5000", "198.51.100.1", "203.0.113.9", trusted},
		{"trusted proxy uses the client it saw", "172.30.77.4:5000", "198.51.100.1", "198.51.100.1", trusted},
		{"spoofed left-hand entries are ignored", "172.30.77.4:5000", "1.1.1.1, 198.51.100.1", "198.51.100.1", trusted},
		{"a LAN client behind the proxy is still itself", "172.30.77.4:5000", "192.168.1.20", "192.168.1.20", trusted},
		{"garbage in the proxy's entry falls back to the peer", "172.30.77.4:5000", "not-an-ip", "172.30.77.4", trusted},
		{"trusted proxy without XFF falls back to the peer", "172.30.77.4:5000", "", "172.30.77.4", trusted},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r, c.trusted); got != c.want {
			t.Errorf("%s: clientIP = %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := ParseTrustedProxies("not-an-ip"); err == nil {
		t.Error("ParseTrustedProxies accepted garbage")
	}
}

func loginFrom(t *testing.T, router http.Handler, remote, email, password string) int {
	t.Helper()
	body := bytes.NewBufferString(`{"email":"` + email + `","password":"` + password + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remote
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code
}

// Failures from one address lock that address out of that account.
func TestLogin_FailuresFromOneAddressAreLimited(t *testing.T) {
	router := NewRouter(testDeps())
	setupOwner(t, router)
	for i := 0; i <= loginFailureLimit; i++ {
		want := http.StatusUnauthorized
		if i == loginFailureLimit {
			want = http.StatusTooManyRequests
		}
		// Spread over time so the per-address request limiter (10/min)
		// is not what answers.
		if got := loginFrom(t, router, "203.0.113.7:1234", "owner@example.com", "wrong-guess-"+string(rune('a'+i))); got != want && !(got == http.StatusTooManyRequests && i >= authRateLimitAttempts) {
			t.Fatalf("attempt %d: status %d, want %d", i, got, want)
		}
	}
}

// Failures from elsewhere never lock the owner out: only failures count,
// and they count per address.
func TestLogin_OthersCannotLockTheOwnerOut(t *testing.T) {
	router := NewRouter(testDeps())
	setupOwner(t, router)
	for i := 0; i < 2*loginFailureLimit; i++ {
		remote := "198.51.100." + strconv.Itoa(i+1) + ":1234"
		if got := loginFrom(t, router, remote, "owner@example.com", "wrong-guess"); got != http.StatusUnauthorized {
			t.Fatalf("failure %d from %s: status %d", i, remote, got)
		}
	}
	if got := loginFrom(t, router, "192.0.2.50:1234", "owner@example.com", "correct horse battery staple"); got != http.StatusOK {
		t.Fatalf("the owner was refused after others' failures: status %d", got)
	}
}

func TestRateKey_IPv6UsesTheSlash64(t *testing.T) {
	if rateKey("2001:db8:1:2::1") != rateKey("2001:db8:1:2:ffff::9") {
		t.Error("two addresses in one /64 got different rate keys")
	}
	if rateKey("2001:db8:1:2::1") == rateKey("2001:db8:1:3::1") {
		t.Error("different /64s share a rate key")
	}
	if rateKey("203.0.113.7") != "203.0.113.7" {
		t.Error("IPv4 key changed")
	}
}

func TestCSRF_CookieRequestsMustBeJSONAndSameSite(t *testing.T) {
	router := NewRouter(testDeps())
	cookie := &http.Cookie{Name: sessionCookieNameInsecure, Value: "anything"}

	// A cross-site text/plain "simple request" carrying the cookie.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/assets", bytes.NewBufferString(`{"name":"x"}`))
	req.Header.Set("Content-Type", "text/plain")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain body with cookie: status %d, want 415", rec.Code)
	}

	// No Origin, but the browser says the request is cross-site.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/assets", bytes.NewBufferString(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-site without Origin: status %d, want 403", rec.Code)
	}

	// Bodiless POSTs (abort, approve) and non-browser clients still work:
	// this one has no session, so it reaches auth and gets 401.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/runs/00000000-0000-0000-0000-000000000000/abort", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("bodiless POST without cookie: status %d, want 401", rec.Code)
	}
}

func TestSecurityHeaders_HSTSFollowsSecureAndAPIIsNoStore(t *testing.T) {
	deps := testDeps()
	deps.Secure = true
	router := NewRouter(deps)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/auth/setup-status", nil, nil)
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("no HSTS with Secure=true behind a TLS-terminating proxy")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("no X-Request-Id")
	}

	plain := NewRouter(testDeps())
	if h := doJSON(t, plain, http.MethodGet, "/healthz", nil, nil).Header().Get("Strict-Transport-Security"); h != "" {
		t.Errorf("HSTS sent in dev over plain HTTP: %q", h)
	}
}

func setupOwner(t *testing.T, router http.Handler) {
	t.Helper()
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/setup", setupRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil); rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

// A fresh public instance cannot be claimed without the setup code.
func TestSetup_RequiresTheSetupCode(t *testing.T) {
	deps := testDeps()
	deps.IAM.WithSetupCode("the-one-time-code-0123456789abcdef")
	router := NewRouter(deps)

	rec := doJSON(t, router, http.MethodGet, "/api/v1/auth/setup-status", nil, nil)
	if !strings.Contains(rec.Body.String(), `"setup_code_required":true`) {
		t.Fatalf("setup-status = %s, want setup_code_required true", rec.Body.String())
	}
	for _, code := range []string{"", "wrong"} {
		rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/setup", setupRequest{SetupCode: code, Email: "attacker@example.com", Password: "correct horse battery staple"}, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("setup with code %q: status %d, want 403", code, rec.Code)
		}
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/setup", setupRequest{SetupCode: "the-one-time-code-0123456789abcdef", Email: "owner@example.com", Password: "correct horse battery staple"}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup with the right code: status %d, body %s", rec.Code, rec.Body.String())
	}
}
