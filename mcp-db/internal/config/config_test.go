package config

import (
	"testing"
	"time"
)

func TestLoadRequiresDatabaseAndCredential(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("MCP_DB_ORCHESTRATOR_KEY", "")
	t.Setenv("MCP_DB_STORY_AGENT_KEY", "")
	t.Setenv("MCP_DB_CHARACTER_AGENT_KEY", "")
	t.Setenv("MCP_DB_CONTINUITY_AGENT_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing DATABASE_URL error")
	}
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing agent credential error")
	}
}

func TestLoadParsesAgentCredentials(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("MCP_DB_ORCHESTRATOR_KEY", "orchestrator-key")
	t.Setenv("MCP_DB_STORY_AGENT_KEY", "")
	t.Setenv("MCP_DB_CHARACTER_AGENT_KEY", "")
	t.Setenv("MCP_DB_CONTINUITY_AGENT_KEY", "")
	t.Setenv("MCP_DB_REQUEST_TIMEOUT", "3s")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.RequestTimeout != 3*time.Second {
		t.Fatalf("unexpected timeout: %v", cfg.RequestTimeout)
	}
	if cfg.AgentCredentials["orchestrator"] != "orchestrator-key" {
		t.Fatalf("unexpected credentials: %+v", cfg.AgentCredentials)
	}
}

func TestValidateRequiresTLSPair(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://localhost/db", RequestTimeout: time.Second}
	cfg.AgentCredentials = map[string]string{"orchestrator": "key"}
	cfg.TLSCertFile = "/tmp/cert.pem"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected TLS pair error")
	}
}
