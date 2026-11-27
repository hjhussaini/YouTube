package mcpdb

import (
	"context"
	"fmt"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
)

func (c *Client) GetSeries(ctx context.Context, userID, seriesID string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "series.get", map[string]any{"series_id": seriesID})
	if err != nil {
		return nil, fmt.Errorf("get series: %w", err)
	}
	return row, nil
}

func (c *Client) GetEpisode(ctx context.Context, userID, episodeID string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "episodes.get", map[string]any{"episode_id": episodeID})
	if err != nil {
		return nil, fmt.Errorf("get episode: %w", err)
	}
	return row, nil
}

func (c *Client) ListEpisodes(ctx context.Context, userID, seriesID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "episodes.list", map[string]any{"series_id": seriesID})
}

func (c *Client) GetApprovedStory(ctx context.Context, userID, storyID string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "stories.get_approved", map[string]any{"story_id": storyID})
	if err != nil {
		return nil, fmt.Errorf("get approved story: %w", err)
	}
	return row, nil
}

func (c *Client) GetApprovedCharacterVersion(ctx context.Context, userID, versionID string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "character_versions.get_approved", map[string]any{"character_version_id": versionID})
	if err != nil {
		return nil, fmt.Errorf("get approved character version: %w", err)
	}
	return row, nil
}

func (c *Client) ListCharacterAttributes(ctx context.Context, userID, versionID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "character_attributes.list", map[string]any{"character_version_id": versionID})
}

func (c *Client) ListCharacterAccessories(ctx context.Context, userID, versionID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "character_accessories.list", map[string]any{"character_version_id": versionID})
}

func (c *Client) ListSeriesCharacters(ctx context.Context, userID, seriesID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "series_characters.list", map[string]any{"series_id": seriesID})
}

func (c *Client) ListActiveCanonFacts(ctx context.Context, userID, seriesID string, episodeNumber int) ([]map[string]any, error) {
	args := map[string]any{"series_id": seriesID}
	if episodeNumber > 0 {
		args["valid_from_episode"] = episodeNumber
		args["valid_to_episode"] = episodeNumber
	}
	return c.list(ctx, userID, "canon_facts.list_active", args)
}

func (c *Client) CreateCanonFact(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["series_id"] = seriesID
	row, err := c.call(ctx, userID, "canon_facts.create", args)
	if err != nil {
		return nil, fmt.Errorf("create canon fact: %w", err)
	}
	return row, nil
}

func (c *Client) SetCanonFactStatus(ctx context.Context, userID, factID, status string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "canon_facts.set_status", map[string]any{"canon_fact_id": factID, "status": status})
	if err != nil {
		return nil, fmt.Errorf("set canon fact status: %w", err)
	}
	return row, nil
}

func (c *Client) SupersedeCanonFact(ctx context.Context, userID, factID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["canon_fact_id"] = factID
	row, err := c.call(ctx, userID, "canon_facts.supersede", args)
	if err != nil {
		return nil, fmt.Errorf("supersede canon fact: %w", err)
	}
	return row, nil
}

func (c *Client) CreateContinuityCheck(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["series_id"] = seriesID
	row, err := c.call(ctx, userID, "continuity_checks.create", args)
	if err != nil {
		return nil, fmt.Errorf("create continuity check: %w", err)
	}
	return row, nil
}

func (c *Client) GetContinuityCheck(ctx context.Context, userID, checkID string) (map[string]any, error) {
	row, err := c.call(ctx, userID, "continuity_checks.get", map[string]any{"check_id": checkID})
	if err != nil {
		return nil, fmt.Errorf("get continuity check: %w", err)
	}
	return row, nil
}

func (c *Client) CreateContinuityConflict(ctx context.Context, userID, checkID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["check_id"] = checkID
	row, err := c.call(ctx, userID, "continuity_conflicts.create", args)
	if err != nil {
		return nil, fmt.Errorf("create continuity conflict: %w", err)
	}
	return row, nil
}

func (c *Client) ListContinuityConflicts(ctx context.Context, userID, seriesID, status string) ([]map[string]any, error) {
	args := map[string]any{"series_id": seriesID}
	if status != "" {
		args["status"] = status
	}
	return c.list(ctx, userID, "continuity_conflicts.list", args)
}

func (c *Client) ResolveContinuityConflict(ctx context.Context, userID, conflictID, status, resolution string) (map[string]any, error) {
	args := map[string]any{"conflict_id": conflictID, "status": status}
	if resolution != "" {
		args["resolution"] = resolution
	}
	row, err := c.call(ctx, userID, "continuity_conflicts.resolve", args)
	if err != nil {
		return nil, fmt.Errorf("resolve continuity conflict: %w", err)
	}
	return row, nil
}

func (c *Client) CreateTimelineEvent(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["series_id"] = seriesID
	row, err := c.call(ctx, userID, "timeline_events.create", args)
	if err != nil {
		return nil, fmt.Errorf("create timeline event: %w", err)
	}
	return row, nil
}

func (c *Client) ListTimelineEvents(ctx context.Context, userID, seriesID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "timeline_events.list", map[string]any{"series_id": seriesID})
}

func (c *Client) CreateContinuityNote(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error) {
	args := clone(fields)
	args["series_id"] = seriesID
	row, err := c.call(ctx, userID, "continuity_notes.create", args)
	if err != nil {
		return nil, fmt.Errorf("create continuity note: %w", err)
	}
	return row, nil
}

func (c *Client) ListContinuityNotes(ctx context.Context, userID, seriesID string) ([]map[string]any, error) {
	return c.list(ctx, userID, "continuity_notes.list", map[string]any{"series_id": seriesID})
}

func (c *Client) list(ctx context.Context, userID, tool string, args map[string]any) ([]map[string]any, error) {
	row, err := c.call(ctx, userID, tool, args)
	if err != nil {
		return nil, err
	}
	items, ok := row["items"].([]any)
	if !ok {
		return nil, nil
	}
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if fields, ok := item.(map[string]any); ok {
			result = append(result, fields)
		}
	}
	return result, nil
}

func clone(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		out[k] = v
	}
	return out
}

var _ = entity.ErrNotFound
