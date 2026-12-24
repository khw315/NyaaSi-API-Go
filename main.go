package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	docs "github.com/khw315/NyaaSi-API-Go/docs"
	"github.com/khw315/NyaaSi-API-Go/internal/httpapi"
	mcpserver "github.com/khw315/NyaaSi-API-Go/internal/mcp"
	"github.com/khw315/NyaaSi-API-Go/internal/storage"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

const (
	defaultPort            = "88"
	defaultCacheTTL        = 15 * time.Minute
	defaultDBPath          = "./data/nyaa.db"
	defaultShutdownTimeout = 10 * time.Second
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "2.2.0"

// @title           Nyaa-API
// @version         2.2.0
// @description     (Unofficial) Nyaa & Sukebei API built with Go
// @license.name    GPL-3.0 License
// @license.url     https://github.com/khw315/NyaaSi-API-Go/blob/master/LICENSE
// @BasePath        /

func parseCacheTTL(raw string) time.Duration {
	if raw == "" {
		return defaultCacheTTL
	}
	if raw == "0" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		log.Printf("Invalid CACHE_TTL %q (%v); falling back to %s", raw, err, defaultCacheTTL)
		return defaultCacheTTL
	}
	if d <= 0 {
		return 0
	}
	return d
}

func newService(site scraper.Site, baseURL string, cacheTTL time.Duration) httpapi.TorrentService {
	var opts []scraper.Option
	if baseURL != "" {
		opts = append(opts, scraper.WithBaseURL(baseURL))
	}
	var svc httpapi.TorrentService = scraper.NewClient(site, opts...)
	if cacheTTL > 0 {
		svc = httpapi.NewCachedTorrentService(svc, cacheTTL, httpapi.DefaultCacheMaxEntries)
	}
	return svc
}

func main() {
	mcpMode := flag.Bool("mcp", false, "Run as an MCP (Model Context Protocol) stdio server")
	flag.Parse()

	if *mcpMode {
		// Keep stdout reserved exclusively for JSON-RPC 2.0 MCP frames.
		log.SetOutput(os.Stderr)
	}

	// Set dynamic empty host so Swagger UI sends relative requests matching any port/domain.
	docs.SwaggerInfo.Host = ""
	docs.SwaggerInfo.Version = version

	cacheTTL := parseCacheTTL(os.Getenv("CACHE_TTL"))
	nyaaSvc := newService(scraper.NyaaSite, os.Getenv("NYAA_BASE_URL"), cacheTTL)
	sukebeiSvc := newService(scraper.SukebeiSite, os.Getenv("SUKEBEI_BASE_URL"), cacheTTL)

	var store storage.TorrentStore
	handlerOpts := []httpapi.HandlerOption{httpapi.WithVersion(version)}
	dbPath, dbEnabled := resolveDBPath(os.LookupEnv("DB_PATH"))
	if dbEnabled {
		sqliteStore, err := storage.NewSQLiteStore(dbPath)
		if err != nil {
			log.Fatalf("Failed to initialize embedded SQLite store (%s): %v", dbPath, err)
		}
		defer func() {
			if err := sqliteStore.Close(); err != nil {
				log.Printf("Error closing SQLite store: %v", err)
			}
		}()
		store = sqliteStore
		handlerOpts = append(handlerOpts, httpapi.WithStore(store), httpapi.WithDBCacheTTL(cacheTTL))
		log.Printf("Embedded SQLite storage enabled at %s", dbPath)
	}

	mcpCfg := mcpserver.ServerConfig{
		Nyaa:    nyaaSvc,
		Sukebei: sukebeiSvc,
		Store:   store,
		Version: version,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *mcpMode {
		log.Printf("Starting NyaaSi API (Go) %s MCP stdio server...", version)
		if err := mcpserver.RunStdio(ctx, mcpserver.NewServer(mcpCfg)); err != nil && !errors.Is(err, context.Canceled) {
			log.Fatalf("MCP stdio server error: %v", err)
		}
		return
	}

	handlerOpts = append(handlerOpts, httpapi.WithMCPHandler(mcpserver.NewHTTPHandler(mcpCfg)))
	handler := httpapi.NewHandler(nyaaSvc, sukebeiSvc, handlerOpts...)

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", port),
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Starting NyaaSi API (Go) %s on port %s (cache TTL: %s)...", version, port, cacheTTL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("Server error: %v", err)
		}
	case <-ctx.Done():
		log.Println("Shutdown signal received; draining active connections...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Fatalf("Graceful shutdown failed: %v", err)
		}
		log.Println("Server stopped cleanly.")
	}
}

func resolveDBPath(raw string, set bool) (string, bool) {
	if !set {
		return defaultDBPath, true
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "disabled") {
		return "", false
	}
	return trimmed, true
}
