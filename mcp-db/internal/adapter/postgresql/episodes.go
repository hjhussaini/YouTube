package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createEpisode(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	number, err := requiredInt(call.Args, "episode_number")
	if err != nil {
		return nil, err
	}
	idea, err := requiredString(call.Args, "idea")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO episodes (series_id, episode_number, idea, duration_target)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, series_id::text, episode_number, idea, status,
		          duration_target, created_at, updated_at`,
		seriesID, number, idea, optionalInt(call.Args, "duration_target"))
}

func (s *Store) getEpisode(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	episodeID := argString(call.Args, "episode_id")
	if err := s.requireEpisode(ctx, call.UserID, episodeID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT e.id::text, e.series_id::text, e.episode_number, e.idea, e.status,
		       e.duration_target, e.created_at, e.updated_at
		FROM episodes e JOIN series s ON s.id = e.series_id
		WHERE e.id = $1 AND s.user_id = $2`, episodeID, call.UserID)
}

func (s *Store) listEpisodes(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT e.id::text, e.series_id::text, e.episode_number, e.idea, e.status,
		       e.duration_target, e.created_at, e.updated_at
		FROM episodes e JOIN series s ON s.id = e.series_id
		WHERE e.series_id = $1 AND s.user_id = $2
		ORDER BY e.episode_number ASC LIMIT $3 OFFSET $4`, limit, offset, seriesID, call.UserID)
}

func (s *Store) updateEpisodeStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	episodeID := argString(call.Args, "episode_id")
	if err := s.requireEpisode(ctx, call.UserID, episodeID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "pending", "generating", "generated",
		"review", "approved", "published", "failed")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	return s.queryOne(ctx, `
		UPDATE episodes SET status = $3, updated_at = now()
		WHERE id = $1 AND series_id IN (SELECT id FROM series WHERE user_id = $2)
		RETURNING id::text, series_id::text, episode_number, idea, status,
		          duration_target, created_at, updated_at`, episodeID, call.UserID, status)
}
