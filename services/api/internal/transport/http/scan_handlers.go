package http

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// scanHandlers back the console's "Scan this PC" button, the helper that
// performs those scans when the API can't, and the collector download for
// other machines.
type scanHandlers struct {
	svc           *appscans.Service // nil: not offered
	helperKey     string
	collectorPath string
	// thisPCURL is the address a collector on the console user's own PC
	// uploads to when the API can't scan its host itself (it runs in a
	// container or VM). Empty: the console uses its own origin.
	thisPCURL string
}

func (h *scanHandlers) status(w http.ResponseWriter, r *http.Request) {
	available, reason := false, "scanning this machine is not configured"
	if h.svc != nil {
		available, reason = h.svc.Status(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"local_scan":          available,
		"local_scan_reason":   reason,
		"collector_available": h.collectorPath != "",
		"this_pc_url":         h.thisPCURL,
	})
}

func scanResponse(s ports.ScanRequest) map[string]any {
	return map[string]any{
		"id":            s.ID,
		"asset_id":      s.AssetID,
		"status":        s.Status,
		"detail":        s.Detail,
		"snapshot_id":   s.SnapshotID,
		"assessment_id": s.AssessmentID,
		"score":         s.Score,
		"created_at":    s.CreatedAt,
		"started_at":    s.StartedAt,
		"finished_at":   s.FinishedAt,
	}
}

// scanLocal queues a scan of the PC this server runs for. It returns at
// once; the scan runs in the background (after the person at the PC
// approves Windows' prompt) and the console follows it with GET /scans.
func (h *scanHandlers) scanLocal(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	if ac.TokenID != nil {
		// Only someone signed in to the console, i.e. able to answer the
		// prompt on this machine, can start a local scan.
		writeProblem(w, http.StatusForbidden, "forbidden", "scans of this machine can only be started from the console")
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if h.svc == nil {
		writeProblem(w, http.StatusNotFound, "not available", "scanning this machine is not configured")
		return
	}
	req, err := h.svc.Request(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id)
	if errors.Is(err, appscans.ErrUnavailable) {
		_, reason := h.svc.Status(r.Context())
		writeProblem(w, http.StatusConflict, "not available", reason)
		return
	}
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, scanResponse(req))
}

// list returns open scans and those finished since ?since (default: the
// last day), optionally for one ?asset_id.
func (h *scanHandlers) list(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	if h.svc == nil {
		writeJSON(w, http.StatusOK, map[string]any{"scans": []any{}})
		return
	}
	var assetID *uuid.UUID
	if v := r.URL.Query().Get("asset_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid asset_id", "must be a UUID")
			return
		}
		assetID = &id
	}
	since := time.Now().Add(-24 * time.Hour)
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid since", "must be an RFC 3339 time")
			return
		}
		since = t
	}
	reqs, err := h.svc.Queue.List(r.Context(), ac.Membership.WorkspaceID, assetID, since, 20)
	if err != nil {
		serverError(w, err, "request failed")
		return
	}
	out := make([]map[string]any, 0, len(reqs))
	for _, s := range reqs {
		out = append(out, scanResponse(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"scans": out})
}

func (h *scanHandlers) get(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if h.svc == nil {
		writeProblem(w, http.StatusNotFound, "not found", "")
		return
	}
	s, err := h.svc.Queue.Get(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, scanResponse(s))
}

// helperAuthorised checks the helper's key. Without a configured key the
// helper routes do not exist.
func (h *scanHandlers) helperAuthorised(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil || h.helperKey == "" {
		writeProblem(w, http.StatusNotFound, "not found", "")
		return false
	}
	got := r.Header.Get(scanHelperKeyHeader)
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(h.helperKey)) != 1 {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "")
		return false
	}
	return true
}

const (
	scanHelperKeyHeader   = "X-CD-Helper-Key"
	scanHelperOwnerHeader = "X-CD-Scan-Owner"
)

// helperClaim hands the helper the oldest queued scan (204: none). Each
// call also tells the console the helper is running.
func (h *scanHandlers) helperClaim(w http.ResponseWriter, r *http.Request) {
	if !h.helperAuthorised(w, r) {
		return
	}
	c, owner, err := h.svc.Claim(r.Context())
	if err != nil {
		serverError(w, err, "request failed")
		return
	}
	if c == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// The helper learns only what it needs to finish the scan.
	writeJSON(w, http.StatusOK, map[string]any{"id": c.ID, "owner": owner})
}

func (h *scanHandlers) helperClaimFor(w http.ResponseWriter, r *http.Request) (*ports.ScanClaim, string, bool) {
	if !h.helperAuthorised(w, r) {
		return nil, "", false
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return nil, "", false
	}
	owner := r.Header.Get(scanHelperOwnerHeader)
	c, err := h.svc.Queue.Claimed(r.Context(), id, owner)
	if err != nil {
		serverError(w, err, "request failed")
		return nil, "", false
	}
	if owner == "" || c == nil {
		writeProblem(w, http.StatusConflict, "not claimed", "this scan is not held by this helper any more")
		return nil, "", false
	}
	return c, owner, true
}

// helperResult takes the collector's snapshot, stores and assesses it.
func (h *scanHandlers) helperResult(w http.ResponseWriter, r *http.Request) {
	c, owner, ok := h.helperClaimFor(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			_ = h.svc.Fail(r.Context(), c.ID, owner, "the snapshot was too large")
			writeProblem(w, http.StatusRequestEntityTooLarge, "snapshot too large", "")
			return
		}
		writeProblem(w, http.StatusBadRequest, "could not read request body", "")
		return
	}
	res, err := h.svc.Complete(r.Context(), *c, owner, body)
	if err != nil && res.Error == "" {
		serverError(w, err, "request failed")
		return
	}
	if res.Error != "" {
		writeProblem(w, http.StatusUnprocessableEntity, "snapshot rejected", res.Error)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot_id": res.SnapshotID, "assessment_id": res.AssessmentID, "score": res.Score})
}

// helperFail records why the helper could not scan (the prompt was
// declined, the collector failed).
func (h *scanHandlers) helperFail(w http.ResponseWriter, r *http.Request) {
	c, owner, ok := h.helperClaimFor(w, r)
	if !ok {
		return
	}
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := h.svc.Fail(r.Context(), c.ID, owner, body.Error); err != nil {
		serverError(w, err, "request failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// collector serves the collector binary to a machine that will scan
// itself and upload with an upload token.
func (h *scanHandlers) collector(w http.ResponseWriter, r *http.Request) {
	if h.collectorPath == "" {
		writeProblem(w, http.StatusNotFound, "not found", "the collector isn't built on this server")
		return
	}
	f, err := os.Open(h.collectorPath)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "not found", "the collector isn't built on this server")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		serverError(w, err, "request failed")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="cyberditto-collector.exe"`)
	w.Header().Set("Content-Type", "application/vnd.microsoft.portable-executable")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "cyberditto-collector.exe", st.ModTime(), f)
}
