package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("GRPC_ADDRESS", "")
	t.Setenv("MCP_DB_URL", "")
	t.Setenv("CHARACTER_AGENT_ADDRESS", "")
	t.Setenv("STORY_AGENT_ADDRESS", "")
	t.Setenv("CONTINUITY_AGENT_ADDRESS", "")
	t.Setenv("A2A_TLS", "")
	t.Setenv("A2A_METHOD", "")
	t.Setenv("CONNECT_TIMEOUT", "")
	t.Setenv("REQUEST_TIMEOUT", "")
	t.Setenv("ORCHESTRATOR_TLS_CERT_FILE", "")
	t.Setenv("ORCHESTRATOR_TLS_KEY_FILE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Address != ":9092" || cfg.MCPDBURL != "http://mcp-db:8080/mcp" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if !cfg.A2ATLS || cfg.A2AMethod == "" {
		t.Fatalf("unexpected A2A config: %+v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	t.Setenv("A2A_TLS", "not-a-bool")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid boolean error")
	}

	t.Setenv("A2A_TLS", "false")
	t.Setenv("REQUEST_TIMEOUT", "0s")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid timeout error")
	}
}
