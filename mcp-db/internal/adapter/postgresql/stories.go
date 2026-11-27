package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createStory(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	episodeID := argString(call.Args, "episode_id")
	if err := s.requireEpisode(ctx, call.UserID, episodeID); err != nil {
		return nil, err
	}
	content, err := requiredString(call.Args, "content")
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "draft", "draft", "pending_confirmation")
	if err != nil {
		return nil, err
	}
	var version int
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM stories WHERE episode_id = $1`, episodeID).Scan(&version); err != nil {
		return nil, entity.ErrUnavailable
	}
	return s.queryOne(ctx, `
		INSERT INTO stories (episode_id, version, content, summary, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, episode_id::text, version, content, summary, status,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		episodeID, version, content, optionalString(call.Args, "summary"), status)
}

func (s *Store) getStory(ctx context.Context, call entity.ToolCall, approvedOnly bool) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT st.id::text, st.episode_id::text, st.version, st.content, st.summary,
		       st.status, st.confirmed_by::text, st.confirmed_at, st.created_at, st.updated_at
		FROM stories st JOIN episodes e ON e.id = st.episode_id
		JOIN series s ON s.id = e.series_id
		WHERE st.id = $1 AND s.user_id = $2 AND ($3::boolean = false OR st.status = 'approved')`,
		storyID, call.UserID, approvedOnly)
}

func (s *Store) listStories(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	episodeID := argString(call.Args, "episode_id")
	if err := s.requireEpisode(ctx, call.UserID, episodeID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT st.id::text, st.episode_id::text, st.version, st.content, st.summary,
		       st.status, st.confirmed_by::text, st.confirmed_at, st.created_at, st.updated_at
		FROM stories st JOIN episodes e ON e.id = st.episode_id
		JOIN series s ON s.id = e.series_id
		WHERE st.episode_id = $1 AND s.user_id = $2
		ORDER BY st.version DESC LIMIT $3 OFFSET $4`, limit, offset, episodeID, call.UserID)
}

func (s *Store) setStoryStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "draft", "pending_confirmation",
		"approved", "published", "rejected")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	var current string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM stories WHERE id = $1`, storyID).Scan(&current); err != nil {
		return nil, entity.ErrUnavailable
	}
	if current == entity.ConfirmationApproved && status != "published" {
		return nil, entity.ErrForbidden
	}
	var confirmedBy any
	if status == "approved" || status == "published" {
		confirmedBy = call.UserID
	}
	return s.queryOne(ctx, `
		UPDATE stories SET
			status = $3,
			confirmed_by = COALESCE($4, confirmed_by),
			confirmed_at = CASE WHEN $4::text IS NULL THEN confirmed_at ELSE now() END,
			updated_at = now()
		WHERE id = $1
		RETURNING id::text, episode_id::text, version, content, summary, status,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		storyID, call.UserID, status, confirmedBy)
}

func (s *Store) linkStoryCharacter(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	characterID := argString(call.Args, "character_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	if err := s.requireCharacter(ctx, call.UserID, characterID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO story_characters (story_id, character_id) VALUES ($1, $2)
		ON CONFLICT (story_id, character_id)
		DO UPDATE SET character_id = EXCLUDED.character_id
		RETURNING story_id::text, character_id::text`, storyID, characterID)
}

func (s *Store) listStoryCharacters(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT c.id::text, c.name, c.role, c.status
		FROM story_characters sc JOIN characters c ON c.id = sc.character_id
		JOIN stories st ON st.id = sc.story_id
		JOIN episodes e ON e.id = st.episode_id
		JOIN series s ON s.id = e.series_id
		WHERE sc.story_id = $1 AND s.user_id = $2
		ORDER BY c.name ASC LIMIT $3 OFFSET $4`, limit, offset, storyID, call.UserID)
}

func (s *Store) createStoryEditRequest(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	instruction, err := requiredString(call.Args, "instruction")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO story_edit_requests (story_id, requested_by, instruction)
		VALUES ($1, $2, $3)
		RETURNING id::text, story_id::text, requested_by::text, instruction,
		          status, created_at, resolved_at`,
		storyID, call.UserID, instruction)
}

func (s *Store) updateStoryEditRequest(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	requestID := argString(call.Args, "request_id")
	if err := s.requireEditRequest(ctx, call.UserID, requestID, true); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "pending", "applied", "rejected")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	return s.queryOne(ctx, `
		UPDATE story_edit_requests SET status = $3,
			resolved_at = CASE WHEN $3 IN ('applied', 'rejected') THEN now() ELSE resolved_at END
		WHERE id = $1
		RETURNING id::text, story_id::text, requested_by::text, instruction,
		          status, created_at, resolved_at`, requestID, call.UserID, status)
}

func (s *Store) createTitle(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	titleText, err := requiredString(call.Args, "title")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO titles (story_id, title, is_primary)
		VALUES ($1, $2, $3)
		RETURNING id::text, story_id::text, title, is_primary, created_at`,
		storyID, titleText, argBool(call.Args, "is_primary", false))
}

func (s *Store) listTitles(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT t.id::text, t.story_id::text, t.title, t.is_primary, t.created_at
		FROM titles t JOIN stories st ON st.id = t.story_id
		JOIN episodes e ON e.id = st.episode_id
		JOIN series s ON s.id = e.series_id
		WHERE t.story_id = $1 AND s.user_id = $2
		ORDER BY t.is_primary DESC, t.created_at DESC LIMIT $3 OFFSET $4`,
		limit, offset, storyID, call.UserID)
}

func (s *Store) setPrimaryTitle(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	storyID := argString(call.Args, "story_id")
	titleID := argString(call.Args, "title_id")
	if err := s.requireStory(ctx, call.UserID, storyID); err != nil {
		return nil, err
	}
	if err := s.requireTitle(ctx, call.UserID, titleID); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE titles SET is_primary = false WHERE story_id = $1`, storyID); err != nil {
		return nil, entity.ErrUnavailable
	}
	if _, err := tx.Exec(ctx, `UPDATE titles SET is_primary = true WHERE id = $1 AND story_id = $2`, titleID, storyID); err != nil {
		return nil, entity.ErrUnavailable
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, entity.ErrUnavailable
	}
	return map[string]any{"updated": true, "title_id": titleID}, nil
}
