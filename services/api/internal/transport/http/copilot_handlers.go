package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	appcopilot "github.com/sshreyx1/cyberditto/services/api/internal/app/copilot"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type copilotHandlers struct {
	svc *appcopilot.Service
}

// requireCopilot hides every Copilot route except status behind
// CD_AI_ENABLED: while it is off the routes don't exist (404).
func (h *copilotHandlers) requireCopilot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.svc.Enabled() {
			writeProblem(w, http.StatusNotFound, "not found", "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func copilotActor(ac *appiam.AuthContext) appcopilot.Actor {
	return appcopilot.Actor{
		UserID:      ac.User.ID,
		WorkspaceID: ac.Membership.WorkspaceID,
		CanApprove:  iam.CanScoped(ac.Membership, ac.Scope, iam.CapRunEmulation),
	}
}

func writeCopilotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appcopilot.ErrDisabled), errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	case errors.Is(err, copilot.ErrEmptyMessage), errors.Is(err, copilot.ErrMessageTooLong):
		writeProblem(w, http.StatusBadRequest, "invalid message", err.Error())
	case errors.Is(err, appcopilot.ErrRateLimited):
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "too many messages", err.Error())
	case errors.Is(err, appcopilot.ErrNotApprover):
		writeProblem(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, appcopilot.ErrAcknowledgeFirst):
		writeProblem(w, http.StatusUnprocessableEntity, "authorisation not acknowledged", err.Error())
	case errors.Is(err, copilot.ErrNotPending):
		writeProblem(w, http.StatusConflict, "approval already decided", err.Error())
	case errors.Is(err, appcopilot.ErrIntentUnverified):
		writeProblem(w, http.StatusServiceUnavailable, "copilot unavailable", "The intent model failed verification.")
	default:
		writeProblem(w, http.StatusInternalServerError, "request failed", "")
	}
}

func threadResponse(t copilot.Thread) map[string]any {
	return map[string]any{
		"id": t.ID, "title": t.Title, "created_at": t.CreatedAt, "updated_at": t.UpdatedAt,
	}
}

func messageResponse(m copilot.Message) map[string]any {
	evidence := m.Evidence
	if evidence == nil {
		evidence = []copilot.Evidence{}
	}
	trace := m.ToolTrace
	if trace == nil {
		trace = []copilot.ToolCall{}
	}
	return map[string]any{
		"id": m.ID, "thread_id": m.ThreadID, "role": m.Role, "content": m.Content,
		"intent": m.Intent, "confidence": m.Confidence, "evidence": evidence, "tool_trace": trace,
		"model": m.Model, "prompt_tokens": m.PromptTokens, "completion_tokens": m.CompletionTokens,
		"meta": m.Meta, "created_at": m.CreatedAt,
	}
}

func approvalResponse(a copilot.Approval) map[string]any {
	return map[string]any{
		"id": a.ID, "thread_id": a.ThreadID, "message_id": a.MessageID, "requested_by": a.RequestedBy,
		"status": a.Status, "proposal": a.Proposal, "decided_by": a.DecidedBy, "decided_at": a.DecidedAt,
		"run_id": a.RunID, "note": a.Note, "created_at": a.CreatedAt,
		"authorisation_statement": emulation.AuthorisationStatement,
	}
}

func (h *copilotHandlers) status(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	writeJSON(w, http.StatusOK, h.svc.Status(r.Context(), ac.Membership.WorkspaceID))
}

type createThreadRequest struct {
	Title string `json:"title"`
}

func (h *copilotHandlers) createThread(w http.ResponseWriter, r *http.Request) {
	var req createThreadRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	t, err := h.svc.CreateThread(r.Context(), copilotActor(authFromContext(r.Context())), req.Title)
	if err != nil {
		writeCopilotError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, threadResponse(t))
}

