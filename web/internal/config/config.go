// Package config loads web adapter configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config is runtime configuration for the web adapter.
type Config struct {
	Address          string
	GatewayAddress   string
	GatewayTLS       bool
	GatewayCAFile    string
	ConnectTimeout   time.Duration
	RequestTimeout   time.Duration
	SessionKey       string
	SessionTTL       time.Duration
	StaticDir        string
	TLSCertFile      string
	TLSKeyFile       string
	SecureCookies    bool
	AllowedOrigin    string
	LogLevel         string
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		Address:        envOr("WEB_ADDRESS", ":8080"),
		GatewayAddress: envOr("WEB_GATEWAY_ADDRESS", "api-gateway:9090"),
		GatewayTLS:     true,
		GatewayCAFile:  os.Getenv("WEB_GATEWAY_CA_FILE"),
		ConnectTimeout: 5 * time.Second,
		RequestTimeout: 30 * time.Second,
		SessionKey:     os.Getenv("WEB_SESSION_KEY"),
		SessionTTL:     24 * time.Hour,
		StaticDir:      envOr("WEB_STATIC_DIR", "public"),
		TLSCertFile:    os.Getenv("WEB_TLS_CERT_FILE"),
		TLSKeyFile:     os.Getenv("WEB_TLS_KEY_FILE"),
		SecureCookies:  true,
		AllowedOrigin:  os.Getenv("WEB_ALLOWED_ORIGIN"),
		LogLevel:       envOr("LOG_LEVEL", "info"),
	}
	var err error
	if cfg.GatewayTLS, err = envBool("WEB_GATEWAY_TLS", cfg.GatewayTLS); err != nil {
		return Config{}, err
	}
	if cfg.SecureCookies, err = envBool("WEB_SECURE_COOKIES", cfg.SecureCookies); err != nil {
		return Config{}, err
	}
	if cfg.ConnectTimeout, err = envDuration("WEB_CONNECT_TIMEOUT", cfg.ConnectTimeout); err != nil {
		return Config{}, err
	}
	if cfg.RequestTimeout, err = envDuration("WEB_REQUEST_TIMEOUT", cfg.RequestTimeout); err != nil {
		return Config{}, err
	}
	if cfg.SessionTTL, err = envDuration("WEB_SESSION_TTL", cfg.SessionTTL); err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

// Validate checks required configuration.
func (c Config) Validate() error {
	if c.Address == "" || c.GatewayAddress == "" {
		return fmt.Errorf("WEB_ADDRESS and WEB_GATEWAY_ADDRESS are required")
	}
	if c.SessionKey == "" {
		return fmt.Errorf("WEB_SESSION_KEY is required")
	}
	if c.ConnectTimeout <= 0 || c.RequestTimeout <= 0 || c.SessionTTL <= 0 {
		return fmt.Errorf("timeouts and session TTL must be positive")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return fmt.Errorf("WEB_TLS_CERT_FILE and WEB_TLS_KEY_FILE must be set together")
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return parsed, nil
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(v)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return parsed, nil
}
