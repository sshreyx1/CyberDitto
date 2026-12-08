package http

import (
	"errors"
	"net/http"
	"time"

	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type tokenHandlers struct {
	svc *appiam.Service
}

func apiTokenResponse(t iam.APIToken) map[string]any {
	return map[string]any{
		"id": t.ID, "name": t.Name, "scope": t.Scope, "created_at": t.CreatedAt, "expires_at": t.ExpiresAt,
		"last_used_at": t.LastUsedAt, "revoked_at": t.RevokedAt,
	}
}

func writeTokenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appiam.ErrAPITokensDisabled), errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	case errors.Is(err, appiam.ErrInvalidTokenName), errors.Is(err, appiam.ErrInvalidTokenTTL):
		writeProblem(w, http.StatusBadRequest, "invalid token request", err.Error())
	case errors.Is(err, appiam.ErrTokenFromToken):
		writeProblem(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		writeProblem(w, http.StatusInternalServerError, "request failed", "")
	}
}

type createTokenRequest struct {
	Name          string `json:"name"`
	ExpiresInDays int    `json:"expires_in_days"`
	// Scope is "read" (default) or "upload" (a collector on another
	// machine sending its snapshot).
	Scope string `json:"scope,omitempty"`
}

// create returns the plaintext token exactly once.
func (h *tokenHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req createTokenRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	if req.ExpiresInDays < 0 {
		writeProblem(w, http.StatusBadRequest, "invalid token request", appiam.ErrInvalidTokenTTL.Error())
		return
	}
	create := h.svc.CreateAPIToken
	switch req.Scope {
	case "", string(iam.ScopeRead):
	case string(iam.ScopeUpload):
		create = h.svc.CreateUploadToken
	default:
		writeProblem(w, http.StatusBadRequest, "invalid token request", "scope must be read or upload")
		return
	}
	raw, t, err := create(r.Context(), authFromContext(r.Context()), req.Name, time.Duration(req.ExpiresInDays)*24*time.Hour)
	if err != nil {
		writeTokenError(w, err)
		return
	}
	out := apiTokenResponse(t)
	out["token"] = raw
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, out)
}

func (h *tokenHandlers) list(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.svc.ListAPITokens(r.Context(), authFromContext(r.Context()))
	if err != nil {
		writeTokenError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, apiTokenResponse(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (h *tokenHandlers) revoke(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.RevokeAPIToken(r.Context(), authFromContext(r.Context()), id); err != nil {
		writeTokenError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
