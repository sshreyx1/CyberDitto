package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type authHandlers struct {
	svc    *appiam.Service
	secure bool
	// throttle counts failed sign-ins across every replica. Only failures
	// count, keyed on (email, client address): an attacker elsewhere can
	// slow an account down but never lock its owner out.
	throttle       ports.LoginThrottle
	trustedProxies []netip.Prefix
}

const (
	// loginFailureLimit failed sign-ins for one account from one client
	// address within loginFailureWindow block further tries from there.
	loginFailureLimit  = 10
	loginFailureWindow = 15 * time.Minute
	// Past loginSlowdownAfter failures for one account from anywhere, each
	// further try waits loginSlowdown first: a spread-out guessing attack
	// gets slow, the owner still gets in.
	loginSlowdownAfter = 30
	loginSlowdown      = 2 * time.Second
)

type setupRequest struct {
	SetupCode string `json:"setup_code"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

func (h *authHandlers) setup(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	result, err := h.svc.SetupWithCode(r.Context(), req.SetupCode, req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, appiam.ErrSetupCode):
			writeProblem(w, http.StatusForbidden, "setup code required", "Enter the one-time setup code from the server's log (or CD_SETUP_TOKEN).")
		case errors.Is(err, appiam.ErrBusy):
			w.Header().Set("Retry-After", "5")
			writeProblem(w, http.StatusServiceUnavailable, "busy", "Too many sign-ins in progress. Try again in a few seconds.")
		case errors.Is(err, appiam.ErrAlreadyInitialized):
			writeProblem(w, http.StatusConflict, "already initialized", "An owner account already exists.")
		case errors.Is(err, appiam.ErrWeakPassword):
			writeProblem(w, http.StatusBadRequest, "weak password", err.Error())
		default:
			serverError(w, err, "setup failed")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"workspace_id": result.Workspace.ID,
		"user_id":      result.User.ID,
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *authHandlers) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	fromHere := "login|" + email + "|" + rateKey(clientIP(r, h.trustedProxies))
	if h.throttle != nil {
		if n, err := h.throttle.Failures(r.Context(), fromHere, loginFailureWindow); err == nil && n >= loginFailureLimit {
			w.Header().Set("Retry-After", strconv.Itoa(int(loginFailureWindow.Seconds())))
			writeProblem(w, http.StatusTooManyRequests, "too many requests", "Too many failed sign-ins for this account from here. Try again later.")
			return
		}
		if n, err := h.throttle.Failures(r.Context(), "login|"+email, loginFailureWindow); err == nil && n >= loginSlowdownAfter {
			select {
			case <-time.After(loginSlowdown):
			case <-r.Context().Done():
				return
			}
		}
	}

	result, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent())
	if errors.Is(err, appiam.ErrBusy) {
		w.Header().Set("Retry-After", "5")
		writeProblem(w, http.StatusServiceUnavailable, "busy", "Too many sign-ins in progress. Try again in a few seconds.")
		return
	}
	if err != nil {
		if h.throttle != nil && errors.Is(err, appiam.ErrInvalidCredentials) {
			_ = h.throttle.RecordFailure(r.Context(), fromHere)
			_ = h.throttle.RecordFailure(r.Context(), "login|"+email)
		}
		// Deliberately the same response whether the email doesn't exist
		// or the password is wrong (docs/MASTER_PLAN.md §6.2: no
		// enumeration). Rate limiting on this route is tracked in
		// docs/PROGRESS.md as a near-term follow-up.
		writeProblem(w, http.StatusUnauthorized, "invalid credentials", "")
		return
	}

	setSessionCookie(w, result.Token, result.ExpiresAt, h.secure)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user_id": result.User.ID,
		"email":   result.User.Email,
		"role":    result.Membership.Role,
	})
}

func (h *authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if token, ok := readSessionCookie(r, h.secure); ok {
		_ = h.svc.Logout(r.Context(), token)
	}
	clearSessionCookie(w, h.secure)
	w.WriteHeader(http.StatusNoContent)
}

func (h *authHandlers) me(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	if ac == nil {
		writeProblem(w, http.StatusUnauthorized, "authentication required", "No valid session.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user_id":      ac.User.ID,
		"email":        ac.User.Email,
		"workspace_id": ac.Membership.WorkspaceID,
		"role":         ac.Membership.Role,
		"approver":     ac.Membership.Approver,
	})
}
