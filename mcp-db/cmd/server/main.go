package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/adapter/auth"
	"github.com/SaaS/YouTube/mcp-db/internal/adapter/mcpserver"
	"github.com/SaaS/YouTube/mcp-db/internal/adapter/postgresql"
	"github.com/SaaS/YouTube/mcp-db/internal/app"
	"github.com/SaaS/YouTube/mcp-db/internal/config"
	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
	"github.com/SaaS/YouTube/mcp-db/pkg/security"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level(cfg.LogLevel)}))
	slog.SetDefault(logger)

	store, err := postgresql.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := store.Migrate(ctx); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
	hashes := make(map[string]string, len(cfg.AgentCredentials))
	for agentName, credential := range cfg.AgentCredentials {
		hashes[agentName] = security.HashCredential(credential)
	}
	if err := store.Seed(ctx, entity.Catalog, entity.Grants, hashes); err != nil {
		logger.Error("registry seed failed", "error", err)
		os.Exit(1)
	}

	service := app.NewService(auth.NewAuthenticator(store.Pool()), store, store, store)
	handler := mcpserver.New(service, cfg.RequestTimeout, logger)
	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.RequestTimeout,
		WriteTimeout:      cfg.RequestTimeout,
		IdleTimeout:       60 * time.Second,
	}

	errorsCh := make(chan error, 1)
	go func() {
		logger.Info("mcp-db listening", "address", cfg.HTTPAddress)
		var serveErr error
		if cfg.TLSCertFile != "" {
			serveErr = server.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			serveErr = server.ListenAndServe()
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errorsCh <- serveErr
		}
		close(errorsCh)
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errorsCh:
		logger.Error("server stopped", "error", err)
	case <-signals:
		logger.Info("shutting down")
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
	}
}

func level(raw string) slog.Level {
	switch raw {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
