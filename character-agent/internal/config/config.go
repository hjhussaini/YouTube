// Package config loads character-agent configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SaaS/YouTube/character-agent/pkg/contract"
)

// Config holds runtime configuration.
type Config struct {
	Address             string
	LogLevel            string
	ServerTLSCertFile   string
	ServerTLSKeyFile    string
	MCPDBURL            string
	MCPDBToken          string
	MCPDBSessionID      string
	OpenAIAPIKey        string
	OpenAIBaseURL       string
	OpenAIModel         string
	SystemPromptFile    string
	SystemPrompt        string
	ConnectTimeout      time.Duration
	RequestTimeout      time.Duration
	StoryAgentAddress   string
	ContinuityAgentAddr string
	A2ATLS              bool
	A2ACAFile           string
	A2AMethod           string
}

// Load reads and validates configuration.
func Load() (Config, error) {
	cfg := Config{
		Address:             envOr("GRPC_ADDRESS", ":9093"),
		LogLevel:            envOr("LOG_LEVEL", "info"),
		ServerTLSCertFile:   strings.TrimSpace(os.Getenv("CHARACTER_AGENT_TLS_CERT_FILE")),
		ServerTLSKeyFile:    strings.TrimSpace(os.Getenv("CHARACTER_AGENT_TLS_KEY_FILE")),
		MCPDBURL:            envOr("MCP_DB_URL", "http://mcp-db:8080/mcp"),
		MCPDBToken:          firstEnv("MCP_DB_AGENT_TOKEN", "MCP_DB_TOKEN"),
		MCPDBSessionID:      strings.TrimSpace(os.Getenv("MCP_DB_SESSION_ID")),
		OpenAIAPIKey:        strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		OpenAIBaseURL:       envOr("OPENAI_BASE_URL", "https://ollama.com/v1"),
		OpenAIModel:         envOr("OPENAI_MODEL", "gemma4"),
		SystemPromptFile:    strings.TrimSpace(os.Getenv("SYSTEM_PROMPT_FILE")),
		ConnectTimeout:      5 * time.Second,
		RequestTimeout:      30 * time.Second,
		StoryAgentAddress:   envOr("STORY_AGENT_ADDRESS", "story-agent:9094"),
		ContinuityAgentAddr: envOr("CONTINUITY_AGENT_ADDRESS", "continuity-agent:9095"),
		A2ATLS:              true,
		A2ACAFile:           strings.TrimSpace(os.Getenv("A2A_CA_FILE")),
		A2AMethod:           envOr("A2A_METHOD", contract.HandleTaskMethod),
	}

	var err error
	if cfg.ConnectTimeout, err = envDuration("CONNECT_TIMEOUT", cfg.ConnectTimeout); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeout, err = envDuration("REQUEST_TIMEOUT", cfg.RequestTimeout); err != nil {
		return Config{}, err
	}
	if cfg.A2ATLS, err = envBool("A2A_TLS", cfg.A2ATLS); err != nil {
		return Config{}, err
	}
	if cfg.SystemPrompt, err = loadPrompt(cfg.SystemPromptFile); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

func loadPrompt(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read system prompt %s: %w", path, err)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", fmt.Errorf("system prompt %s is empty", path)
	}
	return text, nil
}

// Validate checks required configuration values.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("GRPC_ADDRESS is required")
	}
	if strings.TrimSpace(c.MCPDBURL) == "" {
		return fmt.Errorf("MCP_DB_URL is required")
	}
	if strings.TrimSpace(c.MCPDBToken) == "" {
		return fmt.Errorf("MCP_DB_AGENT_TOKEN is required")
	}
	if strings.TrimSpace(c.OpenAIModel) == "" {
		return fmt.Errorf("OPENAI_MODEL is required")
	}
	if strings.TrimSpace(c.OpenAIBaseURL) == "" {
		return fmt.Errorf("OPENAI_BASE_URL is required")
	}
	if c.ConnectTimeout <= 0 || c.RequestTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if (c.ServerTLSCertFile == "") != (c.ServerTLSKeyFile == "") {
		return fmt.Errorf("CHARACTER_AGENT_TLS_CERT_FILE and CHARACTER_AGENT_TLS_KEY_FILE must be set together")
	}
	return nil
}

func envOr(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func envBool(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return parsed, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
