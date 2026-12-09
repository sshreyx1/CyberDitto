//go:build linux

package labd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// API is labd's control interface for the control plane. It authenticates
// with a shared bearer token and should only ever be bound to loopback or
// a private compose network.
type API struct {
	M     *Manager
	Token string
	Log   *slog.Logger
	// JobPublicKey, when set, is the only control-plane key a twin may be
	// created with (LABD_JOB_PUBLIC_KEY): a stolen lab token then cannot
	// create a twin that accepts jobs signed by someone else.
	JobPublicKey string
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", a.health)
	mux.HandleFunc("POST /v1/twins", a.create)
	mux.HandleFunc("GET /v1/twins/{id}", a.status)
	mux.HandleFunc("POST /v1/twins/{id}/jobs", a.job)
	mux.HandleFunc("POST /v1/twins/{id}/seal", a.op(a.M.Seal))
	mux.HandleFunc("POST /v1/twins/{id}/start", a.op(a.M.Start))
	mux.HandleFunc("POST /v1/twins/{id}/stop", a.op(a.M.Stop))
	mux.HandleFunc("POST /v1/twins/{id}/revert", a.op(a.M.Revert))
	mux.HandleFunc("DELETE /v1/twins/{id}", a.op(a.M.Destroy))
	mux.HandleFunc("GET /v1/twins/{id}/isolation", a.isolation)
	return a.auth(mux)
}

func (a *API) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if a.Token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(a.Token)) != 1 {
			writeErr(w, http.StatusUnauthorized, "missing or wrong lab token")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		next.ServeHTTP(w, r)
	})
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	_, kvmErr := os.Stat("/dev/kvm")
	writeJSON(w, http.StatusOK, map[string]any{
		"kvm": kvmErr == nil, "golden_image": a.M.GoldenReady(), "max_running": a.M.maxRunning,
	})
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TwinID       string `json:"twin_id"`
		JobPublicKey string `json:"job_public_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.JobPublicKey == "" {
		writeErr(w, http.StatusBadRequest, "twin_id and job_public_key are required")
		return
	}
	if a.JobPublicKey != "" && subtle.ConstantTimeCompare([]byte(req.JobPublicKey), []byte(a.JobPublicKey)) != 1 {
		writeErr(w, http.StatusForbidden, "job_public_key is not the control plane's pinned key")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := a.M.Create(ctx, req.TwinID, req.JobPublicKey); err != nil {
		a.fail(w, err)
		return
	}
	a.Log.Info("twin created", "twin", req.TwinID)
	st, _ := a.M.Status(req.TwinID)
	writeJSON(w, http.StatusCreated, st)
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	st, err := a.M.Status(r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// job relays one signed job and waits (bounded) for the agent's result.
// labd cannot verify the job's content beyond its shape: verification is
// the agent's job, against the control plane's key.
func (a *API) job(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Job         protocol.SignedJob `json:"job"`
		JobID       string             `json:"job_id"`
		TimeoutSecs int                `json:"timeout_secs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.JobID == "" {
		writeErr(w, http.StatusBadRequest, "job and job_id are required")
		return
	}
	mb, err := a.M.Mailbox(r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	timeout := time.Duration(req.TimeoutSecs) * time.Second
	// The agent stops a job two lifetimes after it was issued, so waiting
	// longer than that is pointless; anything else asked for is clamped.
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	timeout = min(timeout, 2*protocol.MaxJobLifetime)
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	res, err := mb.Deliver(ctx, req.JobID, req.Job)
	if err != nil {
		writeErr(w, http.StatusGatewayTimeout, "agent did not answer in time: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) op(fn func(context.Context, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		id := r.PathValue("id")
		if err := fn(ctx, id); err != nil {
			a.fail(w, err)
			return
		}
		a.Log.Info("twin operation", "twin", id, "path", r.URL.Path)
		st, err := a.M.Status(id)
		if errors.Is(err, ErrUnknownTwin) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, st)
	}
}

func (a *API) isolation(w http.ResponseWriter, r *http.Request) {
	iso, err := a.M.Isolation(r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, iso)
}

func (a *API) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUnknownTwin):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrBadTwinID):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrExists), errors.Is(err, ErrNotSealed), errors.Is(err, ErrStillRunning):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrNoGolden), errors.Is(err, ErrCapacity):
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		a.Log.Error("lab operation failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
