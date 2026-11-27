package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/SaaS/YouTube/auth-server/internal/config"
)

func TestLoadDefaultsAndVerifyKeys(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/auth?sslmode=disable")
	t.Setenv("AUTH_JWT_PRIVATE_KEY", "private-key")
	t.Setenv("AUTH_JWT_VERIFY_KEYS", `{"kid-2":"public-key-2"}`)
	t.Setenv("AUTH_ARGON_MEMORY", "8192")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GRPCAddress != ":9090" || cfg.KeyID != "auth-server-1" || cfg.AccessTTL != 15*time.Minute {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.VerifyKeys["kid-2"] != "public-key-2" {
		t.Fatalf("verify keys were not loaded: %+v", cfg.VerifyKeys)
	}
}

func TestLoadRequiresDatabaseAndKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("AUTH_JWT_PRIVATE_KEY", "")
	t.Setenv("AUTH_JWT_PRIVATE_KEY_FILE", "")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected database error, got %v", err)
	}

	t.Setenv("DATABASE_URL", "postgres://localhost:5432/auth")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "private key") {
		t.Fatalf("expected private key error, got %v", err)
	}
}
