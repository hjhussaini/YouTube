package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/SaaS/YouTube/auth-server/internal/adapter/grpcserver"
	"github.com/SaaS/YouTube/auth-server/internal/adapter/password"
	"github.com/SaaS/YouTube/auth-server/internal/adapter/postgresql"
	"github.com/SaaS/YouTube/auth-server/internal/adapter/token"
	"github.com/SaaS/YouTube/auth-server/internal/app"
	"github.com/SaaS/YouTube/auth-server/internal/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel()}))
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

	tokens, err := token.New(cfg.PrivateKeyPEM, cfg.PublicKeyPEM, cfg.KeyID, entityIssuer(), cfg.Audience, cfg.AccessTTL)
	if err != nil {
		logger.Error("jwt key setup failed", "error", err)
		os.Exit(1)
	}
	for kid, pemValue := range cfg.VerifyKeys {
		if err := tokens.AddVerificationKey(kid, pemValue); err != nil {
			logger.Error("verification key setup failed", "kid", kid, "error", err)
			os.Exit(1)
		}
	}

	service := app.New(store, tokens, password.New(cfg.ArgonMemory, cfg.ArgonIterations, cfg.ArgonThreads),
		cfg.RefreshTTL, cfg.LoginAttempts, cfg.LoginWindow, cfg.LoginLockout)
	if err := service.EnsureBootstrapAdmin(ctx, cfg.BootstrapUser, cfg.BootstrapPass); err != nil {
		logger.Error("bootstrap admin setup failed", "error", err)
		os.Exit(1)
	}

	options := []grpc.ServerOption{}
	if cfg.TLSCertFile != "" {
		creds, err := credentials.NewServerTLSFromFile(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			logger.Error("tls setup failed", "error", err)
			os.Exit(1)
		}
		options = append(options, grpc.Creds(creds))
	}
	server := grpc.NewServer(options...)
	grpcserver.Register(server, service)

	listener, err := net.Listen("tcp", cfg.GRPCAddress)
	if err != nil {
		logger.Error("listen failed", "address", cfg.GRPCAddress, "error", err)
		os.Exit(1)
	}
	errorsCh := make(chan error, 1)
	go func() {
		logger.Info("auth-server listening", "address", cfg.GRPCAddress)
		if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errorsCh <- err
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
	server.GracefulStop()
}

func logLevel() slog.Level {
	switch os.Getenv("AUTH_LOG_LEVEL") {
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

func entityIssuer() string { return "auth-server" }
