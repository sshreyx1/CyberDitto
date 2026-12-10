package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	appcontinuous "github.com/sshreyx1/cyberditto/services/api/internal/app/continuous"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// continuousHandlers back scan schedules, proven fixes and standing
// authorisations (docs/adr/0024).
type continuousHandlers struct {
	svc *appcontinuous.Service // nil: the feature is off and its routes 404
	iam *appiam.Service
}

func registerContinuousRoutes(mux *http.ServeMux, deps Deps) {
	h := &continuousHandlers{svc: deps.Continuous, iam: deps.IAM}
	mux.Handle("GET /api/v1/assets/{id}/scan-schedule", requireCapability(iam.CapViewAssets)(h.on(h.getSchedule)))
	mux.Handle("PUT /api/v1/assets/{id}/scan-schedule", requireCapability(iam.CapManageAssets)(h.on(h.putSchedule)))
	mux.Handle("DELETE /api/v1/assets/{id}/scan-schedule", requireCapability(iam.CapManageAssets)(h.on(h.deleteSchedule)))
	mux.Handle("GET /api/v1/assets/{id}/proven-fixes", requireCapability(iam.CapViewEmulation)(h.on(h.provenFixes)))
	mux.Handle("GET /api/v1/standing-authorisations", requireCapability(iam.CapViewEmulation)(h.on(h.listAuthorisations)))
	// Signing and revoking need the approver-gated emulation:run, like
	// starting a run; signing also needs the current password.
	mux.Handle("POST /api/v1/standing-authorisations", requireCapability(iam.CapRunEmulation)(h.on(h.createAuthorisation)))
	mux.Handle("POST /api/v1/standing-authorisations/{id}/revoke", requireCapability(iam.CapRunEmulation)(h.on(h.revokeAuthorisation)))
}

func (h *continuousHandlers) on(f http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.svc == nil {
			writeProblem(w, http.StatusNotFound, "not available", "continuous validation is not configured")
			return
		}
		f(w, r)
	})
}

func writeContinuousError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appcontinuous.ErrNotSchedulable):
		writeProblem(w, http.StatusConflict, "can't scan on a schedule", "This machine's scans come from uploads, so CyberDitto can't re-scan it by itself. Upload a new scan instead.")
	case errors.Is(err, continuous.ErrInvalidSchedule), errors.Is(err, continuous.ErrInvalidAuthorisation),
		errors.Is(err, appcontinuous.ErrNotProven), errors.Is(err, appcontinuous.ErrTwinNotOfMachine),
		errors.Is(err, appcontinuous.ErrTooManyTests), errors.Is(err, appcontinuous.ErrNotAcknowledged):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid request", err.Error())
	case errors.Is(err, appcontinuous.ErrNotApprover), errors.Is(err, appiam.ErrTokenFromToken):
		writeProblem(w, http.StatusForbidden, "forbidden", "Only an approver, signed in to the console, can do this.")
	case errors.Is(err, appiam.ErrWrongPassword):
		writeProblem(w, http.StatusUnauthorized, "wrong password", "The current password is not correct.")
	case errors.Is(err, appiam.ErrBusy):
		w.Header().Set("Retry-After", "5")
		writeProblem(w, http.StatusServiceUnavailable, "busy", "Too many sign-ins in progress. Try again in a few seconds.")
	case errors.Is(err, ports.ErrActiveAuthorisationExists):
		writeProblem(w, http.StatusConflict, "already authorised", err.Error())
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	default:
		serverError(w, err, "request failed")
	}
}

func scheduleResponse(s *continuous.ScanSchedule) any {
	if s == nil {
		return nil
	}
	var weekday *int
	if s.Weekday != nil {
		v := int(*s.Weekday)
		weekday = &v
	}
	return map[string]any{
		"id": s.ID, "cadence": s.Cadence, "weekday": weekday, "time": continuous.FormatTimeOfDay(s.MinuteOfDay),
		"timezone": s.Timezone, "enabled": s.Enabled, "next_run_at": s.NextRunAt, "last_run_at": s.LastRunAt,
		"last_result": s.LastResult, "updated_at": s.UpdatedAt,
	}
}

func scheduledScanResponse(s ports.ScheduledScan) map[string]any {
	undone := s.UndoneControls
	if undone == nil {
		undone = []string{}
	}
	return map[string]any{
		"scan_id": s.ScanRequestID, "created_at": s.CreatedAt, "checked_at": s.CheckedAt, "outcome": s.Outcome,
		"detail": s.Detail, "undone_controls": undone, "run_id": s.RunID,
	}
}

