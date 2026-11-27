package usecase

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

type AgentAuthenticator interface {
	Authenticate(ctx context.Context, credential string) (entity.Agent, error)
}

type ToolRegistry interface {
	Seed(ctx context.Context, tools []entity.Tool, grants map[string][]string, credentialHashes map[string]string) error
	ListGrantedTools(ctx context.Context, agentID string) ([]entity.Tool, error)
	GetGrantedTool(ctx context.Context, agentID string, toolName string) (entity.Tool, error)
}

type DataStore interface {
	Execute(ctx context.Context, call entity.ToolCall, tool entity.Tool) (map[string]any, error)
}

type AuditStore interface {
	Record(ctx context.Context, audit entity.Audit) error
}
