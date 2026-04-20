package handler

import (
	"net/http"

	"rate-limiter-go/internal/store"
)

type statsResponse struct {
	Stats map[string]store.UserStats `json:"stats"`
}

func (h *Handler) HandleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is accepted", 0)
		return
	}

	snapshot := h.store.Stats()
	// Return an empty object rather than null when no requests have been made.
	if snapshot == nil {
		snapshot = make(map[string]store.UserStats)
	}
	writeJSON(w, http.StatusOK, statsResponse{Stats: snapshot})
}
