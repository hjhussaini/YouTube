package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createCanonFact(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	category, err := enum(call.Args, "category", "", "world", "character", "timeline",
		"relationship", "item")
	if err != nil {
		return nil, err
	}
	if category == "" {
		return nil, entity.Error("invalid_input", "The category argument is required.")
	}
	subject, err := requiredString(call.Args, "subject")
	if err != nil {
		return nil, err
	}
	factText, err := requiredString(call.Args, "fact")
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "draft", "draft", "pending_confirmation")
	if err != nil {
		return nil, err
	}
	storyID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "established_in_story", s.requireStory)
	if err != nil {
		return nil, err
	}
	versionID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "established_in_char_version", s.requireVersion)
	if err != nil {
		return nil, err
	}
	var version int
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM canon_facts
		WHERE series_id = $1 AND category = $2 AND subject = $3`, seriesID, category, subject).Scan(&version); err != nil {
		return nil, entity.ErrUnavailable
	}
	return s.queryOne(ctx, `
		INSERT INTO canon_facts (series_id, category, subject, fact, version,
		                         established_in_story, established_in_char_version,
		                         valid_from_episode, valid_to_episode, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text, series_id::text, category, subject, fact, version,
		          established_in_story::text, established_in_char_version::text,
		          valid_from_episode, valid_to_episode, status, superseded_by::text,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		seriesID, category, subject, factText, version, storyID, versionID,
		optionalInt(call.Args, "valid_from_episode"), optionalInt(call.Args, "valid_to_episode"), status)
}

