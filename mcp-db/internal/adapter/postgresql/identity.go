package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) getIdentity(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	return s.queryOne(ctx, `
		SELECT id::text, username, email, display_name, created_at, updated_at
		FROM users WHERE id = $1`, call.UserID)
}
