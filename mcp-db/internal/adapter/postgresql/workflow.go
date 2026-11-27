package postgresql

import (
	"context"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

func (s *Store) createRun(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	goal, err := requiredString(call.Args, "goal")
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "pending", "pending", "in_progress",
		"awaiting_confirmation", "blocked", "completed", "failed", "cancelled")
	if err != nil {
		return nil, err
	}
	seriesID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "series_id", s.requireSeries)
	if err != nil {
		return nil, err
	}
	episodeID, err := s.optionalScopeValue(ctx, call.UserID, call.Args, "episode_id", s.requireEpisode)
	if err != nil {
		return nil, err
	}
	contextValue, err := payloadString(call.Args, "context", false)
	if err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		INSERT INTO workflow_runs (user_id, series_id, episode_id, goal, status, context)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, user_id::text, series_id::text, episode_id::text, goal,
		          status, context, created_at, updated_at`,
		call.UserID, seriesID, episodeID, goal, status, contextValue)
}

func (s *Store) getRun(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT id::text, user_id::text, series_id::text, episode_id::text, goal,
		       status, context, created_at, updated_at
		FROM workflow_runs WHERE id = $1 AND user_id = $2`, runID, call.UserID)
}

func (s *Store) listRuns(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	seriesID := argString(call.Args, "series_id")
	if seriesID != "" {
		if err := s.requireSeries(ctx, call.UserID, seriesID); err != nil {
			return nil, err
		}
	}
	return s.queryList(ctx, `
		SELECT id::text, user_id::text, series_id::text, episode_id::text, goal,
		       status, context, created_at, updated_at
		FROM workflow_runs
		WHERE user_id = $1
		  AND ($2::text IS NULL OR series_id = $2::uuid)
		  AND ($3::text IS NULL OR goal = $3)
		ORDER BY created_at DESC, id DESC LIMIT $4 OFFSET $5`,
		limit, offset, call.UserID, optionalString(call.Args, "series_id"), optionalString(call.Args, "goal"))
}

func (s *Store) updateRunStatus(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "pending", "in_progress",
		"awaiting_confirmation", "blocked", "completed", "failed", "cancelled")
	if err != nil {
		return nil, err
	}
	if status == "" {
		return nil, entity.Error("invalid_input", "The status argument is required.")
	}
	return s.queryOne(ctx, `
		UPDATE workflow_runs SET status = $3, updated_at = now()
		WHERE id = $1 AND user_id = $2
		RETURNING id::text, user_id::text, series_id::text, episode_id::text, goal,
		          status, context, created_at, updated_at`, runID, call.UserID, status)
}

func (s *Store) createTask(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	agent, err := enum(call.Args, "agent", "", "character-agent", "story-agent", "continuity-agent")
	if err != nil {
		return nil, err
	}
	if agent == "" {
		return nil, entity.Error("invalid_input", "The agent argument is required.")
	}
	task, err := requiredString(call.Args, "task")
	if err != nil {
		return nil, err
	}
	payload, err := payloadString(call.Args, "payload", true)
	if err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "pending", "pending", "dispatched", "in_progress",
		"awaiting_confirmation", "completed", "blocked", "failed", "cancelled")
	if err != nil {
		return nil, err
	}
	var dependsOn any
	if dependency := argString(call.Args, "depends_on"); dependency != "" {
		var inRun bool
		if err := s.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM workflow_tasks WHERE id = $1 AND run_id = $2)`,
			dependency, runID).Scan(&inRun); err != nil {
			return nil, entity.ErrUnavailable
		}
		if !inRun {
			return nil, entity.ErrInvalidInput
		}
		dependsOn = dependency
	}
	return s.queryOne(ctx, `
		INSERT INTO workflow_tasks (run_id, agent, task, payload, status, attempts, depends_on)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text, run_id::text, agent, task, payload, result, status,
		          attempts, depends_on::text, created_at, updated_at`,
		runID, agent, task, payload, status, argInt(call.Args, "attempts", 0), dependsOn)
}

func (s *Store) getTask(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	taskID := argString(call.Args, "task_id")
	if err := s.requireTask(ctx, call.UserID, taskID); err != nil {
		return nil, err
	}
	return s.queryOne(ctx, `
		SELECT t.id::text, t.run_id::text, t.agent, t.task, t.payload, t.result,
		       t.status, t.attempts, t.depends_on::text, t.created_at, t.updated_at
		FROM workflow_tasks t JOIN workflow_runs r ON r.id = t.run_id
		WHERE t.id = $1 AND r.user_id = $2`, taskID, call.UserID)
}

func (s *Store) listTasks(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT t.id::text, t.run_id::text, t.agent, t.task, t.payload, t.result,
		       t.status, t.attempts, t.depends_on::text, t.created_at, t.updated_at
		FROM workflow_tasks t JOIN workflow_runs r ON r.id = t.run_id
		WHERE t.run_id = $1 AND r.user_id = $2
		ORDER BY t.created_at ASC, t.id ASC LIMIT $3 OFFSET $4`, limit, offset, runID, call.UserID)
}

