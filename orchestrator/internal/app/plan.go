package app

import (
	"context"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
)

func (c *Coordinator) plan(ctx context.Context, userID string, run entity.Run, payload map[string]any, series *entity.Series) error {
	var previousID string
	if series != nil && series.ID != "" {
		task := entity.Task{
			RunID:     run.ID,
			Agent:     entity.AgentContinuity,
			Name:      entity.TaskGetContext,
			Status:    entity.TaskPending,
			DependsOn: previousID,
			Payload: map[string]any{
				"user_id":      userID,
				"series_id":    series.ID,
				"task":         entity.TaskGetContext,
				"purpose":      series.Purpose,
				"tone":         series.Tone,
				"audience":     series.Audience,
				"language":     series.Language,
				"art_style":    series.ArtStyle,
				"episode_idea": stringField(payload, "episode_idea", "idea", "message"),
			},
		}
		created, err := c.runs.CreateTask(ctx, userID, task)
		if err != nil {
			return err
		}
		previousID = created.ID
	}

	characterBrief := stringField(payload, "character_brief", "brief")
	if characterBrief != "" {
		if _, err := c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     entity.AgentCharacter,
			Name:      entity.TaskDefineCharacter,
			Status:    entity.TaskPending,
			DependsOn: previousID,
			Payload: map[string]any{
				"user_id":          userID,
				"series_id":        stringField(payload, "series_id"),
				"task":             entity.TaskDefineCharacter,
				"character_brief":  characterBrief,
				"tone":             stringField(payload, "tone"),
				"target_audience":  stringField(payload, "target_audience"),
				"language":         stringField(payload, "language"),
				"art_style":        stringField(payload, "art_style"),
				"constraints":      stringField(payload, "constraints"),
				"reference_images": payload["reference_images"],
			},
		}); err != nil {
			return err
		}
		previousTask, err := c.lastTask(ctx, userID, run.ID)
		if err != nil {
			return err
		}
		previousID = previousTask.ID
		// Validate the new character definition against canon before confirmation.
		if _, err := c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     entity.AgentContinuity,
			Name:      entity.TaskValidateCharacter,
			Status:    entity.TaskPending,
			DependsOn: previousID,
			Payload: map[string]any{
				"user_id":                  userID,
				"series_id":                stringField(payload, "series_id"),
				"task":                     entity.TaskValidateCharacter,
				"target_type":              entity.TargetCharacterVersion,
				"target_id":                "", // resolved by validation tool from results
				"character_brief":          characterBrief,
				"previous_episode_summary": "",
			},
		}); err != nil {
			return err
		}
	}

	// Only create story tasks up front when no character gate precedes them.
	if series != nil && characterBrief == "" {
		previousTask, err := c.lastTask(ctx, userID, run.ID)
		if err != nil {
			return err
		}
		previousID = previousTask.ID
		if _, err := c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     entity.AgentStory,
			Name:      entity.TaskGenerateStory,
			Status:    entity.TaskPending,
			DependsOn: previousID,
			Payload:   storyPayload(userID, payload, series, ""),
		}); err != nil {
			return err
		}
		previousTask, err = c.lastTask(ctx, userID, run.ID)
		if err != nil {
			return err
		}
		if _, err := c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     entity.AgentContinuity,
			Name:      entity.TaskValidateStory,
			Status:    entity.TaskPending,
			DependsOn: previousTask.ID,
			Payload: map[string]any{
				"user_id":        userID,
				"series_id":      series.ID,
				"task":           entity.TaskValidateStory,
				"target_type":    entity.TargetStory,
				"episode_number": payload["episode_number"],
				"episode_idea":   stringField(payload, "episode_idea"),
				"series_purpose": series.Purpose,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Coordinator) createStoryTasks(ctx context.Context, userID string, run entity.Run, dependsOn string) error {
	contextFields := decodeContext(run.Context)
	seriesID := run.SeriesID
	series, err := c.content.GetSeries(ctx, userID, seriesID)
	if err != nil {
		return err
	}
	payload := storyPayload(userID, contextFields, &series, stringField(contextFields, "story_id"))
	characters, err := approvedCharacters(ctx, c.runs, userID, run.ID)
	if err != nil {
		return err
	}
	if len(characters) > 0 {
		payload["characters"] = characters
	}
	task := entity.Task{
		RunID:     run.ID,
		Agent:     entity.AgentStory,
		Name:      entity.TaskGenerateStory,
		Status:    entity.TaskPending,
		DependsOn: dependsOn,
		Payload:   payload,
	}
	created, err := c.runs.CreateTask(ctx, userID, task)
	if err != nil {
		return err
	}
	if _, err := c.runs.CreateTask(ctx, userID, entity.Task{
		RunID:     run.ID,
		Agent:     entity.AgentContinuity,
		Name:      entity.TaskValidateStory,
		Status:    entity.TaskPending,
		DependsOn: created.ID,
		Payload: map[string]any{
			"user_id":        userID,
			"series_id":      series.ID,
			"task":           entity.TaskValidateStory,
			"target_type":    entity.TargetStory,
			"target_id":      stringField(contextFields, "story_id"),
			"episode_number": intField(contextFields, "episode_number"),
			"episode_idea":   stringField(contextFields, "episode_idea"),
			"series_purpose": series.Purpose,
		},
	}); err != nil {
		return err
	}
	return nil
}

func (c *Coordinator) lastTask(ctx context.Context, userID string, runID string) (entity.Task, error) {
	tasks, err := c.runs.ListTasks(ctx, userID, runID)
	if err != nil {
		return entity.Task{}, err
	}
	if len(tasks) == 0 {
		return entity.Task{}, nil
	}
	last := tasks[0]
	for _, task := range tasks[1:] {
		if task.CreatedAt.After(last.CreatedAt) {
			last = task
		}
	}
	return last, nil
}

func storyPayload(userID string, fields map[string]any, series *entity.Series, storyID string) map[string]any {
	payload := map[string]any{
		"user_id":         userID,
		"series_id":       series.ID,
		"task":            entity.TaskGenerateStory,
		"story_id":        storyID,
		"episode_number":  stringField(fields, "episode_number"),
		"episode_idea":    stringField(fields, "episode_idea"),
		"series_purpose":  series.Purpose,
		"tone":            series.Tone,
		"target_audience": series.Audience,
		"language":        series.Language,
		"art_style":       series.ArtStyle,
		"duration_target": stringField(fields, "duration_target"),
		"constraints":     stringField(fields, "constraints"),
	}
	if fields["previous_episode_summary"] != nil {
		payload["previous_episode_summary"] = fields["previous_episode_summary"]
	}
	return payload
}

func hasCharacterBrief(payload map[string]any) bool {
	return stringField(payload, "character_brief", "brief") != ""
}

func hasSeriesCreation(payload map[string]any) bool {
	return stringField(payload, "name", "series_name") != "" && stringField(payload, "purpose", "series_purpose") != ""
}
