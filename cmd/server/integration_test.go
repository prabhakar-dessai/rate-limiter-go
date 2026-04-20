package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"rate-limiter-go/internal/handler"
	"rate-limiter-go/internal/ratelimiter"
	"rate-limiter-go/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	memStore := store.NewMemoryStore()
	limiter := ratelimiter.NewSlidingWindowLimiter(5, time.Minute)
	h := handler.New(limiter, memStore)
	mux := http.NewServeMux()
	mux.HandleFunc("/request", h.HandleRequest)
	mux.HandleFunc("/stats", h.HandleStats)
	return httptest.NewServer(mux)
}

func postRequest(t *testing.T, srv *httptest.Server, userID, payload string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"user_id": userID, "payload": payload})
	resp, err := http.Post(srv.URL+"/request", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /request: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestRateLimitEnforced(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	for i := 0; i < 5; i++ {
		if code := postRequest(t, srv, "alice", "hello"); code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, code)
		}
	}
	if code := postRequest(t, srv, "alice", "hello"); code != http.StatusTooManyRequests {
		t.Fatalf("6th request: expected 429, got %d", code)
	}
}

// TestConcurrentRateLimit is the integration-level race-condition proof.
// 20 goroutines fire simultaneously; exactly 5 must receive 200.
func TestConcurrentRateLimit(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	const goroutines = 20
	var ok200 atomic.Int32
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			code := postRequest(t, srv, "concurrent_user", "data")
			if code == http.StatusOK {
				ok200.Add(1)
			}
		}()
	}
	wg.Wait()

	if ok200.Load() != 5 {
		t.Errorf("expected exactly 5 allowed, got %d", ok200.Load())
	}
}

func TestStatsEndpoint(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	postRequest(t, srv, "alice", "p1")
	postRequest(t, srv, "alice", "p2")
	for i := 0; i < 6; i++ {
		postRequest(t, srv, "bob", "p")
	}

	resp, err := http.Get(srv.URL + "/stats")
	if err != nil {
		t.Fatalf("GET /stats: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var out struct {
		Stats map[string]struct {
			Total    int64 `json:"total"`
			Allowed  int64 `json:"allowed"`
			Rejected int64 `json:"rejected"`
		} `json:"stats"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode stats: %v", err)
	}

	alice := out.Stats["alice"]
	if alice.Total != 2 || alice.Allowed != 2 || alice.Rejected != 0 {
		t.Errorf("alice stats incorrect: %+v", alice)
	}

	bob := out.Stats["bob"]
	if bob.Total != 6 || bob.Allowed != 5 || bob.Rejected != 1 {
		t.Errorf("bob stats incorrect: %+v", bob)
	}
}

func TestEmptyStatsResponse(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/stats")
	if err != nil {
		t.Fatalf("GET /stats: %v", err)
	}
	defer resp.Body.Close()

	var out map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(out["stats"]) != "{}" {
		t.Errorf("expected empty object, got %s", out["stats"])
	}
}

func TestMethodNotAllowed(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/request")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", resp.StatusCode)
	}

	resp2, err := http.Post(srv.URL+"/stats", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", resp2.StatusCode)
	}
}

func TestMissingFields(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	body, _ := json.Marshal(map[string]string{"user_id": "alice"})
	resp, err := http.Post(srv.URL+"/request", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestRetryAfterHeader(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	for i := 0; i < 5; i++ {
		postRequest(t, srv, "hdr_user", "x")
	}

	body, _ := json.Marshal(map[string]string{"user_id": "hdr_user", "payload": "x"})
	resp, err := http.Post(srv.URL+"/request", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429 response")
	}
}
