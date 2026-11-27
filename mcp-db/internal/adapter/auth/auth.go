package auth

import (
	"context"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
	"github.com/SaaS/YouTube/mcp-db/pkg/security"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Authenticator struct {
	pool *pgxpool.Pool
}

func NewAuthenticator(pool *pgxpool.Pool) *Authenticator {
	return &Authenticator{pool: pool}
}

func (a *Authenticator) Authenticate(ctx context.Context, credential string) (entity.Agent, error) {
	if credential == "" {
		return entity.Agent{}, entity.ErrUnauthorized
	}
	presented := security.HashCredential(credential)
	rows, err := a.pool.Query(ctx, `
		SELECT id::text, agent_name, credential_hash, status, created_at::text
		FROM agent_registry
		WHERE status = $1`, entity.AgentStatusActive)
	if err != nil {
		return entity.Agent{}, entity.ErrUnavailable
	}
	defer rows.Close()

	var matched entity.Agent
	found := false
	for rows.Next() {
		var candidate entity.Agent
		var storedHash string
		var createdAt time.Time
		if err := rows.Scan(&candidate.ID, &candidate.Name, &storedHash, &candidate.Status, &createdAt); err != nil {
			return entity.Agent{}, entity.ErrUnavailable
		}
		if security.EqualHash(presented, storedHash) {
			matched = candidate
			matched.CreatedAt = createdAt.Format(time.RFC3339)
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return entity.Agent{}, entity.ErrUnavailable
	}
	if !found {
		return entity.Agent{}, entity.ErrUnauthorized
	}
	return matched, nil
}