func (s *Store) getCanonFact(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	factID := argString(call.Args, "canon_fact_id")
	if err := s.requireCanonFact(ctx, call.UserID, factID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT f.id::text, f.series_id::text, f.category, f.subject, f.fact, f.version,
		       f.established_in_story::text, f.established_in_char_version::text,
		       f.valid_from_episode, f.valid_to_episode, f.status, f.superseded_by::text,
		       f.confirmed_by::text, f.confirmed_at, f.created_at, f.updated_at
		FROM canon_facts f JOIN series s ON s.id = f.series_id
		WHERE f.id = $1 AND s.user_id = $2`, factID, call.UserID)
}

func (s *Store) listActiveCanonFacts(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	category, err := enum(call.Args, "category", "", "world", "character", "timeline", "relationship", "item")
	if err != nil {
		return nil, err
	}
	var categoryArg any
	if category != "" {
		categoryArg = category
	}
	return s.queryList(ctx, `
		SELECT f.id::text, f.series_id::text, f.category, f.subject, f.fact, f.version,
		       f.established_in_story::text, f.established_in_char_version::text,
		       f.valid_from_episode, f.valid_to_episode, f.status, f.superseded_by::text,
		       f.confirmed_by::text, f.confirmed_at, f.created_at, f.updated_at
		FROM canon_facts f JOIN series s ON s.id = f.series_id
		WHERE f.series_id = $1 AND s.user_id = $2 AND f.status = 'approved'
		  AND ($3::text IS NULL OR f.category = $3)
		  AND ($4::integer IS NULL OR f.valid_from_episode <= $4)
		  AND ($5::integer IS NULL OR f.valid_to_episode IS NULL OR f.valid_to_episode >= $5)
		ORDER BY f.category ASC, f.subject ASC, f.version DESC LIMIT $6 OFFSET $7`,
		limit, offset, seriesID, call.UserID, categoryArg,
		optionalInt(call.Args, "valid_from_episode"), optionalInt(call.Args, "valid_to_episode"))
}

func (s *Store) setCanonFactStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	factID := argString(call.Args, "canon_fact_id")
	if err := s.requireCanonFact(ctx, call.UserID, factID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "draft", "pending_confirmation",
		"approved", "superseded", "rejected")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	var current string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM canon_facts WHERE id = $1`, factID).Scan(&current); err != nil {
		return nil, entity.ErrUnavailable
	}
	if current == entity.ConfirmationApproved && status != "superseded" && status != "rejected" {
		return nil, entity.ErrForbidden
	}
	var confirmedBy any
	if status == "approved" {
		confirmedBy = call.UserID
	}
	return s.queryOne(ctx, `
		UPDATE canon_facts SET
			status = $3,
			confirmed_by = COALESCE($4, confirmed_by),
			confirmed_at = CASE WHEN $4::text IS NULL THEN confirmed_at ELSE now() END,
			updated_at = now()
		WHERE id = $1
		RETURNING id::text, series_id::text, category, subject, fact, version,
		          established_in_story::text, established_in_char_version::text,
		          valid_from_episode, valid_to_episode, status, superseded_by::text,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		factID, call.UserID, status, confirmedBy)
}

func (s *Store) supersedeCanonFact(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	factID := argString(call.Args, "canon_fact_id")
	if err := s.requireCanonFact(ctx, call.UserID, factID); err != nil {
		return nil, err
	}
	newFact, err := requiredString(call.Args, "fact")
	if err != nil {
		return nil, err
	}
	var existing struct {
		SeriesID string
		Category string
		Subject  string
		Version  int
		Status   string
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT series_id::text, category, subject, version, status FROM canon_facts WHERE id = $1`,
		factID).Scan(&existing.SeriesID, &existing.Category, &existing.Subject, &existing.Version, &existing.Status); err != nil {
		return nil, entity.ErrUnavailable
	}
	if existing.Status != entity.ConfirmationApproved {
		return nil, entity.ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	var nextVersion int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM canon_facts
		WHERE series_id = $1 AND category = $2 AND subject = $3`,
		existing.SeriesID, existing.Category, existing.Subject).Scan(&nextVersion); err != nil {
		return nil, entity.ErrUnavailable
	}
	row, err := queryOneFrom(ctx, tx, `
		INSERT INTO canon_facts (series_id, category, subject, fact, version,
		                         valid_from_episode, valid_to_episode, status,
		                         confirmed_by, confirmed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
		RETURNING id::text, series_id::text, category, subject, fact, version,
		          established_in_story::text, established_in_char_version::text,
		          valid_from_episode, valid_to_episode, status, superseded_by::text,
		          confirmed_by::text, confirmed_at, created_at, updated_at`,
		existing.SeriesID, existing.Category, existing.Subject, newFact, nextVersion,
		optionalInt(call.Args, "valid_from_episode"), optionalInt(call.Args, "valid_to_episode"),
		entity.ConfirmationApproved, call.UserID)
	if err != nil {
		return nil, err
	}
	newID := argString(row, "id")
	if _, err := tx.Exec(ctx, `
		UPDATE canon_facts SET status = 'superseded', superseded_by = $2, updated_at = now()
		WHERE id = $1`, factID, newID); err != nil {
		return nil, entity.ErrUnavailable
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, entity.ErrUnavailable
	}
	return row, nil
}

func (s *Store) createContinuityCheck(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	targetType, err := enum(call.Args, "target_type", "", "story", "character_version", "episode_idea")
	if err != nil {
		return nil, err
	}
	if targetType == "" {
		return nil, entity.Error("invalid_input", "The target_type argument is required.")
	}
	targetID, err := requiredString(call.Args, "target_id")
	if err != nil {
		return nil, err
	}
	switch targetType {
	case "story":
		err = s.requireStory(ctx, call.UserID, targetID)
	case "character_version":
		err = s.requireVersion(ctx, call.UserID, targetID)
	case "episode_idea":
		err = s.requireEpisode(ctx, call.UserID, targetID)
	}
	if err != nil {
		return nil, err
	}
	episodeID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "episode_id", s.requireEpisode)
	if err != nil {
		return nil, err
	}
	result, err := enum(call.Args, "result", "pass", "pass", "conflicts_found", "error")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO continuity_checks (series_id, target_type, target_id, episode_id, result, summary)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, series_id::text, target_type, target_id::text,
		          episode_id::text, result, summary, created_at`,
		seriesID, targetType, targetID, episodeID, result, optionalString(call.Args, "summary"))
}

func (s *Store) getContinuityCheck(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	checkID := argString(call.Args, "check_id")
	if err := s.requireCheck(ctx, call.UserID, checkID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT ch.id::text, ch.series_id::text, ch.target_type, ch.target_id::text,
		       ch.episode_id::text, ch.result, ch.summary, ch.created_at
		FROM continuity_checks ch JOIN series s ON s.id = ch.series_id
		WHERE ch.id = $1 AND s.user_id = $2`, checkID, call.UserID)
}

func (s *Store) createContinuityConflict(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	checkID := argString(call.Args, "check_id")
	if err := s.requireCheck(ctx, call.UserID, checkID); err != nil {
		return nil, err
	}
	description, err := requiredString(call.Args, "description")
	if err != nil {
		return nil, err
	}
	severity, err := enum(call.Args, "severity", "minor", "minor", "major", "blocking")
	if err != nil {
		return nil, err
	}
	owningAgent, err := enum(call.Args, "owning_agent", "story-agent", "story-agent",
		"character-agent", "orchestrator")
	if err != nil {
		return nil, err
	}
	factID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "canon_fact_id", s.requireCanonFact)
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO continuity_conflicts (check_id, canon_fact_id, description, severity,
		                                  suggested_resolution, owning_agent)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, check_id::text, canon_fact_id::text, description, severity,
		          suggested_resolution, owning_agent, status, resolution,
		          resolved_by::text, resolved_at, created_at`,
		checkID, factID, description, severity, optionalString(call.Args, "suggested_resolution"), owningAgent)
}

func (s *Store) listContinuityConflicts(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "open", "resolved", "waived")
	if err != nil {
		return nil, err
	}
	var statusArg any
	if status != "" {
		statusArg = status
	}
	return s.queryList(ctx, `
		SELECT cf.id::text, cf.check_id::text, cf.canon_fact_id::text, cf.description,
		       cf.severity, cf.suggested_resolution, cf.owning_agent, cf.status,
		       cf.resolution, cf.resolved_by::text, cf.resolved_at, cf.created_at
		FROM continuity_conflicts cf JOIN continuity_checks ch ON ch.id = cf.check_id
		JOIN series s ON s.id = ch.series_id
		WHERE ch.series_id = $1 AND s.user_id = $2
		  AND ($3::text IS NULL OR cf.status = $3)
		ORDER BY cf.created_at DESC, cf.id DESC LIMIT $4 OFFSET $5`,
		limit, offset, seriesID, call.UserID, statusArg)
}

