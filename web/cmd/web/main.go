// Command web starts the web adapter/BFF server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	grpcadapter "github.com/SaaS/YouTube/web/internal/adapter/grpc"
	httpadapter "github.com/SaaS/YouTube/web/internal/adapter/http"
	"github.com/SaaS/YouTube/web/internal/adapter/session"
	"github.com/SaaS/YouTube/web/internal/app"
	"github.com/SaaS/YouTube/web/internal/config"
)

func main() { os.Exit(run()) }

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gateway, err := grpcadapter.New(ctx, grpcadapter.Options{
		Address:        cfg.GatewayAddress,
		TLS:            cfg.GatewayTLS,
		CAFile:         cfg.GatewayCAFile,
		ConnectTimeout: cfg.ConnectTimeout,
		RequestTimeout: cfg.RequestTimeout,
	})
	if err != nil {
		logger.Error("gateway connection failed", "error", err.Error())
		return 1
	}
	defer func() {
		if err := gateway.Close(); err != nil {
			logger.Error("gateway close failed", "error", err.Error())
		}
	}()

	sessions, err := session.New(cfg.SessionKey, cfg.SessionTTL)
	if err != nil {
		logger.Error("session store setup failed", "error", err.Error())
		return 1
	}
	service := app.New(gateway, sessions)
	handler := httpadapter.New(service, cfg.StaticDir, cfg.SecureCookies, logger).Handler()
	srv := &http.Server{
		Addr:              cfg.Address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if cfg.TLSCertFile != "" {
			errCh <- srv.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
			return
		}
		errCh <- srv.ListenAndServe()
	}()
	logger.Info("web listening", "address", cfg.Address)

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown failed", "error", err.Error())
			return 1
		}
		logger.Info("web stopped")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err.Error())
			return 1
		}
	}
	return 0
}

func logLevel(value string) slog.Level {
	switch strings.ToLower(value) {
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
