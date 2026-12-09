package http

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"

	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// scanHandlers back the console's "Scan this PC" button and the collector
// download for other machines.
type scanHandlers struct {
	assets        *appassets.Service
	assessments   *appassessments.Service
	scanner       ports.LocalScanner // nil: not offered
	collectorPath string
	// thisPCURL is the address a collector on the console user's own PC
	// uploads to when the API can't scan its host itself (it runs in a
	// container or VM). Empty: the console uses its own origin.
	thisPCURL string
}

func (h *scanHandlers) status(w http.ResponseWriter, r *http.Request) {
	available, reason := false, "scanning this machine is not configured"
	if h.scanner != nil {
		available, reason = h.scanner.Available()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"local_scan":          available,
		"local_scan_reason":   reason,
		"collector_available": h.collectorPath != "",
		"this_pc_url":         h.thisPCURL,
	})
}

// scanLocal runs the collector on the API's own machine (after the person
// there approves Windows' elevation prompt) and stores the snapshot for
// the asset, exactly as if it had been uploaded.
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
	if _, err := h.assets.Get(r.Context(), ac.Membership.WorkspaceID, id); err != nil {
		writeAssetError(w, err)
		return
	}
	if h.scanner == nil {
		writeProblem(w, http.StatusNotFound, "not available", "scanning this machine is not configured")
		return
	}
	if ok, reason := h.scanner.Available(); !ok {
		writeProblem(w, http.StatusConflict, "not available", reason)
		return
	}
	data, err := h.scanner.Scan(r.Context())
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, ports.ErrScanDeclined) {
			status = http.StatusConflict
		}
		writeProblem(w, status, "scan did not complete", err.Error())
		return
	}
	digest := sha256.Sum256(data)
	snap, err := h.assets.UploadSnapshot(r.Context(), ac.User.ID, ac.Membership.WorkspaceID, id, data, hex.EncodeToString(digest[:]))
	if err != nil {
		writeAssetError(w, err)
		return
	}
	snap.Data = nil
	out := snapshotResponse(snap)
	autoAssess(r, h.assessments, snap, out)
	writeJSON(w, http.StatusCreated, out)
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
