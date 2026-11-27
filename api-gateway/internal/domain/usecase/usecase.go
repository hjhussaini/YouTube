// Package usecase defines API gateway ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/api-gateway/internal/domain/entity"
)

// AuthClient calls auth-server over gRPC.
type AuthClient interface {
	Login(ctx context.Context, username string, password string) (entity.AuthResult, error)
	Refresh(ctx context.Context, refreshToken string) (entity.AuthResult, error)
	VerifySession(ctx context.Context, accessToken string, resource string) (entity.Identity, error)
	Logout(ctx context.Context, accessToken string, refreshToken string) error
}

// OrchestratorClient forwards authenticated workflow requests.
type OrchestratorClient interface {
	HandleWorkflow(ctx context.Context, req entity.WorkflowRequest) (entity.Response, error)
}

// Router routes client requests to auth-server or the orchestrator.
type Router interface {
	Handle(ctx context.Context, req entity.Request) (entity.Response, error)
}
