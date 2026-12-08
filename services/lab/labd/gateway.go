package labd

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// mailbox is one twin's job queue and the waiters for its results. labd
// relays signed jobs verbatim: it can neither read nor forge one (it has
// no signing key), it only delivers and waits.
type mailbox struct {
	queue chan protocol.SignedJob

	mu       sync.Mutex
	waiters  map[string]chan protocol.Result
	lastSeen time.Time
}

func newMailbox() *mailbox {
	return &mailbox{queue: make(chan protocol.SignedJob, 16), waiters: map[string]chan protocol.Result{}}
}

func (m *mailbox) touch() {
	m.mu.Lock()
	m.lastSeen = time.Now()
	m.mu.Unlock()
}

// forget clears the last contact. Called on every boot: a poll from
// before the VM shut down must not make the new boot look connected.
func (m *mailbox) forget() {
	m.mu.Lock()
	m.lastSeen = time.Time{}
	m.mu.Unlock()
}

func (m *mailbox) LastSeen() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastSeen
}

// Deliver queues a job and waits for its result.
func (m *mailbox) Deliver(ctx context.Context, jobID string, sj protocol.SignedJob) (protocol.Result, error) {
	ch := make(chan protocol.Result, 1)
	m.mu.Lock()
	m.waiters[jobID] = ch
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.waiters, jobID)
		m.mu.Unlock()
	}()
	select {
	case m.queue <- sj:
	case <-ctx.Done():
		return protocol.Result{}, ctx.Err()
	}
	select {
	case r := <-ch:
		return r, nil
	case <-ctx.Done():
		return protocol.Result{}, ctx.Err()
	}
}

func (m *mailbox) resolve(r protocol.Result) bool {
	m.mu.Lock()
	ch, ok := m.waiters[r.JobID]
	m.mu.Unlock()
	if ok {
		ch <- r
	}
	return ok
}

// longPoll is how long /agent/v1/next holds a request open.
var longPoll = 25 * time.Second

// gatewayHandler serves one twin's agent. It is only ever reachable through
// that twin's own socket, and additionally requires the client certificate
// issued for that twin.
func gatewayHandler(twinID string, mb *mailbox) http.Handler {
	mux := http.NewServeMux()
	check := func(w http.ResponseWriter, r *http.Request) bool {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 || r.TLS.PeerCertificates[0].Subject.CommonName != twinID {
			http.Error(w, "client certificate does not belong to this twin", http.StatusForbidden)
			return false
		}
		mb.touch()
		return true
	}
	mux.HandleFunc("GET /agent/v1/next", func(w http.ResponseWriter, r *http.Request) {
		if !check(w, r) {
			return
		}
		select {
		case sj := <-mb.queue:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(sj)
		case <-time.After(longPoll):
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("POST /agent/v1/result", func(w http.ResponseWriter, r *http.Request) {
		if !check(w, r) {
			return
		}
		var res protocol.Result
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&res); err != nil {
			http.Error(w, "bad result", http.StatusBadRequest)
			return
		}
		if !mb.resolve(res) {
			http.Error(w, "no one is waiting for this job", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// serveGateway serves TLS 1.3 with mandatory client certificates on ln.
func serveGateway(ln net.Listener, pki *PKI, twinID string, mb *mailbox) *http.Server {
	srv := &http.Server{
		Handler:           gatewayHandler(twinID, mb),
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{pki.Server},
			ClientAuth:   tls.RequireAndVerifyClientCert,
			ClientCAs:    pki.CAPool,
		},
	}
	go func() {
		if err := srv.ServeTLS(ln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = err // listener closed when the twin is destroyed
		}
	}()
	return srv
}
