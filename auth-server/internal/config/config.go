package config

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	GRPCAddress     string
	TLSCertFile     string
	TLSKeyFile      string
	DatabaseURL     string
	PrivateKeyPEM   string
	PublicKeyPEM    string
	VerifyKeys      map[string]string
	KeyID           string
	Audience        string
	AccessTTL       time.Duration
	RefreshTTL      time.Duration
	ArgonMemory     uint32
	ArgonIterations uint32
	ArgonThreads    uint8
	LoginAttempts   int
	LoginWindow     time.Duration
	LoginLockout    time.Duration
	BootstrapUser   string
	BootstrapPass   string
}

func Load() (Config, error) {
	cfg := Config{
		GRPCAddress:     getenv("AUTH_GRPC_ADDRESS", ":9090"),
		TLSCertFile:     strings.TrimSpace(os.Getenv("AUTH_TLS_CERT_FILE")),
		TLSKeyFile:      strings.TrimSpace(os.Getenv("AUTH_TLS_KEY_FILE")),
		DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
		PrivateKeyPEM:   strings.TrimSpace(os.Getenv("AUTH_JWT_PRIVATE_KEY")),
		PublicKeyPEM:    strings.TrimSpace(os.Getenv("AUTH_JWT_PUBLIC_KEY")),
		VerifyKeys:      map[string]string{},
		KeyID:           getenv("AUTH_JWT_KID", "auth-server-1"),
		Audience:        getenv("AUTH_JWT_AUDIENCE", "youtube-platform"),
		AccessTTL:       duration("AUTH_ACCESS_TTL", 15*time.Minute),
		RefreshTTL:      duration("AUTH_REFRESH_TTL", 7*24*time.Hour),
		ArgonMemory:     uint32(intValue("AUTH_ARGON_MEMORY", 65536)),
		ArgonIterations: uint32(intValue("AUTH_ARGON_ITERATIONS", 3)),
		ArgonThreads:    uint8(intValue("AUTH_ARGON_PARALLELISM", 4)),
		LoginAttempts:   intValue("AUTH_LOGIN_MAX_ATTEMPTS", 5),
		LoginWindow:     duration("AUTH_LOGIN_WINDOW", 5*time.Minute),
		LoginLockout:    duration("AUTH_LOGIN_LOCKOUT", 15*time.Minute),
		BootstrapUser:   strings.TrimSpace(os.Getenv("AUTH_BOOTSTRAP_ADMIN_USERNAME")),
		BootstrapPass:   strings.TrimSpace(os.Getenv("AUTH_BOOTSTRAP_ADMIN_PASSWORD")),
	}
	if path := strings.TrimSpace(os.Getenv("AUTH_JWT_PRIVATE_KEY_FILE")); path != "" && cfg.PrivateKeyPEM == "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, errors.New("AUTH_JWT_PRIVATE_KEY_FILE could not be read")
		}
		cfg.PrivateKeyPEM = strings.TrimSpace(string(data))
	}
	if path := strings.TrimSpace(os.Getenv("AUTH_JWT_PUBLIC_KEY_FILE")); path != "" && cfg.PublicKeyPEM == "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, errors.New("AUTH_JWT_PUBLIC_KEY_FILE could not be read")
		}
		cfg.PublicKeyPEM = strings.TrimSpace(string(data))
	}
	if raw := strings.TrimSpace(os.Getenv("AUTH_JWT_VERIFY_KEYS")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg.VerifyKeys); err != nil {
			return Config{}, errors.New("AUTH_JWT_VERIFY_KEYS must be a JSON object")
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
	if c.PrivateKeyPEM == "" {
		return errors.New("an RSA private key is required")
	}
	if c.AccessTTL <= 0 || c.RefreshTTL <= 0 {
		return errors.New("token TTL values must be positive")
	}
	if c.ArgonMemory < 8192 || c.ArgonIterations < 1 || c.ArgonThreads < 1 {
		return errors.New("argon2 parameters are invalid")
	}
	if c.LoginAttempts < 1 || c.LoginWindow <= 0 || c.LoginLockout <= 0 {
		return errors.New("login rate limit parameters are invalid")
	}
	if (c.BootstrapUser == "") != (c.BootstrapPass == "") {
		return errors.New("bootstrap admin username and password must be set together")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return errors.New("TLS certificate and key must be set together")
	}
	return nil
}

func getenv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func intValue(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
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