func (s *Store) updateTask(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	taskID := argString(call.Args, "task_id")
	if err := s.requireTask(ctx, call.UserID, taskID); err != nil {
		return nil, err
	}
	status, err := enum(call.Args, "status", "", "pending", "dispatched", "in_progress",
		"awaiting_confirmation", "completed", "blocked", "failed", "cancelled")
	if err != nil {
		return nil, err
	}
	var statusArg any
	if status != "" {
		statusArg = status
	}
	result, err := payloadString(call.Args, "result", false)
	if err != nil {
		return nil, err
	}
	var attempts any
	if _, ok := call.Args["attempts"]; ok {
		attempts = argInt(call.Args, "attempts", 0)
	}
	return s.queryOne(ctx, `
		UPDATE workflow_tasks SET
			status = COALESCE($3, status),
			result = COALESCE($4, result),
			attempts = COALESCE($5, attempts),
			updated_at = now()
		WHERE id = $1 AND run_id IN (SELECT id FROM workflow_runs WHERE user_id = $2)
		RETURNING id::text, run_id::text, agent, task, payload, result, status,
		          attempts, depends_on::text, created_at, updated_at`,
		taskID, call.UserID, statusArg, result, attempts)
}

func (s *Store) createApproval(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	targetType, err := enum(call.Args, "target_type", "", "character_version", "story",
		"canon_fact", "conflict_waiver")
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
	decision, err := enum(call.Args, "decision", "", "approve", "edit", "reject")
	if err != nil {
		return nil, err
	}
	if decision == "" {
		return nil, entity.Error("invalid_input", "The decision argument is required.")
	}
	return s.queryOne(ctx, `
		INSERT INTO approvals (run_id, target_type, target_id, decision, instruction, decided_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, run_id::text, target_type, target_id::text, decision,
		          instruction, decided_by::text, created_at`,
		runID, targetType, targetID, decision, optionalString(call.Args, "instruction"), call.UserID)
}

func (s *Store) listApprovals(ctx context.Context, call entity.ToolCall) (map[string]any, error) {
	runID := argString(call.Args, "run_id")
	if err := s.requireRun(ctx, call.UserID, runID); err != nil {
		return nil, err
	}
	limit, offset, err := page(call.Args)
	if err != nil {
		return nil, err
	}
	return s.queryList(ctx, `
		SELECT a.id::text, a.run_id::text, a.target_type, a.target_id::text, a.decision,
		       a.instruction, a.decided_by::text, a.created_at
		FROM approvals a JOIN workflow_runs r ON r.id = a.run_id
		WHERE a.run_id = $1 AND r.user_id = $2
		ORDER BY a.created_at DESC, a.id DESC LIMIT $3 OFFSET $4`, limit, offset, runID, call.UserID)
}

type scopeValidator func(context.Context, string, string) error

func (s *Store) optionalScopeValue(ctx context.Context, userID string, args map[string]any, key string, validate scopeValidator) (any, error) {
	value := argString(args, key)
	if value == "" {
		return nil, nil
	}
	if err := validate(ctx, userID, value); err != nil {
		return nil, err
	}
	return value, nil
}
