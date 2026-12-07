package http

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/netip"
)

// accessLog gives every request an id (X-Request-Id, echoed to the client so
// a user can quote it) and logs the requests worth a look: server errors,
// and the security-relevant refusals (401, 403, 415, 429), with the client
// address (ASVS V7.1.3, V7.2.2). Successful requests are not logged here;
// security-relevant successes are in the audit log.
func accessLog(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := newRequestID()
			w.Header().Set("X-Request-Id", id)
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			attrs := []any{"request_id", id, "method", r.Method, "path", r.URL.Path, "status", sw.status, "client", clientIP(r, trusted)}
			switch {
			case sw.status >= 500:
				slog.Error("request failed", attrs...)
			case sw.status == http.StatusUnauthorized, sw.status == http.StatusForbidden,
				sw.status == http.StatusUnsupportedMediaType, sw.status == http.StatusTooManyRequests:
				slog.Warn("request refused", attrs...)
			}
		})
	}
}

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// statusWriter records the status code. It forwards Flush so server-sent
// event streams keep working through it.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status, w.wroteHeader = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
