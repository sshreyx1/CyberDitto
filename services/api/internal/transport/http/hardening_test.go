package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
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

func TestLogin_PerAccountLimitAcrossAddresses(t *testing.T) {
	router := NewRouter(testDeps())
	for i := 0; i <= authRateLimitAttempts; i++ {
		var buf bytes.Buffer
		buf.WriteString(`{"email":"Target@Example.com","password":"wrong-guess"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", &buf)
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113." + string(rune('0'+i%10)) + ":1234" // a new address each time
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		want := http.StatusUnauthorized
		if i == authRateLimitAttempts {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("attempt %d: status %d, want %d", i, rec.Code, want)
		}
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