func (h *copilotHandlers) listThreads(w http.ResponseWriter, r *http.Request) {
	threads, err := h.svc.ListThreads(r.Context(), copilotActor(authFromContext(r.Context())))
	if err != nil {
		writeCopilotError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(threads))
	for _, t := range threads {
		out = append(out, threadResponse(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": out})
}

func (h *copilotHandlers) getThread(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	v, err := h.svc.GetThread(r.Context(), copilotActor(authFromContext(r.Context())), id)
	if err != nil {
		writeCopilotError(w, err)
		return
	}
	msgs := make([]map[string]any, 0, len(v.Messages))
	for _, m := range v.Messages {
		msgs = append(msgs, messageResponse(m))
	}
	aps := make([]map[string]any, 0, len(v.Approvals))
	for _, a := range v.Approvals {
		aps = append(aps, approvalResponse(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"thread": threadResponse(v.Thread), "messages": msgs, "approvals": aps})
}

type sendMessageRequest struct {
	Content string              `json:"content"`
	Context copilot.PageContext `json:"context"`
}

// sendMessage streams one turn as server-sent events: intent, tool,
// evidence, token, reset, done (or error). Validation and rate-limit
// failures are answered as plain problem+json before the stream opens.
func (h *copilotHandlers) sendMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req sendMessageRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	rc := http.NewResponseController(w)
	started := false
	emit := func(e appcopilot.Event) {
		if !started {
			started = true
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
		}
		writeCopilotEvent(w, e)
		_ = rc.Flush()
	}
	err := h.svc.SendMessage(r.Context(), copilotActor(authFromContext(r.Context())), id, req.Content, req.Context, emit)
	if err == nil {
		return
	}
	if !started {
		writeCopilotError(w, err)
		return
	}
	// The stream is open: report the failure in-band. The detail stays
	// generic so internal errors never reach the client.
	writeCopilotEvent(w, appcopilot.Event{Type: "error", Data: map[string]any{"message": "the answer could not be completed"}})
	_ = rc.Flush()
}

// writeCopilotEvent writes one SSE frame. Every data line is JSON.
func writeCopilotEvent(w http.ResponseWriter, e appcopilot.Event) {
	var data any
	switch e.Type {
	case "token", "draft":
		s, _ := e.Data.(string)
		data = map[string]any{"text": s}
	case "reset":
		data = map[string]any{}
	case "evidence":
		ev, _ := e.Data.([]copilot.Evidence)
		if ev == nil {
			ev = []copilot.Evidence{}
		}
		data = ev
	case "done":
		d, _ := e.Data.(appcopilot.Done)
		out := map[string]any{"user_message": messageResponse(d.UserMessage), "message": messageResponse(d.Message), "approval": nil}
		if d.Approval != nil {
			out["approval"] = approvalResponse(*d.Approval)
		}
		data = out
	default:
		data = e.Data
	}
	b, err := json.Marshal(data)
	if err != nil {
		b = []byte(`{}`)
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b)
}

type approveRequest struct {
	AuthorisationAcknowledged bool `json:"authorisation_acknowledged"`
}

func (h *copilotHandlers) approve(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req approveRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	ap, run, err := h.svc.Approve(r.Context(), copilotActor(authFromContext(r.Context())), id, req.AuthorisationAcknowledged)
	if err != nil {
		writeCopilotError(w, err)
		return
	}
	out := map[string]any{"approval": approvalResponse(ap), "run": nil}
	if run != nil {
		out["run"] = runResponse(*run)
	}
	writeJSON(w, http.StatusOK, out)
}

type denyRequest struct {
	Note string `json:"note"`
}

func (h *copilotHandlers) deny(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req denyRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	ap, err := h.svc.Deny(r.Context(), copilotActor(authFromContext(r.Context())), id, req.Note)
	if err != nil {
		writeCopilotError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approval": approvalResponse(ap)})
}

// decodeOptionalJSON decodes a JSON body that may be empty.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return false
	}
	return true
}
