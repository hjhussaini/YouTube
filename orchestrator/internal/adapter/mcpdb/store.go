package mcpdb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
)

var (
	_ usecase.RunStore     = (*Client)(nil)
	_ usecase.ContentStore = (*Client)(nil)
)

// CreateRun stores one workflow run.
func (c *Client) CreateRun(ctx context.Context, userID string, run entity.Run) (entity.Run, error) {
	args := map[string]any{
		"goal":   run.Goal,
		"status": run.Status,
	}
	setIfNotEmpty(args, "series_id", run.SeriesID)
	setIfNotEmpty(args, "episode_id", run.EpisodeID)
	setIfNotEmpty(args, "context", withContextEpisode(run.Context, run.EpisodeNumber))
	if run.EpisodeNumber > 0 {
		args["episode_number"] = run.EpisodeNumber
	}
	fields, err := c.call(ctx, userID, "workflow_runs.create", args)
	if err != nil {
		return entity.Run{}, err
	}
	created := decodeRun(fields)
	if created.ID == "" {
		return entity.Run{}, fmt.Errorf("%w: workflow_runs.create returned no id", entity.ErrUnavailable)
	}
	return created, nil
}

// GetRun reads one run within the verified user scope.
func (c *Client) GetRun(ctx context.Context, userID string, runID string) (entity.Run, error) {
	fields, err := c.call(ctx, userID, "workflow_runs.get", map[string]any{"run_id": runID})
	if err != nil {
		return entity.Run{}, err
	}
	run := decodeRun(fields)
	if run.ID == "" {
		return entity.Run{}, fmt.Errorf("%w: workflow run", entity.ErrNotFound)
	}
	return run, nil
}

// ListRuns reads runs for one series in the verified user scope.
func (c *Client) ListRuns(ctx context.Context, userID string, seriesID string) ([]entity.Run, error) {
	args := map[string]any{}
	setIfNotEmpty(args, "series_id", seriesID)
	fields, err := c.call(ctx, userID, "workflow_runs.list", args)
	if err != nil {
		return nil, err
	}
	objects := objectList(fields, "runs", "items", "workflow_runs")
	runs := make([]entity.Run, 0, len(objects))
	for _, object := range objects {
		runs = append(runs, decodeRun(object))
	}
	return runs, nil
}

// PauseRuns blocks every active run for a user after a session revocation.
func (c *Client) PauseRuns(ctx context.Context, userID string) error {
	runs, err := c.ListRuns(ctx, userID, "")
	if err != nil {
		return err
	}
	for _, run := range runs {
		switch run.Status {
		case "pending", entity.RunInProgress, entity.RunAwaitingConfirmation:
			if err := c.UpdateRunStatus(ctx, userID, run.ID, entity.RunBlocked); err != nil {
				return err
			}
		}
	}
	return nil
}

// UpdateRunStatus changes the status of one run.
func (c *Client) UpdateRunStatus(ctx context.Context, userID string, runID string, status string) error {
	_, err := c.call(ctx, userID, "workflow_runs.update_status", map[string]any{
		"run_id": runID,
		"status": status,
	})
	return err
}

// CreateTask stores one agent task and its contract.
func (c *Client) CreateTask(ctx context.Context, userID string, task entity.Task) (entity.Task, error) {
	payload, err := json.Marshal(task.Payload)
	if err != nil {
		return entity.Task{}, fmt.Errorf("%w: encode task payload", entity.ErrInvalidRequest)
	}
	args := map[string]any{
		"run_id":   task.RunID,
		"agent":    task.Agent,
		"task":     task.Name,
		"payload":  string(payload),
		"status":   task.Status,
		"attempts": task.Attempts,
	}
	setIfNotEmpty(args, "depends_on", task.DependsOn)
	fields, err := c.call(ctx, userID, "workflow_tasks.create", args)
	if err != nil {
		return entity.Task{}, err
	}
	created := decodeTask(fields)
	if created.ID == "" {
		return entity.Task{}, fmt.Errorf("%w: workflow_tasks.create returned no id", entity.ErrUnavailable)
	}
	return created, nil
}

