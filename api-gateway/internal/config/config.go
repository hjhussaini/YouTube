// Package config loads API gateway configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config is the API gateway runtime configuration.
type Config struct {
	Address             string
	AuthAddress         string
	OrchestratorAddress string
	ConnectTimeout      time.Duration
	RequestTimeout      time.Duration
	ServerTLSCertFile   string
	ServerTLSKeyFile    string
	AuthTLS             bool
	AuthCAFile          string
	OrchestratorTLS     bool
	OrchestratorCAFile  string
	LogLevel            string
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		Address:             envOr("GRPC_ADDRESS", ":9090"),
		AuthAddress:         envOr("AUTH_SERVER_ADDRESS", "auth-server:9091"),
		OrchestratorAddress: envOr("ORCHESTRATOR_ADDRESS", "orchestrator:9092"),
		ConnectTimeout:      5 * time.Second,
		RequestTimeout:      30 * time.Second,
		ServerTLSCertFile:   os.Getenv("GATEWAY_TLS_CERT_FILE"),
		ServerTLSKeyFile:    os.Getenv("GATEWAY_TLS_KEY_FILE"),
		AuthTLS:             true,
		AuthCAFile:          os.Getenv("AUTH_SERVER_CA_FILE"),
		OrchestratorTLS:     true,
		OrchestratorCAFile:  os.Getenv("ORCHESTRATOR_CA_FILE"),
		LogLevel:            envOr("LOG_LEVEL", "info"),
	}

	var err error
	if cfg.AuthTLS, err = envBool("AUTH_SERVER_TLS", cfg.AuthTLS); err != nil {
		return Config{}, err
	}
	if cfg.OrchestratorTLS, err = envBool("ORCHESTRATOR_TLS", cfg.OrchestratorTLS); err != nil {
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
	if c.AuthAddress == "" {
		return fmt.Errorf("AUTH_SERVER_ADDRESS is required")
	}
	if c.OrchestratorAddress == "" {
		return fmt.Errorf("ORCHESTRATOR_ADDRESS is required")
	}
	if c.ConnectTimeout <= 0 || c.RequestTimeout <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if (c.ServerTLSCertFile == "") != (c.ServerTLSKeyFile == "") {
		return fmt.Errorf("GATEWAY_TLS_CERT_FILE and GATEWAY_TLS_KEY_FILE must be set together")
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
	if !ok {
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
	if !ok {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
