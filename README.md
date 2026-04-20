# rate-limiter-go

A production-considerate rate-limited API service written in Go using only the standard library.

## Features

- `POST /request` — accepts `{ user_id, payload }` and processes the request
- `GET /stats` — returns per-user request statistics (total, allowed, rejected)
- Sliding-window rate limiting: max **5 requests per user per minute**
- Concurrent-safe: accurate under parallel load (verified with `-race`)

## Quick Start

```bash
go run ./cmd/server
```

Server starts on port `8080` by default.

### Send a request

```bash
curl -X POST http://localhost:8080/request \
  -H "Content-Type: application/json" \
  -d '{"user_id": "alice", "payload": "hello world"}'
```

**200 OK (allowed):**
```json
{
  "status": "accepted",
  "user_id": "alice",
  "message": "Request processed successfully"
}
```

**429 Too Many Requests (rate limited):**
```json
{
  "error": "rate_limit_exceeded",
  "message": "rate limit of 5 requests per minute exceeded",
  "retry_after": 42
}
```

The `Retry-After` header is also set on 429 responses.

### Get stats

```bash
curl http://localhost:8080/stats
```

```json
{
  "stats": {
    "alice": {
      "total": 6,
      "allowed": 5,
      "rejected": 1
    }
  }
}
```

## Configuration

All settings are read from environment variables with sensible defaults.

| Variable              | Default | Description                        |
|-----------------------|---------|------------------------------------|
| `PORT`                | `8080`  | Listening port                     |
| `RATE_LIMIT`          | `5`     | Max requests per user per window   |
| `RATE_WINDOW_SECONDS` | `60`    | Rolling window size in seconds     |
| `READ_TIMEOUT`        | `5`     | HTTP read timeout (seconds)        |
| `WRITE_TIMEOUT`       | `10`    | HTTP write timeout (seconds)       |
| `IDLE_TIMEOUT`        | `120`   | Keep-alive idle timeout (seconds)  |

```bash
PORT=9090 RATE_LIMIT=10 go run ./cmd/server
```

## Running Tests

```bash
# All tests with race detector
go test -race ./...

# Specific package
go test -race ./internal/ratelimiter/...
```

The test suite includes:

- **`TestConcurrentAllow`** — 100 goroutines race to call `Allow` for the same user simultaneously; asserts exactly 5 succeed. This is the primary race-condition proof.
- **`TestConcurrentRateLimit`** — end-to-end: 20 concurrent HTTP requests, asserts exactly 5 get `200`.
- Window expiry, stats accuracy, method validation, `Retry-After` header, and empty-state responses.

## Project Structure

```
.
├── cmd/server/
│   ├── main.go               # Entry point, wiring, graceful shutdown
│   └── integration_test.go   # End-to-end HTTP tests
├── internal/
│   ├── handler/
│   │   ├── handler.go        # Handler struct and JSON helpers
│   │   ├── request.go        # POST /request
│   │   └── stats.go          # GET /stats
│   ├── ratelimiter/
│   │   ├── ratelimiter.go    # Limiter interface + sliding-window implementation
│   │   └── ratelimiter_test.go
│   └── store/
│       ├── store.go          # Store interface + in-memory implementation
│       └── store_test.go
└── go.mod
```

## Design Decisions

### Rate Limiting Algorithm: Sliding Window Log

Three common algorithms were considered:

| Algorithm | Accuracy | Notes |
|-----------|----------|-------|
| Fixed window counter | Poor — allows 2× burst at boundary | Simplest to implement |
| Token bucket | Good — smooth, burst-tolerant | Allows small bursts above stated rate |
| **Sliding window log** | **Exact** | No boundary burst; chosen here |

The sliding window log is the only algorithm that gives exactly "N requests in any rolling window". Memory usage is bounded at `limit` timestamps per user (5 here), which is negligible.

### Concurrency Model

Two-level locking ensures correctness without unnecessary contention:

1. **`SlidingWindowLimiter.mu`** (`sync.RWMutex`) — guards the user-to-bucket map. A write lock is taken only once per user (on first access); all subsequent calls use a read lock.
2. **`userBucket.mu`** (`sync.Mutex`) — guards each user's timestamp slice. Held for the entire prune-check-append sequence, making the check-then-allow operation atomic and race-free.
3. **`MemoryStore.mu`** (`sync.RWMutex`) — guards the stats map. `Stats()` uses a read lock; record operations use a write lock.

Lock ordering is always outer → inner. No cross-package calls are made while holding a lock, eliminating deadlock risk.

## Known Limitations

This service is intentionally scoped for a single-instance, in-memory deployment. A production system would need:

| Limitation | Production Fix |
|------------|---------------|
| In-process state — does not scale horizontally | Redis-backed limiter |
| Stats and rate-limit state lost on restart | DB-backed `Store` implementation (the `Store` interface is unchanged) |
| `user_id` is caller-supplied and unverified | JWT/API-key middleware; derive identity from the verified token |
| Unbounded memory growth as new users arrive | LRU eviction with a configurable max-user cap |
| No structured logging or metrics | Logging middleware + Prometheus `/metrics` endpoint |
| No TLS | Deploy behind a TLS-terminating reverse proxy (nginx, Caddy, AWS ALB) |
| No /health or /readiness endpoint ||

