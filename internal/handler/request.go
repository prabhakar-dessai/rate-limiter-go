package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type requestBody struct {
	UserID  string `json:"user_id"`
	Payload string `json:"payload"`
}

type requestSuccess struct {
	Status  string `json:"status"`
	UserID  string `json:"user_id"`
	Message string `json:"message"`
}

func (h *Handler) HandleRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is accepted", 0)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var body requestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request body must be valid JSON", 0)
		return
	}

	if body.UserID == "" || body.Payload == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "user_id and payload are required", 0)
		return
	}

	allowed, retryAfter := h.limiter.Allow(body.UserID)
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded",
			fmt.Sprintf("rate limit of %d requests per minute exceeded", 5),
			retryAfter,
		)
		h.store.RecordRejected(body.UserID)
		return
	}

	h.store.RecordAllowed(body.UserID)
	writeJSON(w, http.StatusOK, requestSuccess{
		Status:  "accepted",
		UserID:  body.UserID,
		Message: "Request processed successfully",
	})
}
