// Package config loads orchestrator configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SaaS/YouTube/orchestrator/pkg/contract"
)

// Config is the orchestrator runtime configuration.
type Config struct {
	Address             string
	LogLevel            string
	ServerTLSCertFile   string
	ServerTLSKeyFile    string
	MCPDBURL            string
	MCPDBToken          string
	MCPDBSessionID      string
	ConnectTimeout      time.Duration
	RequestTimeout      time.Duration
	CharacterAgentAddr  string
	StoryAgentAddr      string
	ContinuityAgentAddr string
	A2ATLS              bool
	A2ACAFile           string
	A2AMethod           string
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		Address:             envOr("GRPC_ADDRESS", ":9092"),
		LogLevel:            envOr("LOG_LEVEL", "info"),
		ServerTLSCertFile:   os.Getenv("ORCHESTRATOR_TLS_CERT_FILE"),
		ServerTLSKeyFile:    os.Getenv("ORCHESTRATOR_TLS_KEY_FILE"),
		MCPDBURL:            envOr("MCP_DB_URL", "http://mcp-db:8080/mcp"),
		MCPDBToken:          os.Getenv("MCP_DB_AGENT_TOKEN"),
		MCPDBSessionID:      os.Getenv("MCP_DB_SESSION_ID"),
		ConnectTimeout:      5 * time.Second,
		RequestTimeout:      30 * time.Second,
		CharacterAgentAddr:  envOr("CHARACTER_AGENT_ADDRESS", "character-agent:9093"),
		StoryAgentAddr:      envOr("STORY_AGENT_ADDRESS", "story-agent:9094"),
		ContinuityAgentAddr: envOr("CONTINUITY_AGENT_ADDRESS", "continuity-agent:9095"),
		A2ATLS:              true,
		A2ACAFile:           os.Getenv("A2A_CA_FILE"),
		A2AMethod:           envOr("A2A_METHOD", contract.DefaultA2AMethod),
	}

	var err error
	if cfg.A2ATLS, err = envBool("A2A_TLS", cfg.A2ATLS); err != nil {
		return Config{}, err
	}
	if cfg.ConnectTimeout, err = envDuration("CONNECT_TIMEOUT", cfg.ConnectTimeout); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeout, err = envDuration("REQUEST_TIMEOUT", cfg.RequestTimeout); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

// Validate checks required configuration values.
func (c Config) Validate() error {
	if c.Address == "" {
		return fmt.Errorf("GRPC_ADDRESS is required")
	}
	if strings.TrimSpace(c.MCPDBURL) == "" {
		return fmt.Errorf("MCP_DB_URL is required")
	}
	if c.CharacterAgentAddr == "" || c.StoryAgentAddr == "" || c.ContinuityAgentAddr == "" {
		return fmt.Errorf("agent addresses are required")
	}
	if c.A2AMethod == "" || !strings.HasPrefix(c.A2AMethod, "/") {
		return fmt.Errorf("A2A_METHOD must be an absolute gRPC method path")
	}
	if c.ConnectTimeout <= 0 || c.RequestTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if (c.ServerTLSCertFile == "") != (c.ServerTLSKeyFile == "") {
		return fmt.Errorf("ORCHESTRATOR_TLS_CERT_FILE and ORCHESTRATOR_TLS_KEY_FILE must be set together")
	}
	return nil
}

func envOr(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return parsed, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
