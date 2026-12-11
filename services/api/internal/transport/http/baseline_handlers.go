package http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// baselineHandlers serve "Test a baseline" (docs/adr/0028): propose a
// baseline, have an approver approve an uploaded one, validate it on a
// twin, read the result.
type baselineHandlers struct {
	svc *appemulation.Service
}

func baselineResponse(b baseline.Baseline) map[string]any {
	return map[string]any{
		"id":          b.ID,
		"name":        b.Name,
		"source":      b.Source,
		"format":      b.Plan.Format,
		"filename":    b.Filename,
		"sha256":      b.SHA256,
		"status":      b.Status,
		"description": b.Plan.Description,
		"items":       b.Plan.Items,
		"not_applied": b.Plan.NotApplied,
		"notes":       b.Plan.Notes,
		"created_by":  b.CreatedBy,
		"created_at":  b.CreatedAt,
		"approved_by": b.ApprovedBy,
		"approved_at": b.ApprovedAt,
	}
}

// baselineError maps the app layer's refusals; it reports whether it
// wrote a response.
func baselineError(w http.ResponseWriter, err error) bool {
	var empty *appemulation.EmptyPlanError
	switch {
	case err == nil:
		return false
	case errors.As(err, &empty):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"type": "about:blank", "title": "nothing in this baseline can be applied", "status": http.StatusUnprocessableEntity,
			"detail": "every entry is listed under not_applied with the reason", "not_applied": empty.Plan.NotApplied,
		})
	case errors.Is(err, baseline.ErrInvalid):
		writeProblem(w, http.StatusUnprocessableEntity, "the file was refused", err.Error())
	case errors.Is(err, baseline.ErrNoTemplates), errors.Is(err, appemulation.ErrBadBaselineName):
		writeProblem(w, http.StatusBadRequest, "invalid baseline", err.Error())
	case errors.Is(err, appemulation.ErrBaselinesUnavailable):
		writeProblem(w, http.StatusNotFound, "baseline validation is not available", "")
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	case errors.Is(err, appemulation.ErrNotApprover):
		writeProblem(w, http.StatusForbidden, "only an approver can approve a baseline", "")
	case errors.Is(err, ports.ErrBaselineNotPending):
		writeProblem(w, http.StatusConflict, "the baseline is not waiting for approval", "")
	case errors.Is(err, ports.ErrBaselineChanged):
		writeProblem(w, http.StatusConflict, "the approval does not match the stored file", "reload the baseline and review it again")
	case errors.Is(err, appemulation.ErrBaselineNotRunnable):
		writeProblem(w, http.StatusConflict, "the baseline needs an approver's approval first", err.Error())
	case errors.Is(err, appemulation.ErrNothingToTest):
		writeProblem(w, http.StatusBadRequest, "nothing to test", err.Error())
	case errors.Is(err, ports.ErrTwinBusy):
		writeProblem(w, http.StatusConflict, "twin busy", "another run is already using this twin; start this one when it finishes")
	case errors.Is(err, appemulation.ErrUnknownScenario):
		writeProblem(w, http.StatusBadRequest, "unknown scenario", "")
	default:
		serverError(w, err, "baseline request failed")
	}
	return true
}

func (h *baselineHandlers) templates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"fixes": baseline.TemplateFixes(), "presets": baseline.Presets(),
		"limits": map[string]any{"max_upload_bytes": baseline.MaxUploadBytes, "max_settings": baseline.MaxItems},
	})
}

type createBaselineRequest struct {
	Name          string   `json:"name"`
	Source        string   `json:"source"`
	ControlIDs    []string `json:"control_ids,omitempty"`
	Filename      string   `json:"filename,omitempty"`
	ContentBase64 string   `json:"content_base64,omitempty"`
}

func (h *baselineHandlers) create(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	var req createBaselineRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	in := appemulation.CreateBaselineRequest{Name: req.Name}
	switch req.Source {
	case string(baseline.SourceTemplates):
		if len(req.ControlIDs) > 200 {
			writeProblem(w, http.StatusBadRequest, "invalid baseline", "too many fixes")
			return
		}
		in.ControlIDs = req.ControlIDs
	case string(baseline.SourceUpload):
		if base64.StdEncoding.DecodedLen(len(req.ContentBase64)) > baseline.MaxUploadBytes+3 {
			writeProblem(w, http.StatusUnprocessableEntity, "the file was refused", "the file is larger than 256 KiB")
			return
		}
		raw, err := base64.StdEncoding.DecodeString(req.ContentBase64)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid request body", "content_base64 must be base64")
			return
		}
		in.Upload, in.Filename, in.Content = true, req.Filename, raw
	default:
		writeProblem(w, http.StatusBadRequest, "invalid source", `source must be "templates" or "upload"`)
		return
	}
	b, err := h.svc.CreateBaseline(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, in)
	if baselineError(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, baselineResponse(b))
}

