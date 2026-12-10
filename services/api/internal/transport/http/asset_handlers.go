package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// snapshotDigestHeader carries the SHA-256 the collector printed for the
// file being uploaded, so the server can detect a corrupted/truncated
// upload. Optional.
const snapshotDigestHeader = "X-Snapshot-SHA256"

type assetHandlers struct {
	svc         *appassets.Service
	assessments *appassessments.Service // assesses each new snapshot; nil skips
}

// autoAssess evaluates a snapshot as soon as it arrives, so its results
// are waiting when someone opens the asset. A failure here is not the
// upload's failure: the snapshot is stored either way and can be
// assessed by hand.
func autoAssess(r *http.Request, svc *appassessments.Service, snap asset.Snapshot, out map[string]any) {
	if svc == nil {
		return
	}
	ac := authFromContext(r.Context())
	id := snap.ID
	a, err := svc.Run(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, appassessments.Target{SnapshotID: &id})
	if err != nil {
		slog.Warn("automatic assessment failed", "snapshot", snap.ID, "error", err)
		return
	}
	out["assessment_id"] = a.ID
	out["score"] = a.Score
}

func assetResponse(a asset.Asset) map[string]any {
	return map[string]any{
		"id":           a.ID,
		"workspace_id": a.WorkspaceID,
		"name":         a.Name,
		"created_at":   a.CreatedAt,
		"updated_at":   a.UpdatedAt,
	}
}

func snapshotResponse(s asset.Snapshot) map[string]any {
	out := map[string]any{
		"id":         s.ID,
		"asset_id":   s.AssetID,
		"version":    s.Version,
		"sha256":     s.SHA256,
		"created_at": s.CreatedAt,
	}
	if s.Data != nil {
		out["data"] = s.Data
	}
	if s.Signature != "" {
		out["signature"] = s.Signature // verified | key_changed | unsigned
	}
	return out
}

// writeAssetError maps app/domain errors to HTTP status codes in one place.
// delete removes a machine with its snapshots and assessments.
func (h *assetHandlers) delete(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id); err != nil {
		writeAssetError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type renameAssetRequest struct {
	Name string `json:"name"`
}

func (h *assetHandlers) rename(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req renameAssetRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	a, err := h.svc.Rename(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, req.Name)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assetResponse(a))
}

// trustKey re-pins a machine to the key that signed one of its flagged
// snapshots (docs/adr/0023). Session only: a read token never trusts a key.
func (h *assetHandlers) trustKey(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	snapID, ok := pathUUID(w, r, "snapshot_id")
	if !ok {
		return
	}
	err := h.svc.TrustSnapshotKey(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, snapID)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ports.ErrNothingToTrust):
		writeProblem(w, http.StatusConflict, "key already trusted", "This snapshot was signed by the key the machine already trusts.")
	case errors.Is(err, appassets.ErrSigningDisabled):
		writeProblem(w, http.StatusNotImplemented, "snapshot signing is off", "")
	default:
		writeAssetError(w, err)
	}
}

func writeAssetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ports.ErrAssetHasTwins):
		writeProblem(w, http.StatusConflict, "machine has twins", "Destroy this machine's twins first, so no VM is left running in the lab.")
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not found", "")
	case errors.Is(err, asset.ErrInvalidName):
		writeProblem(w, http.StatusBadRequest, "invalid asset name", err.Error())
	case errors.Is(err, asset.ErrInvalidDocument):
		writeProblem(w, http.StatusBadRequest, "invalid snapshot", err.Error())
	case errors.Is(err, appassets.ErrDigestMismatch):
		writeProblem(w, http.StatusUnprocessableEntity, "snapshot digest mismatch", err.Error())
	case errors.Is(err, asset.ErrBadSignature):
		writeProblem(w, http.StatusUnprocessableEntity, "snapshot signature does not verify", "The snapshot was changed after the collector signed it, or the signature is malformed.")
	default:
		serverError(w, err, "request failed")
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid "+name, "must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

type createAssetRequest struct {
	Name string `json:"name"`
}

func (h *assetHandlers) create(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	var req createAssetRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}
	a, err := h.svc.Create(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, req.Name)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, assetResponse(a))
}

func (h *assetHandlers) list(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	as, err := h.svc.List(r.Context(), ac.Membership.WorkspaceID)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(as))
	for _, a := range as {
		out = append(out, assetResponse(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": out})
}

func (h *assetHandlers) get(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	a, err := h.svc.Get(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assetResponse(a))
}

// uploadSnapshot takes the collector's JSON output as the raw request
// body, exactly as written to disk — no wrapping envelope — so the digest
// the collector printed can be checked against the received bytes.
func (h *assetHandlers) uploadSnapshot(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeProblem(w, http.StatusRequestEntityTooLarge, "snapshot too large", "")
			return
		}
		writeProblem(w, http.StatusBadRequest, "could not read request body", "")
		return
	}
	snap, err := h.svc.UploadSnapshot(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, body, r.Header.Get(snapshotDigestHeader))
	if err != nil {
		writeAssetError(w, err)
		return
	}
	snap.Data = nil
	out := snapshotResponse(snap)
	autoAssess(r, h.assessments, snap, out)
	writeJSON(w, http.StatusCreated, out)
}

func (h *assetHandlers) listSnapshots(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	snaps, err := h.svc.ListSnapshots(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, snapshotResponse(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": out})
}

func (h *assetHandlers) getSnapshot(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s, err := h.svc.GetSnapshot(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshotResponse(s))
}
