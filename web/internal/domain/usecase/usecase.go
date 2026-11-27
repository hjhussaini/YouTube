// Package usecase defines web adapter ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
)

// Gateway forwards structured requests to the API gateway.
type Gateway interface {
	Handle(ctx context.Context, req entity.Request) (entity.Response, error)
}

// Sessions stores server-side browser sessions.
type Sessions interface {
	Create(ctx context.Context, session entity.Session) (string, error)
	Get(ctx context.Context, id string) (entity.Session, error)
	Save(ctx context.Context, id string, session entity.Session) error
	Delete(ctx context.Context, id string) error
}
