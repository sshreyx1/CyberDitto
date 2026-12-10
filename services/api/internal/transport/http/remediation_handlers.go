package http

import (
	"errors"
	"net/http"

	appremediation "github.com/sshreyx1/cyberditto/services/api/internal/app/remediation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type remediationHandlers struct {
	svc *appremediation.Service
}

func (h *remediationHandlers) plan(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	b, err := h.svc.PlanScoped(r.Context(), ac.Membership.WorkspaceID, id, onlyProven(r))
	if err != nil {
		writeRemediationError(w, err)
		return
	}
	fix := func(t remediation.Template) map[string]any {
		e := b.Evidence[t.ControlID]
		attacks := make([]map[string]any, 0, len(e.Attacks))
		for _, a := range e.Attacks {
			attacks = append(attacks, map[string]any{"technique_id": a.TechniqueID, "test_name": a.TestName, "before": a.Before, "after": a.After})
		}
		proof := e.Proof
		if proof == "" {
			proof = remediation.ProofUntested
		}
		return map[string]any{
			"control_id": t.ControlID, "summary": t.Summary, "reboot_required": t.RebootRequired, "risk": t.Risk,
			"proof": proof, "attacks": attacks,
		}
	}
	automated := make([]map[string]any, 0, len(b.Automated))
	for _, t := range b.Automated {
		automated = append(automated, fix(t))
	}
	skipped := make([]map[string]any, 0, len(b.Skipped))
	for _, t := range b.Skipped {
		skipped = append(skipped, fix(t))
	}
	manual := make([]map[string]any, 0, len(b.Manual))
	for _, m := range b.Manual {
		manual = append(manual, map[string]any{"control_id": m.ControlID, "title": m.Title, "remediation": m.Remediation})
	}
	var verified any
	if v := b.Verified; v != nil {
		verified = map[string]any{"run_id": v.RunID, "twin_id": v.TwinID, "at": v.At, "score_before": v.ScoreBefore, "score_after": v.ScoreAfter}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"filename": b.Filename, "automated": automated, "manual": manual, "skipped": skipped, "verified": verified,
	})
}

// onlyProven: ?only=proven keeps just the fixes a twin confirmed.
func onlyProven(r *http.Request) bool { return r.URL.Query().Get("only") == "proven" }

// script returns the bundle itself as a download.
func (h *remediationHandlers) script(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	b, err := h.svc.Export(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, onlyProven(r))
	if err != nil {
		writeRemediationError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+b.Filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.Script))
}

func writeRemediationError(w http.ResponseWriter, err error) {
	if errors.Is(err, ports.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, "assessment not found", "")
		return
	}
	serverError(w, err, "request failed")
}