func (s *Store) resolveContinuityConflict(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	conflictID := argString(call.Args, "conflict_id")
	if err := s.requireConflict(ctx, call.UserID, conflictID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "resolved", "resolved", "waived")
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		UPDATE continuity_conflicts SET
			status = $3,
			resolution = COALESCE($4, resolution),
			resolved_by = $2,
			resolved_at = now()
		WHERE id = $1
		RETURNING id::text, check_id::text, canon_fact_id::text, description, severity,
		          suggested_resolution, owning_agent, status, resolution,
		          resolved_by::text, resolved_at, created_at`,
		conflictID, call.UserID, status, optionalString(call.Args, "resolution"))
}

func (s *Store) createTimelineEvent(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	order, err := requiredInt(call.Args, "event_order")
	if err != nil {
		return nil, err
	}
	description, err := requiredString(call.Args, "description")
	if err != nil {
		return nil, err
	}
	episodeID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "episode_id", s.requireEpisode)
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO timeline_events (series_id, episode_id, event_order, in_world_time, description)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, series_id::text, episode_id::text, event_order,
		          in_world_time, description, created_at`,
		seriesID, episodeID, order, optionalString(call.Args, "in_world_time"), description)
}

func (s *Store) listTimelineEvents(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT e.id::text, e.series_id::text, e.episode_id::text, e.event_order,
		       e.in_world_time, e.description, e.created_at
		FROM timeline_events e JOIN series s ON s.id = e.series_id
		WHERE e.series_id = $1 AND s.user_id = $2
		ORDER BY e.event_order ASC LIMIT $3 OFFSET $4`, limit, offset, seriesID, call.UserID)
}

func (s *Store) createContinuityNote(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	note, err := requiredString(call.Args, "note")
	if err != nil {
		return nil, err
	}
	episodeID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "episode_id", s.requireEpisode)
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO continuity_notes (series_id, episode_id, note)
		VALUES ($1, $2, $3)
		RETURNING id::text, series_id::text, episode_id::text, note, created_at`,
		seriesID, episodeID, note)
}

func (s *Store) listContinuityNotes(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	seriesID := argString(call.Args, "series_id")
	if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT n.id::text, n.series_id::text, n.episode_id::text, n.note, n.created_at
		FROM continuity_notes n JOIN series s ON s.id = n.series_id
		WHERE n.series_id = $1 AND s.user_id = $2
		ORDER BY n.created_at DESC LIMIT $3 OFFSET $4`, limit, offset, seriesID, call.UserID)
}
