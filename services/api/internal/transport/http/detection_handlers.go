package http

import (
	"errors"
	"net/http"

	appdetections "github.com/sshreyx1/cyberditto/services/api/internal/app/detections"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type detectionHandlers struct {
	svc *appdetections.Service
}

func newDetectionHandlers(runs *appemulation.Service) *detectionHandlers {
	return &detectionHandlers{svc: appdetections.New(runs)}
}

// forRun: GET /api/v1/runs/{id}/detections — the pinned SigmaHQ rules
// replayed on each test's recorded events, and time to alert.
func (h *detectionHandlers) forRun(w http.ResponseWriter, r *http.Request) {
	ac := authFromContext(r.Context())
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	rep, err := h.svc.ForRun(r.Context(), ac.Membership.WorkspaceID, id)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			writeProblem(w, http.StatusNotFound, "run not found", "")
			return
		}
		serverError(w, err, "request failed")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
