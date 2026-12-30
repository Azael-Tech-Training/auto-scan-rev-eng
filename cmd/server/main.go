package main

import (
	"context"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"autos-scan-rev-eng/internal/upstream"
	"autos-scan-rev-eng/internal/web"
	staticassets "autos-scan-rev-eng/web"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":"+envOr("PORT", "8088")), "HTTP listen address")
	upstreamURL := flag.String("upstream-url", envOr("UPSTREAM_URL", upstream.DefaultBaseURL), "Opinautos upstream base URL")
	cacheTTL := flag.Duration("cache-ttl", envDuration("CACHE_TTL", 2*time.Minute), "In-memory TTL cache duration (0 disables cache)")
	upstreamTimeout := flag.Duration("upstream-timeout", envDuration("UPSTREAM_TIMEOUT", 15*time.Second), "HTTP timeout per upstream request")
	authHeader := flag.String("auth-header", os.Getenv("UPSTREAM_AUTH_HEADER"), "Optional Authorization header for upstream")
	cookieHeader := flag.String("cookie-header", os.Getenv("UPSTREAM_COOKIE"), "Optional Cookie header for upstream")
	flag.Parse()

	client := upstream.NewClient(upstream.Config{
		BaseURL:      *upstreamURL,
		CacheTTL:     *cacheTTL,
		Timeout:      *upstreamTimeout,
		AuthHeader:   *authHeader,
		CookieHeader: *cookieHeader,
	})

	subStatic, err := fs.Sub(staticassets.StaticFS, "static")
	if err != nil {
		log.Fatalf("load embedded static assets: %v", err)
	}

	srv, err := web.NewServer(client, subStatic)
	if err != nil {
		log.Fatalf("init web server: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("AutosScan Go + Datastar server listening on %s (upstream=%s cache=%s)", *addr, *upstreamURL, *cacheTTL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