// UpdateTask persists task status, attempts, and structured result.
func (c *Client) UpdateTask(ctx context.Context, userID string, task entity.Task) error {
	args := map[string]any{
		"task_id":  task.ID,
		"status":   task.Status,
		"attempts": task.Attempts,
	}
	setIfNotEmpty(args, "run_id", task.RunID)
	if len(task.Result) > 0 {
		result, err := json.Marshal(task.Result)
		if err != nil {
			return fmt.Errorf("%w: encode task result", entity.ErrInvalidRequest)
		}
		args["result"] = string(result)
	}
	_, err := c.call(ctx, userID, "workflow_tasks.update", args)
	return err
}

// ListTasks reads all tasks of one run.
func (c *Client) ListTasks(ctx context.Context, userID string, runID string) ([]entity.Task, error) {
	fields, err := c.call(ctx, userID, "workflow_tasks.list", map[string]any{"run_id": runID})
	if err != nil {
		return nil, err
	}
	objects := objectList(fields, "tasks", "items", "workflow_tasks")
	tasks := make([]entity.Task, 0, len(objects))
	for _, object := range objects {
		tasks = append(tasks, decodeTask(object))
	}
	return tasks, nil
}

// CreateApproval records a human decision for one artifact or waiver.
func (c *Client) CreateApproval(ctx context.Context, userID string, runID string, approval entity.Approval) error {
	args := map[string]any{
		"run_id":      runID,
		"target_type": approval.TargetType,
		"target_id":   approval.TargetID,
		"decision":    approval.Decision,
		"decided_by":  userID,
	}
	setIfNotEmpty(args, "instruction", approval.Instruction)
	_, err := c.call(ctx, userID, "approvals.create", args)
	return err
}

// ListApprovals reads all human decisions recorded for one run.
func (c *Client) ListApprovals(ctx context.Context, userID string, runID string) ([]entity.Approval, error) {
	fields, err := c.call(ctx, userID, "approvals.list", map[string]any{"run_id": runID})
	if err != nil {
		return nil, err
	}
	objects := objectList(fields, "approvals", "items")
	approvals := make([]entity.Approval, 0, len(objects))
	for _, object := range objects {
		approvals = append(approvals, entity.Approval{
			TargetType:  textField(object, "target_type"),
			TargetID:    textField(object, "target_id"),
			Decision:    textField(object, "decision"),
			Instruction: textField(object, "instruction"),
			DecidedBy:   textField(object, "decided_by"),
			CreatedAt:   timeField(object, "created_at"),
		})
	}
	return approvals, nil
}

// GetSeries reads one series owned by the verified user.
func (c *Client) GetSeries(ctx context.Context, userID string, seriesID string) (entity.Series, error) {
	fields, err := c.call(ctx, userID, "series.get", map[string]any{"series_id": seriesID})
	if err != nil {
		return entity.Series{}, err
	}
	series := decodeSeries(fields)
	if series.ID == "" {
		return entity.Series{}, fmt.Errorf("%w: series", entity.ErrNotFound)
	}
	return series, nil
}

// CreateSeries stores a new series for the verified user.
func (c *Client) CreateSeries(ctx context.Context, userID string, input entity.SeriesInput) (entity.Series, error) {
	args := map[string]any{
		"name":     input.Name,
		"purpose":  input.Purpose,
		"language": input.Language,
	}
	setIfNotEmpty(args, "tone", input.Tone)
	setIfNotEmpty(args, "target_audience", input.Audience)
	setIfNotEmpty(args, "art_style", input.ArtStyle)
	fields, err := c.call(ctx, userID, "series.create", args)
	if err != nil {
		return entity.Series{}, err
	}
	series := decodeSeries(fields)
	if series.ID == "" {
		return entity.Series{}, fmt.Errorf("%w: series.create returned no id", entity.ErrUnavailable)
	}
	return series, nil
}

// CreateEpisode stores one episode of a series.
func (c *Client) CreateEpisode(ctx context.Context, userID string, seriesID string, number int, idea string) (entity.Episode, error) {
	fields, err := c.call(ctx, userID, "episodes.create", map[string]any{
		"series_id":      seriesID,
		"episode_number": number,
		"idea":           idea,
		"status":         "pending",
	})
	if err != nil {
		return entity.Episode{}, err
	}
	episode := entity.Episode{
		ID:            textField(fields, "id"),
		SeriesID:      textField(fields, "series_id", "seriesId"),
		EpisodeNumber: intField(fields, "episode_number", "episodeNumber"),
		Status:        textField(fields, "status"),
	}
	if episode.ID == "" {
		return entity.Episode{}, fmt.Errorf("%w: episodes.create returned no id", entity.ErrUnavailable)
	}
	if episode.EpisodeNumber == 0 {
		episode.EpisodeNumber = number
	}
	return episode, nil
}

