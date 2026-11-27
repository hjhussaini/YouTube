// Command server starts the orchestrator gRPC server.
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

	"github.com/SaaS/YouTube/orchestrator/internal/adapter/a2a"
	"github.com/SaaS/YouTube/orchestrator/internal/adapter/grpcserver"
	"github.com/SaaS/YouTube/orchestrator/internal/adapter/mcpdb"
	"github.com/SaaS/YouTube/orchestrator/internal/app"
	"github.com/SaaS/YouTube/orchestrator/internal/config"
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

	store := mcpdb.New(mcpdb.Options{
		Endpoint:  cfg.MCPDBURL,
		Token:     cfg.MCPDBToken,
		SessionID: cfg.MCPDBSessionID,
		Timeout:   cfg.RequestTimeout,
	})
	agentOptions := a2a.Options{
		Method:         cfg.A2AMethod,
		TLS:            cfg.A2ATLS,
		CAFile:         cfg.A2ACAFile,
		ConnectTimeout: cfg.ConnectTimeout,
		RequestTimeout: cfg.RequestTimeout,
	}
	agentOptions.Address = cfg.CharacterAgentAddr
	characterAgent, err := a2a.New(ctx, agentOptions)
	if err != nil {
		logger.Error("character-agent connection failed", "error", err.Error())
		return 1
	}
	defer closeClient(logger, "character-agent", characterAgent)

	agentOptions.Address = cfg.StoryAgentAddr
	storyAgent, err := a2a.New(ctx, agentOptions)
	if err != nil {
		logger.Error("story-agent connection failed", "error", err.Error())
		return 1
	}
	defer closeClient(logger, "story-agent", storyAgent)

	agentOptions.Address = cfg.ContinuityAgentAddr
	continuityAgent, err := a2a.New(ctx, agentOptions)
	if err != nil {
		logger.Error("continuity-agent connection failed", "error", err.Error())
		return 1
	}
	defer closeClient(logger, "continuity-agent", continuityAgent)

	agents := a2a.NewRouterFromClients(map[string]*a2a.Client{
		"character-agent":  characterAgent,
		"story-agent":      storyAgent,
		"continuity-agent": continuityAgent,
	})
	workflow := app.New(agents, store, store, logger)

	serverOptions, err := serverOptions(cfg)
	if err != nil {
		logger.Error("server TLS setup failed", "error", err.Error())
		return 1
	}
	server := grpc.NewServer(serverOptions...)
	workflowServer := grpcserver.New(workflow, logger)
	serviceDesc := workflowServer.ServiceDesc()
	server.RegisterService(&serviceDesc, workflowServer)

	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		logger.Error("listen failed", "error", err.Error(), "address", cfg.Address)
		return 1
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()
	logger.Info("orchestrator listening", "address", cfg.Address)

	select {
	case <-ctx.Done():
		server.GracefulStop()
		logger.Info("orchestrator stopped")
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
