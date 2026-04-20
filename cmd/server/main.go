package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"rate-limiter-go/internal/handler"
	"rate-limiter-go/internal/ratelimiter"
	"rate-limiter-go/internal/store"
)

func main() {
	port := envOrDefault("PORT", "8080")
	rateLimit := envIntOrDefault("RATE_LIMIT", 5)
	windowSeconds := envIntOrDefault("RATE_WINDOW_SECONDS", 60)
	readTimeout := envIntOrDefault("READ_TIMEOUT", 5)
	writeTimeout := envIntOrDefault("WRITE_TIMEOUT", 10)
	idleTimeout := envIntOrDefault("IDLE_TIMEOUT", 120)

	memStore := store.NewMemoryStore()
	limiter := ratelimiter.NewSlidingWindowLimiter(
		rateLimit,
		time.Duration(windowSeconds)*time.Second,
	)

	h := handler.New(limiter, memStore)

	mux := http.NewServeMux()
	mux.HandleFunc("/request", h.HandleRequest)
	mux.HandleFunc("/stats", h.HandleStats)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  time.Duration(readTimeout) * time.Second,
		WriteTimeout: time.Duration(writeTimeout) * time.Second,
		IdleTimeout:  time.Duration(idleTimeout) * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("server listening on :%s (rate_limit=%d req/%ds)", port, rateLimit, windowSeconds)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("ListenAndServe: %v", err)
		}
	}()

	<-quit
	log.Println("shutdown signal received")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("graceful shutdown failed: %v", err)
	}
	log.Println("server stopped")
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
