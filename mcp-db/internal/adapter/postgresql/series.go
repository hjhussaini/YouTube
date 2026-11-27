package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createSeries(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	name, err := requiredString(call.Args, "name")
	if err != nil {
		return nil, err
	}
	purpose, err := requiredString(call.Args, "purpose")
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "active", "active", "paused", "completed", "archived")
	if err != nil {
		return nil, err
	}
	language := argString(call.Args, "language")
	if language == "" {
		language = "en"
	}
	return s.queryOne(ctx, `
		INSERT INTO series (user_id, name, purpose, tone, target_audience, language,
		                    naming_style, art_style, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, user_id::text, name, purpose, tone, target_audience, language,
		          naming_style, art_style, status, created_at, updated_at`,
		call.UserID, name, purpose, optionalString(call.Args, "tone"),
		optionalString(call.Args, "target_audience"), language,
		optionalString(call.Args, "naming_style"), optionalString(call.Args, "art_style"), status)
}

func (s *Store) getSeries(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT id::text, user_id::text, name, purpose, tone, target_audience, language,
		       naming_style, art_style, status, created_at, updated_at
		FROM series WHERE id = $1 AND user_id = $2`, seriesID, call.UserID)
}

func (s *Store) listSeries(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT id::text, user_id::text, name, purpose, tone, target_audience, language,
		       naming_style, art_style, status, created_at, updated_at
		FROM series WHERE user_id = $1
		ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, limit, offset, call.UserID)
}

func (s *Store) updateSeries(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "active", "paused", "completed", "archived")
	if err != nil {
		return nil, err
	}
	var statusArg any
	if status != "" {
		statusArg = status
	}
	return s.queryOne(ctx, `
		UPDATE series SET
			name = COALESCE($3, name),
			purpose = COALESCE($4, purpose),
			tone = COALESCE($5, tone),
			target_audience = COALESCE($6, target_audience),
			language = COALESCE($7, language),
			naming_style = COALESCE($8, naming_style),
			art_style = COALESCE($9, art_style),
			status = COALESCE($10, status),
			updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING id::text, user_id::text, name, purpose, tone, target_audience, language,
		          naming_style, art_style, status, created_at, updated_at`,
		seriesID, call.UserID, optionalString(call.Args, "name"),
		optionalString(call.Args, "purpose"), optionalString(call.Args, "tone"),
		optionalString(call.Args, "target_audience"), optionalString(call.Args, "language"),
		optionalString(call.Args, "naming_style"), optionalString(call.Args, "art_style"), statusArg)
}
