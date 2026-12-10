package http

import (
	"encoding/json"
	"errors"
	"net/http"

	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// passkeyHandlers serve passkey management (/me/passkeys, a signed-in
// session only) and passkey sign-in (/auth/passkey, public). The rules
// live in the app layer; this only maps (ADR 0022).
type passkeyHandlers struct {
	svc    *appiam.Service
	secure bool
}

func passkeyResponse(p iam.Passkey) map[string]any {
	return map[string]any{"id": p.ID, "name": p.Name, "created_at": p.CreatedAt, "last_used_at": p.LastUsedAt}
}

func writePasskeyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appiam.ErrPasskeysDisabled):
		writeProblem(w, http.StatusNotFound, "passkeys not available", "Passkeys are not configured on this server.")
	case errors.Is(err, appiam.ErrTokenFromToken):
		writeProblem(w, http.StatusForbidden, "forbidden", "Passkeys can only be managed from a signed-in session, not with an API token.")
	case errors.Is(err, iam.ErrInvalidPasskeyName):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid name", err.Error())
	case errors.Is(err, iam.ErrTooManyPasskeys):
		writeProblem(w, http.StatusConflict, "too many passkeys", err.Error())
	case errors.Is(err, ports.ErrPasskeyExists):
		writeProblem(w, http.StatusConflict, "passkey exists", "This passkey is already registered.")
	case errors.Is(err, appiam.ErrPasskeyExpired):
		writeProblem(w, http.StatusBadRequest, "passkey request expired", "The passkey request expired or was already used. Start again.")
	case errors.Is(err, appiam.ErrPasskeyInvalid):
		writeProblem(w, http.StatusBadRequest, "passkey not accepted", "The passkey could not be verified for this site.")
	case errors.Is(err, appiam.ErrWrongPassword):
		writeProblem(w, http.StatusUnauthorized, "wrong password", "The current password is not correct.")
	case errors.Is(err, appiam.ErrBusy):
		w.Header().Set("Retry-After", "5")
		writeProblem(w, http.StatusServiceUnavailable, "busy", "Too many sign-ins in progress. Try again in a few seconds.")
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	default:
		serverError(w, err, "passkey request failed")
	}
}

func writeOptions(w http.ResponseWriter, opts json.RawMessage) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(opts)
}

func (h *passkeyHandlers) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListPasskeys(r.Context(), authFromContext(r.Context()))
	if err != nil {
		writePasskeyError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, passkeyResponse(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": out})
}

type registerBeginRequest struct {
	CurrentPassword string `json:"current_password"`
}

// registerBegin asks for the current password first (see ConfirmPassword).
func (h *passkeyHandlers) registerBegin(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	if ac.TokenID != nil {
		writePasskeyError(w, appiam.ErrTokenFromToken)
		return
	}
	var req registerBeginRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if err := h.svc.ConfirmPassword(r.Context(), ac, req.CurrentPassword); err != nil {
		writePasskeyError(w, err)
		return
	}
	opts, err := h.svc.BeginPasskeyRegistration(r.Context(), ac)
	if err != nil {
		writePasskeyError(w, err)
		return
	}
	writeOptions(w, opts)
}

type registerPasskeyRequest struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

func (h *passkeyHandlers) registerFinish(w http.ResponseWriter, r *http.Request) {
	var req registerPasskeyRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	pk, err := h.svc.FinishPasskeyRegistration(r.Context(), authFromContext(r.Context()), req.Name, req.Credential)
	if err != nil {
		writePasskeyError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, passkeyResponse(pk))
}

func (h *passkeyHandlers) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeletePasskey(r.Context(), authFromContext(r.Context()), id); err != nil {
		writePasskeyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *passkeyHandlers) loginBegin(w http.ResponseWriter, r *http.Request) {
	opts, err := h.svc.BeginPasskeyLogin(r.Context())
	if err != nil {
		writePasskeyError(w, err)
		return
	}
	writeOptions(w, opts)
}

type passkeyLoginRequest struct {
	Credential json.RawMessage `json:"credential"`
}

// loginFinish signs in exactly like a password sign-in: a new session
// cookie and the same response body.
func (h *passkeyHandlers) loginFinish(w http.ResponseWriter, r *http.Request) {
	var req passkeyLoginRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	result, err := h.svc.FinishPasskeyLogin(r.Context(), req.Credential, r.UserAgent())
	if errors.Is(err, appiam.ErrPasskeysDisabled) {
		writePasskeyError(w, err)
		return
	}
	if err != nil {
		if !errors.Is(err, appiam.ErrInvalidCredentials) && !errors.Is(err, appiam.ErrNoMembership) {
			serverError(w, err, "passkey sign-in failed")
			return
		}
		writeProblem(w, http.StatusUnauthorized, "invalid credentials", "That passkey was not accepted.")
		return
	}
	setSessionCookie(w, result.Token, result.ExpiresAt, h.secure)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": result.User.ID,
		"email":   result.User.Email,
		"role":    result.Membership.Role,
	})
}
