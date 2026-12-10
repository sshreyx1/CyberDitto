package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// memberHandlers serve password change, workspace members and invite
// links. Every rule lives in the app/domain layers; this only maps.
type memberHandlers struct {
	svc    *appiam.Service
	secure bool
}

func memberResponse(m iam.Member, you uuid.UUID) map[string]any {
	return map[string]any{
		"user_id": m.UserID, "email": m.Email, "role": m.Role, "approver": m.Approver,
		"joined_at": m.CreatedAt, "you": m.UserID == you,
	}
}

func inviteResponse(i iam.Invite) map[string]any {
	return map[string]any{
		"id": i.ID, "email": i.Email, "role": i.Role, "approver": i.Approver,
		"created_at": i.CreatedAt, "expires_at": i.ExpiresAt,
	}
}

func writeMemberError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appiam.ErrTokenFromToken):
		writeProblem(w, http.StatusForbidden, "forbidden", "This can only be done from a signed-in session, not with an API token.")
	case errors.Is(err, iam.ErrNotPermitted), errors.Is(err, iam.ErrSelfChange), errors.Is(err, iam.ErrOwnerOnly):
		writeProblem(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, iam.ErrLastOwner):
		writeProblem(w, http.StatusConflict, "last owner", err.Error())
	case errors.Is(err, iam.ErrInvalidRole):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid role", err.Error())
	case errors.Is(err, appiam.ErrInvalidEmail):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid email", err.Error())
	case errors.Is(err, appiam.ErrWeakPassword):
		writeProblem(w, http.StatusUnprocessableEntity, "weak password", err.Error())
	case errors.Is(err, appiam.ErrWrongPassword):
		writeProblem(w, http.StatusUnauthorized, "wrong password", "The current password is not correct.")
	case errors.Is(err, ports.ErrEmailTaken):
		writeProblem(w, http.StatusConflict, "email taken", "An account with this email already exists.")
	case errors.Is(err, ports.ErrInviteExists):
		writeProblem(w, http.StatusConflict, "invite exists", "This email already has an open invite. Revoke it first to make a new link.")
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	case errors.Is(err, appiam.ErrBusy):
		w.Header().Set("Retry-After", "5")
		writeProblem(w, http.StatusServiceUnavailable, "busy", "Too many sign-ins in progress. Try again in a few seconds.")
	default:
		serverError(w, err, "request failed")
	}
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return false
	}
	return true
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *memberHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), authFromContext(r.Context()), req.CurrentPassword, req.NewPassword); err != nil {
		writeMemberError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *memberHandlers) list(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	list, err := h.svc.ListMembers(r.Context(), ac)
	if err != nil {
		writeMemberError(w, err)
		return
	}
	members := make([]map[string]any, 0, len(list.Members))
	for _, m := range list.Members {
		members = append(members, memberResponse(m, ac.User.ID))
	}
	invites := make([]map[string]any, 0, len(list.Invites))
	for _, i := range list.Invites {
		invites = append(invites, inviteResponse(i))
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members, "invites": invites})
}

type createInviteRequest struct {
	Email    string `json:"email"`
	Role     string `json:"role"`
	Approver bool   `json:"approver"`
}

// createInvite returns the plaintext invite token exactly once.
func (h *memberHandlers) createInvite(w http.ResponseWriter, r *http.Request) {
	var req createInviteRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	raw, inv, err := h.svc.CreateInvite(r.Context(), authFromContext(r.Context()), req.Email, iam.Role(req.Role), req.Approver)
	if err != nil {
		writeMemberError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"invite": inviteResponse(inv), "token": raw})
}

func (h *memberHandlers) revokeInvite(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.RevokeInvite(r.Context(), authFromContext(r.Context()), id); err != nil {
		writeMemberError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type updateMemberRequest struct {
	Role     *string `json:"role"`
	Approver *bool   `json:"approver"`
}

func (h *memberHandlers) update(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "user_id")
	if !ok {
		return
	}
	var req updateMemberRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	if req.Role == nil && req.Approver == nil {
		writeProblem(w, http.StatusUnprocessableEntity, "nothing to change", "Send role and/or approver.")
		return
	}
	var role *iam.Role
	if req.Role != nil {
		v := iam.Role(*req.Role)
		role = &v
	}
	ac := authFromContext(r.Context())
	m, err := h.svc.UpdateMember(r.Context(), ac, userID, role, req.Approver)
	if err != nil {
		writeMemberError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, memberResponse(m, ac.User.ID))
}

func (h *memberHandlers) remove(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "user_id")
	if !ok {
		return
	}
	if err := h.svc.RemoveMember(r.Context(), authFromContext(r.Context()), userID); err != nil {
		writeMemberError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeInviteNotFound is the one answer for every invite that cannot be
// used, so a token reveals nothing about why.
func writeInviteNotFound(w http.ResponseWriter) {
	writeProblem(w, http.StatusNotFound, "invite not found", "This invite link is not valid. It may have expired, been revoked or already been used.")
}

type inviteTokenRequest struct {
	Token string `json:"token"`
}

func (h *memberHandlers) lookupInvite(w http.ResponseWriter, r *http.Request) {
	var req inviteTokenRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	p, err := h.svc.LookupInvite(r.Context(), req.Token)
	if errors.Is(err, ports.ErrNotFound) {
		writeInviteNotFound(w)
		return
	}
	if err != nil {
		serverError(w, err, "invite lookup failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"email": p.Email, "role": p.Role, "workspace_name": p.WorkspaceName, "expires_at": p.ExpiresAt,
	})
}

type acceptInviteRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// acceptInvite creates the account and signs it in exactly like login.
func (h *memberHandlers) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var req acceptInviteRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	result, err := h.svc.AcceptInvite(r.Context(), req.Token, req.Password, r.UserAgent())
	if errors.Is(err, ports.ErrNotFound) {
		writeInviteNotFound(w)
		return
	}
	if err != nil {
		writeMemberError(w, err)
		return
	}
	setSessionCookie(w, result.Token, result.ExpiresAt, h.secure)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": result.User.ID,
		"email":   result.User.Email,
		"role":    result.Membership.Role,
	})
}
