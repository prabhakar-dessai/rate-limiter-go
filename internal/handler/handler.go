package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"rate-limiter-go/internal/ratelimiter"
	"rate-limiter-go/internal/store"
)

// Handler holds injected dependencies. Fields are interfaces so the handler
// package has no knowledge of concrete implementations.
type Handler struct {
	limiter ratelimiter.Limiter
	store   store.Store
}

func New(l ratelimiter.Limiter, s store.Store) *Handler {
	return &Handler{limiter: l, store: s}
}

// writeJSON sets Content-Type, writes the status code, and encodes body as JSON.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}

// writeError writes a consistent JSON error response. retryAfter is only
// included in the body and Retry-After header when > 0.
func writeError(w http.ResponseWriter, status int, errCode, msg string, retryAfter int) {
	if retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	writeJSON(w, status, errorResponse{
		Error:      errCode,
		Message:    msg,
		RetryAfter: retryAfter,
	})
}

type errorResponse struct {
	Error      string `json:"error"`
	Message    string `json:"message"`
	RetryAfter int    `json:"retry_after,omitempty"`
}