func (h *continuousHandlers) getSchedule(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	v, err := h.svc.GetSchedule(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	recent := make([]map[string]any, 0, len(v.Recent))
	for _, s := range v.Recent {
		recent = append(recent, scheduledScanResponse(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schedulable": v.Schedulable, "reason": v.Reason, "schedule": scheduleResponse(v.Schedule), "recent": recent,
	})
}

type putScheduleRequest struct {
	Cadence  string `json:"cadence"`
	Weekday  *int   `json:"weekday"`
	Time     string `json:"time"`
	Timezone string `json:"timezone"`
	Enabled  *bool  `json:"enabled"`
}

func (h *continuousHandlers) putSchedule(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req putScheduleRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	enabled := req.Enabled == nil || *req.Enabled
	s, err := h.svc.PutSchedule(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, appcontinuous.ScheduleInput{
		Cadence: continuous.Cadence(req.Cadence), Weekday: req.Weekday, Time: req.Time, Timezone: req.Timezone, Enabled: enabled,
	})
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, scheduleResponse(&s))
}

func (h *continuousHandlers) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteSchedule(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id); err != nil {
		writeContinuousError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *continuousHandlers) provenFixes(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	fixes, twins, err := h.svc.ProvenFixes(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	tw := make([]map[string]any, 0, len(twins))
	for _, t := range twins {
		tw = append(tw, map[string]any{"id": t.ID, "name": t.Name, "state": t.State, "snapshot_id": t.SnapshotID})
	}
	if fixes == nil {
		fixes = []continuous.ProvenFix{}
	}
	for i := range fixes {
		if fixes[i].Tests == nil {
			fixes[i].Tests = []continuous.ProvingTest{}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"fixes": fixes, "twins": tw})
}

func authorisationResponse(v appcontinuous.AuthorisationView, now time.Time) map[string]any {
	a := v.Authorisation
	runs := make([]map[string]any, 0, len(v.Runs))
	for _, sr := range v.Runs {
		runs = append(runs, map[string]any{
			"id": sr.ID, "reason": sr.Reason, "control_ids": sr.ControlIDs, "run_id": sr.RunID, "detail": sr.Detail, "created_at": sr.CreatedAt,
		})
	}
	var every *string
	if a.ValidateEvery != nil {
		v := string(*a.ValidateEvery)
		every = &v
	}
	return map[string]any{
		"id": a.ID, "asset_id": a.AssetID, "twin_id": a.TwinID, "control_ids": a.ControlIDs, "test_guids": a.TestGUIDs,
		"max_runs": a.MaxRuns, "period": a.Period, "validate_every": every, "next_validation_at": a.NextValidationAt,
		"statement": a.Statement, "note": a.Note, "created_by": a.CreatedBy, "created_at": a.CreatedAt,
		"expires_at": a.ExpiresAt, "revoked_at": a.RevokedAt, "revoked_by": a.RevokedBy, "active": a.Active(now), "runs": runs,
	}
}

func (h *continuousHandlers) listAuthorisations(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	var assetID *uuid.UUID
	if v := r.URL.Query().Get("asset_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid asset_id", "must be a UUID")
			return
		}
		assetID = &id
	}
	list, err := h.svc.ListAuthorisations(r.Context(), ac.Membership.WorkspaceID, assetID)
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, authorisationResponse(v, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authorisations": out,
		"statement":      continuous.StandingStatement,
		"limits": map[string]any{
			"max_days": continuous.MaxAuthorisationDays, "max_runs_per_period": continuous.MaxRunsPerPeriod,
		},
	})
}

type createAuthorisationRequest struct {
	AssetID       string   `json:"asset_id"`
	TwinID        string   `json:"twin_id"`
	ControlIDs    []string `json:"control_ids"`
	MaxRuns       int      `json:"max_runs"`
	Period        string   `json:"period"`
	ValidateEvery string   `json:"validate_every"`
	ExpiresInDays int      `json:"expires_in_days"`
	Note          string   `json:"note"`
	Acknowledged  bool     `json:"authorisation_acknowledged"`
	Password      string   `json:"password"`
}

func (h *continuousHandlers) createAuthorisation(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	var req createAuthorisationRequest
	if !decodeStrictJSON(w, r, &req) {
		return
	}
	assetID, err1 := uuid.Parse(req.AssetID)
	twinID, err2 := uuid.Parse(req.TwinID)
	if err1 != nil || err2 != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request", "asset_id and twin_id must be UUIDs")
		return
	}
	// The password check comes first and also refuses an API token: a
	// standing permission outlives the session that grants it.
	if err := h.iam.Reauthenticate(r.Context(), ac, req.Password, "standing_authorisation.create"); err != nil {
		writeContinuousError(w, err)
		return
	}
	in := appcontinuous.AuthorisationInput{
		AssetID: assetID, TwinID: twinID, ControlIDs: req.ControlIDs, MaxRuns: req.MaxRuns,
		Period: continuous.Period(req.Period), ExpiresInDays: req.ExpiresInDays, Note: req.Note, Acknowledged: req.Acknowledged,
	}
	if req.ValidateEvery != "" {
		p := continuous.Period(req.ValidateEvery)
		in.ValidateEvery = &p
	}
	a, err := h.svc.CreateAuthorisation(r.Context(), ac.Membership, in)
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, authorisationResponse(appcontinuous.AuthorisationView{Authorisation: a}, time.Now()))
}

func (h *continuousHandlers) revokeAuthorisation(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	a, err := h.svc.RevokeAuthorisation(r.Context(), ac.Membership, id)
	if err != nil {
		writeContinuousError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, authorisationResponse(appcontinuous.AuthorisationView{Authorisation: a}, time.Now()))
}
