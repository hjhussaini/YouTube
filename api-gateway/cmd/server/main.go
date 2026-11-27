// Command server starts the API gateway gRPC server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/SaaS/YouTube/api-gateway/internal/adapter/grpcclient"
	"github.com/SaaS/YouTube/api-gateway/internal/adapter/grpcserver"
	"github.com/SaaS/YouTube/api-gateway/internal/app"
	"github.com/SaaS/YouTube/api-gateway/internal/config"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	authClient, err := grpcclient.New(ctx, grpcclient.Options{
		Address:        cfg.AuthAddress,
		TLS:            cfg.AuthTLS,
		CAFile:         cfg.AuthCAFile,
		ConnectTimeout: cfg.ConnectTimeout,
		RequestTimeout: cfg.RequestTimeout,
	})
	if err != nil {
		logger.Error("auth-server connection failed", "error", err.Error())
		return 1
	}
	defer closeClient(logger, "auth-server", authClient)

	orchestratorClient, err := grpcclient.New(ctx, grpcclient.Options{
		Address:        cfg.OrchestratorAddress,
		TLS:            cfg.OrchestratorTLS,
		CAFile:         cfg.OrchestratorCAFile,
		ConnectTimeout: cfg.ConnectTimeout,
		RequestTimeout: cfg.RequestTimeout,
	})
	if err != nil {
		logger.Error("orchestrator connection failed", "error", err.Error())
		return 1
	}
	defer closeClient(logger, "orchestrator", orchestratorClient)

	router := app.New(authClient, orchestratorClient)
	serverOptions, err := serverOptions(cfg)
	if err != nil {
		logger.Error("server TLS setup failed", "error", err.Error())
		return 1
	}
	server := grpc.NewServer(serverOptions...)
	grpcServer := grpcserver.New(router, logger)
	serviceDesc := grpcServer.ServiceDesc()
	server.RegisterService(&serviceDesc, grpcServer)

	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		logger.Error("listen failed", "error", err.Error(), "address", cfg.Address)
		return 1
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()
	logger.Info("api-gateway listening", "address", cfg.Address)

	select {
	case <-ctx.Done():
		server.GracefulStop()
		logger.Info("api-gateway stopped")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logger.Error("server failed", "error", err.Error())
			return 1
		}
	}
	return 0
}

func serverOptions(cfg config.Config) ([]grpc.ServerOption, error) {
	if cfg.ServerTLSCertFile == "" {
		return nil, nil
	}
	creds, err := credentials.NewServerTLSFromFile(cfg.ServerTLSCertFile, cfg.ServerTLSKeyFile)
	if err != nil {
		return nil, fmt.Errorf("load server TLS certificate: %w", err)
	}
	return []grpc.ServerOption{grpc.Creds(creds)}, nil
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

func closeClient(logger *slog.Logger, name string, client interface{ Close() error }) {
	if err := client.Close(); err != nil {
		logger.Error("connection close failed", "service", name, "error", err.Error())
	}
}
