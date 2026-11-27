package config

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

func TestLoadAndApplyOverrides(t *testing.T) {
	t.Setenv("CLI_GATEWAY_ADDRESS", "gateway:9443")
	t.Setenv("CLI_GATEWAY_TLS", "false")
	t.Setenv("CLI_REQUEST_TIMEOUT", "12s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GatewayAddress != "gateway:9443" || cfg.GatewayTLS || cfg.RequestTimeout != 12*time.Second {
		t.Fatalf("loaded config = %+v", cfg)
	}

	address := "other:9443"
	tls := true
	cfg = cfg.Apply(Overrides{GatewayAddress: &address, GatewayTLS: &tls})
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.GatewayAddress != "other:9443" || !cfg.GatewayTLS {
		t.Fatalf("overridden config = %+v", cfg)
	}
	if filepath.Base(cfg.SessionPath) != "session.json" {
		t.Fatalf("session path = %q", cfg.SessionPath)
	}
}

func TestValidateRequiresGatewayAddress(t *testing.T) {
	t.Setenv("CLI_GATEWAY_ADDRESS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := cfg.Validate(); !errors.Is(err, entity.ErrConfig) {
		t.Fatalf("Validate error = %v, want ErrConfig", err)
	}
}
