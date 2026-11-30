// Command server starts the character-agent A2A gRPC server.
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

	"github.com/SaaS/YouTube/character-agent/internal/adapter/a2a"
	"github.com/SaaS/YouTube/character-agent/internal/adapter/grpcserver"
	"github.com/SaaS/YouTube/character-agent/internal/adapter/mcpdb"
	"github.com/SaaS/YouTube/character-agent/internal/adapter/openai"
	"github.com/SaaS/YouTube/character-agent/internal/app"
	"github.com/SaaS/YouTube/character-agent/internal/config"
	"github.com/SaaS/YouTube/character-agent/pkg/contract"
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
	designer := openai.New(openai.Options{
		BaseURL:      cfg.OpenAIBaseURL,
		APIKey:       cfg.OpenAIAPIKey,
		Model:        cfg.OpenAIModel,
		SystemPrompt: cfg.SystemPrompt,
		Timeout:      cfg.RequestTimeout,
	})

	consultants := make(map[string]*a2a.Client)
	for name, address := range map[string]string{
		contract.AgentStory:      cfg.StoryAgentAddress,
		contract.AgentContinuity: cfg.ContinuityAgentAddr,
	} {
		client, err := a2a.New(a2a.Options{
			Address:        address,
			Method:         cfg.A2AMethod,
			TLS:            cfg.A2ATLS,
			CAFile:         cfg.A2ACAFile,
			ConnectTimeout: cfg.ConnectTimeout,
			RequestTimeout: cfg.RequestTimeout,
		})
		if err != nil {
			logger.Error("agent client setup failed", "agent", name, "error", err.Error())
			return 1
		}
		consultants[name] = client
	}
	service := app.New(store, designer, a2a.NewRouterFromClients(consultants))

	serverOptions, err := serverOptions(cfg)
	if err != nil {
		logger.Error("server TLS setup failed", "error", err.Error())
		return 1
	}
	server := grpc.NewServer(serverOptions...)
	characterServer := grpcserver.New(service, logger)
	serviceDesc := characterServer.ServiceDesc()
	server.RegisterService(&serviceDesc, characterServer)

	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		logger.Error("listen failed", "error", err.Error(), "address", cfg.Address)
		return 1
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()
	logger.Info("character-agent listening", "address", cfg.Address)

	select {
	case <-ctx.Done():
		server.GracefulStop()
		logger.Info("character-agent stopped")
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
