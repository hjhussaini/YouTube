// Package usecase defines the interfaces the CLI application depends on.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

// Gateway sends requests to the API gateway.
type Gateway interface {
	HandleRequest(ctx context.Context, req entity.GatewayRequest) (entity.GatewayResponse, error)
}

// SessionStore persists authentication state.
type SessionStore interface {
	Load(ctx context.Context) (entity.Session, error)
	Save(ctx context.Context, session entity.Session) error
	Clear(ctx context.Context) error
}

// HistoryStore persists the local transcript.
type HistoryStore interface {
	Append(ctx context.Context, message entity.Message) error
	Recent(ctx context.Context, limit int) ([]entity.Message, error)
	Clear(ctx context.Context) error
}

// Input reads terminal input.
type Input interface {
	ReadLine(ctx context.Context, prompt string, hidden bool) (string, error)
}

// Output writes terminal output.
type Output interface {
	Print(ctx context.Context, args ...any)
	Printf(ctx context.Context, format string, args ...any)
	Println(ctx context.Context, args ...any)
	IsInteractive(ctx context.Context) bool
}