// UpdateEpisodeStatus changes the lifecycle status of one episode.
func (c *Client) UpdateEpisodeStatus(ctx context.Context, userID string, episodeID string, status string) error {
	_, err := c.call(ctx, userID, "episodes.update_status", map[string]any{
		"episode_id": episodeID,
		"status":     status,
	})
	return err
}

func decodeRun(fields map[string]any) entity.Run {
	run := entity.Run{
		ID:        textField(fields, "id"),
		UserID:    textField(fields, "user_id", "userId"),
		SeriesID:  textField(fields, "series_id", "seriesId"),
		EpisodeID: textField(fields, "episode_id", "episodeId"),
		Goal:      textField(fields, "goal"),
		Status:    textField(fields, "status"),
		Context:   textField(fields, "context"),
	}
	contextFields := map[string]any{}
	if err := json.Unmarshal([]byte(run.Context), &contextFields); err == nil {
		run.EpisodeNumber = intField(contextFields, "episode_number")
	}
	return run
}

func decodeTask(fields map[string]any) entity.Task {
	task := entity.Task{
		ID:        textField(fields, "id"),
		RunID:     textField(fields, "run_id", "runId"),
		Agent:     textField(fields, "agent"),
		Name:      textField(fields, "task"),
		Status:    textField(fields, "status"),
		Attempts:  intField(fields, "attempts"),
		DependsOn: textField(fields, "depends_on", "dependsOn"),
		CreatedAt: timeField(fields, "created_at", "createdAt"),
	}
	if payload, ok := fields["payload"].(map[string]any); ok {
		task.Payload = payload
	} else if raw := textField(fields, "payload"); raw != "" {
		task.Payload = map[string]any{}
		_ = json.Unmarshal([]byte(raw), &task.Payload)
	}
	if task.Payload == nil {
		task.Payload = map[string]any{}
	}
	if result, ok := fields["result"].(map[string]any); ok {
		task.Result = result
	} else if raw := textField(fields, "result"); raw != "" {
		task.Result = map[string]any{}
		_ = json.Unmarshal([]byte(raw), &task.Result)
	}
	return task
}

func decodeSeries(fields map[string]any) entity.Series {
	return entity.Series{
		ID:       textField(fields, "id"),
		UserID:   textField(fields, "user_id", "userId"),
		Purpose:  textField(fields, "purpose"),
		Tone:     textField(fields, "tone"),
		Audience: textField(fields, "target_audience", "targetAudience"),
		Language: textField(fields, "language"),
		ArtStyle: textField(fields, "art_style", "artStyle"),
	}
}

func withContextEpisode(contextText string, episodeNumber int) string {
	if episodeNumber <= 0 {
		return contextText
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(contextText), &fields); err != nil || len(fields) == 0 {
		fields = map[string]any{}
	}
	fields["episode_number"] = episodeNumber
	data, err := json.Marshal(fields)
	if err != nil {
		return contextText
	}
	return string(data)
}

func setIfNotEmpty(args map[string]any, key string, value string) {
	if value != "" {
		args[key] = value
	}
}

func textField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || value == nil {
			continue
		}
		switch typed := value.(type) {
		case string:
			if text := strings.TrimSpace(typed); text != "" {
				return text
			}
		case float64:
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", typed), "0"), ".")
		case json.Number:
			return typed.String()
		}
	}
	return ""
}

func intField(fields map[string]any, keys ...string) int {
	for _, key := range keys {
		switch typed := fields[key].(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case int64:
			return int(typed)
		case json.Number:
			var value int
			if _, err := fmt.Sscan(typed.String(), &value); err == nil {
				return value
			}
		case string:
			var value int
			if _, err := fmt.Sscan(typed, &value); err == nil {
				return value
			}
		}
	}
	return 0
}

func timeField(fields map[string]any, keys ...string) time.Time {
	value := textField(fields, keys...)
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func objectList(fields map[string]any, keys ...string) []map[string]any {
	for _, key := range keys {
		switch typed := fields[key].(type) {
		case []any:
			objects := make([]map[string]any, 0, len(typed))
			for _, value := range typed {
				if object, ok := value.(map[string]any); ok {
					objects = append(objects, object)
				}
			}
			return objects
		case []map[string]any:
			return typed
		}
	}
	return nil
}
