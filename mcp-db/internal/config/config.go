package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

type Config struct {
	HTTPAddress      string
	DatabaseURL      string
	TLSCertFile      string
	TLSKeyFile       string
	RequestTimeout   time.Duration
	LogLevel         string
	AgentCredentials map[string]string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddress:      getenv("MCP_DB_HTTP_ADDRESS", ":8080"),
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		TLSCertFile:      strings.TrimSpace(os.Getenv("MCP_DB_TLS_CERT_FILE")),
		TLSKeyFile:       strings.TrimSpace(os.Getenv("MCP_DB_TLS_KEY_FILE")),
		RequestTimeout:   duration("MCP_DB_REQUEST_TIMEOUT", 10*time.Second),
		LogLevel:         getenv("MCP_DB_LOG_LEVEL", "info"),
		AgentCredentials: map[string]string{},
	}
	for agent, env := range map[string]string{
		entity.AgentOrchestrator: "MCP_DB_ORCHESTRATOR_KEY",
		entity.AgentStory:        "MCP_DB_STORY_AGENT_KEY",
		entity.AgentCharacter:    "MCP_DB_CHARACTER_AGENT_KEY",
		entity.AgentContinuity:   "MCP_DB_CONTINUITY_AGENT_KEY",
	} {
		if key := strings.TrimSpace(os.Getenv(env)); key != "" {
			cfg.AgentCredentials[agent] = key
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return errors.New("MCP_DB_TLS_CERT_FILE and MCP_DB_TLS_KEY_FILE must be set together")
	}
	if c.RequestTimeout <= 0 {
		return errors.New("MCP_DB_REQUEST_TIMEOUT must be positive")
	}
	if len(c.AgentCredentials) == 0 {
		return errors.New("at least one MCP_DB_*_KEY credential is required")
	}
	return nil
}

func getenv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
		return parsed
	}
	return fallback
}

func (c Config) DSN() string { return fmt.Sprintf("%s", c.DatabaseURL) }