func (h *baselineHandlers) list(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	list, err := h.svc.ListBaselines(r.Context(), ac.Membership.WorkspaceID)
	if baselineError(w, err) {
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, b := range list {
		out = append(out, baselineResponse(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{"baselines": out})
}

func (h *baselineHandlers) get(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	b, err := h.svc.GetBaseline(r.Context(), ac.Membership.WorkspaceID, id)
	if baselineError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, baselineResponse(b))
}

// regressionPack answers which attacks a baseline test on this twin
// always runs, so the console can say so before anything starts.
func (h *baselineHandlers) regressionPack(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	twinID, err := uuid.Parse(r.URL.Query().Get("twin_id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid twin_id", "twin_id is required and must be a UUID")
		return
	}
	proven, pack, err := h.svc.RegressionPack(r.Context(), ac.Membership.WorkspaceID, twinID)
	if baselineError(w, err) {
		return
	}
	if proven == nil {
		proven = []baseline.ProvenFix{}
	}
	if pack == nil {
		pack = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"twin_id": twinID, "test_guids": pack, "proven": proven})
}

type approveBaselineRequest struct {
	SHA256 string `json:"sha256"`
}

func (h *baselineHandlers) approve(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req approveBaselineRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.SHA256 == "" {
		writeProblem(w, http.StatusBadRequest, "invalid request body", "sha256 of the reviewed file is required")
		return
	}
	b, err := h.svc.ApproveBaseline(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, iam.Can(ac.Membership, iam.CapRunEmulation), id, req.SHA256)
	if baselineError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, baselineResponse(b))
}

type startValidationRequest struct {
	TwinID                    string   `json:"twin_id"`
	ScenarioIDs               []string `json:"scenario_ids,omitempty"`
	AuthorisationAcknowledged bool     `json:"authorisation_acknowledged"`
}

func (h *baselineHandlers) validate(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req startValidationRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	twinID, err := uuid.Parse(req.TwinID)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid twin_id", "twin_id is required and must be a UUID")
		return
	}
	if len(req.ScenarioIDs) > 20 {
		writeProblem(w, http.StatusBadRequest, "too many scenarios", "")
		return
	}
	run, err := h.svc.StartBaseline(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, iam.Can(ac.Membership, iam.CapRunEmulation),
		appemulation.BaselineRunRequest{TwinID: twinID, BaselineID: id, ScenarioIDs: req.ScenarioIDs, Acknowledged: req.AuthorisationAcknowledged})
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, runResponse(run))
	case errors.Is(err, appemulation.ErrPreflightFailed):
		writeJSON(w, http.StatusUnprocessableEntity, runResponse(run))
	default:
		baselineError(w, err)
	}
}

func validationResponse(v ports.BaselineValidation, b *baseline.Baseline, run map[string]any) map[string]any {
	out := map[string]any{
		"run_id": v.RunID, "baseline_id": v.BaselineID, "report": v.Report, "created_at": v.CreatedAt,
	}
	if b != nil {
		out["baseline"] = baselineResponse(*b)
	}
	if run != nil {
		out["run"] = run
	}
	return out
}

func (h *baselineHandlers) listValidations(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	list, err := h.svc.ListValidations(r.Context(), ac.Membership.WorkspaceID)
	if baselineError(w, err) {
		return
	}
	names := map[uuid.UUID]string{}
	if all, err := h.svc.ListBaselines(r.Context(), ac.Membership.WorkspaceID); err == nil {
		for _, b := range all {
			names[b.ID] = b.Name
		}
	}
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		item := validationResponse(v, nil, nil)
		item["baseline_name"] = names[v.BaselineID]
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"validations": out})
}

func (h *baselineHandlers) getValidation(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "run_id")
	if !ok {
		return
	}
	v, run, b, err := h.svc.GetValidation(r.Context(), ac.Membership.WorkspaceID, id)
	if baselineError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, validationResponse(v, &b, runResponse(run)))
}
