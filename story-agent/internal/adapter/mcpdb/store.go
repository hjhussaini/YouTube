package mcpdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
)

// GetSeries reads a series owned by the user.
func (c *Client) GetSeries(ctx context.Context, userID, seriesID string) (entity.Series, error) {
	row, err := c.call(ctx, userID, "series.get", map[string]any{"series_id": seriesID})
	if err != nil {
		return entity.Series{}, fmt.Errorf("get series: %w", err)
	}
	return entity.Series{
		ID:             textField(row, "id"),
		UserID:         textField(row, "user_id"),
		Name:           textField(row, "name"),
		Purpose:        textField(row, "purpose"),
		Tone:           textField(row, "tone"),
		TargetAudience: textField(row, "target_audience"),
		Language:       textField(row, "language"),
		NamingStyle:    textField(row, "naming_style"),
		ArtStyle:       textField(row, "art_style"),
		Status:         textField(row, "status"),
	}, nil
}

// GetEpisode reads an owned episode.
func (c *Client) GetEpisode(ctx context.Context, userID, episodeID string) (entity.Episode, error) {
	row, err := c.call(ctx, userID, "episodes.get", map[string]any{"episode_id": episodeID})
	if err != nil {
		return entity.Episode{}, fmt.Errorf("get episode: %w", err)
	}
	return decodeEpisode(row), nil
}

// ListEpisodes lists episodes for an owned series.
func (c *Client) ListEpisodes(ctx context.Context, userID, seriesID string) ([]entity.Episode, error) {
	rows, err := c.list(ctx, userID, "episodes.list", map[string]any{"series_id": seriesID})
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}
	episodes := make([]entity.Episode, 0, len(rows))
	for _, row := range rows {
		episodes = append(episodes, decodeEpisode(row))
	}
	return episodes, nil
}

// GetCharacter reads an owned character.
func (c *Client) GetCharacter(ctx context.Context, userID, characterID string) (entity.Character, error) {
	row, err := c.call(ctx, userID, "characters.get", map[string]any{"character_id": characterID})
	if err != nil {
		return entity.Character{}, fmt.Errorf("get character: %w", err)
	}
	return decodeCharacter(row), nil
}

// ListContinuityNotes reads continuity notes for a series.
func (c *Client) ListContinuityNotes(ctx context.Context, userID, seriesID string) ([]string, error) {
	rows, err := c.list(ctx, userID, "continuity_notes.list", map[string]any{"series_id": seriesID})
	if err != nil {
		return nil, fmt.Errorf("list continuity notes: %w", err)
	}
	notes := make([]string, 0, len(rows))
	for _, row := range rows {
		if note := textField(row, "note"); note != "" {
			notes = append(notes, note)
		}
	}
	return notes, nil
}

// CreateStoryDraft creates a story draft for an owned episode.
func (c *Client) CreateStoryDraft(ctx context.Context, userID, episodeID, content, summary, status string) (entity.Story, error) {
	row, err := c.call(ctx, userID, "stories.create_draft", map[string]any{
		"episode_id": episodeID,
		"content":    content,
		"summary":    summary,
		"status":     status,
	})
	if err != nil {
		return entity.Story{}, fmt.Errorf("create story draft: %w", err)
	}
	return decodeStory(row), nil
}

// GetStory reads an owned story.
func (c *Client) GetStory(ctx context.Context, userID, storyID string) (entity.Story, error) {
	row, err := c.call(ctx, userID, "stories.get", map[string]any{"story_id": storyID})
	if err != nil {
		return entity.Story{}, fmt.Errorf("get story: %w", err)
	}
	return decodeStory(row), nil
}

// ListStoryVersions lists story versions for an owned episode.
func (c *Client) ListStoryVersions(ctx context.Context, userID, episodeID string) ([]entity.Story, error) {
	rows, err := c.list(ctx, userID, "stories.list_versions", map[string]any{"episode_id": episodeID})
	if err != nil {
		return nil, fmt.Errorf("list story versions: %w", err)
	}
	stories := make([]entity.Story, 0, len(rows))
	for _, row := range rows {
		stories = append(stories, decodeStory(row))
	}
	return stories, nil
}

// SetStoryStatus updates a story status.
func (c *Client) SetStoryStatus(ctx context.Context, userID, storyID, status string) (entity.Story, error) {
	row, err := c.call(ctx, userID, "stories.set_status", map[string]any{
		"story_id": storyID,
		"status":   status,
	})
	if err != nil {
		return entity.Story{}, fmt.Errorf("set story status: %w", err)
	}
	return decodeStory(row), nil
}

// LinkStoryCharacter links a character to a story.
func (c *Client) LinkStoryCharacter(ctx context.Context, userID, storyID, characterID string) error {
	_, err := c.call(ctx, userID, "story_characters.link", map[string]any{
		"story_id":     storyID,
		"character_id": characterID,
	})
	if err != nil {
		return fmt.Errorf("link story character: %w", err)
	}
	return nil
}

// ListStoryCharacters lists characters linked to a story.
func (c *Client) ListStoryCharacters(ctx context.Context, userID, storyID string) ([]entity.Character, error) {
	rows, err := c.list(ctx, userID, "story_characters.list", map[string]any{"story_id": storyID})
	if err != nil {
		return nil, fmt.Errorf("list story characters: %w", err)
	}
	characters := make([]entity.Character, 0, len(rows))
	for _, row := range rows {
		characters = append(characters, decodeCharacter(row))
	}
	return characters, nil
}

// CreateStoryEditRequest records an edit request.
func (c *Client) CreateStoryEditRequest(ctx context.Context, userID, storyID, instruction string) (string, error) {
	row, err := c.call(ctx, userID, "story_edit_requests.create", map[string]any{
		"story_id":    storyID,
		"instruction": instruction,
	})
	if err != nil {
		return "", fmt.Errorf("create story edit request: %w", err)
	}
	return textField(row, "id"), nil
}

// UpdateStoryEditRequestStatus resolves an edit request.
func (c *Client) UpdateStoryEditRequestStatus(ctx context.Context, userID, requestID, status string) error {
	_, err := c.call(ctx, userID, "story_edit_requests.update_status", map[string]any{
		"request_id": requestID,
		"status":     status,
	})
	if err != nil {
		return fmt.Errorf("update story edit request: %w", err)
	}
	return nil
}

// CreateTitle creates a title for a story.
func (c *Client) CreateTitle(ctx context.Context, userID, storyID, title string, isPrimary bool) (entity.Title, error) {
	row, err := c.call(ctx, userID, "titles.create", map[string]any{
		"story_id":   storyID,
		"title":      title,
		"is_primary": isPrimary,
	})
	if err != nil {
		return entity.Title{}, fmt.Errorf("create title: %w", err)
	}
	return decodeTitle(row), nil
}

// ListTitles lists titles for a story.
func (c *Client) ListTitles(ctx context.Context, userID, storyID string) ([]entity.Title, error) {
	rows, err := c.list(ctx, userID, "titles.list", map[string]any{"story_id": storyID})
	if err != nil {
		return nil, fmt.Errorf("list titles: %w", err)
	}
	titles := make([]entity.Title, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, decodeTitle(row))
	}
	return titles, nil
}

// SetPrimaryTitle marks a title primary.
func (c *Client) SetPrimaryTitle(ctx context.Context, userID, storyID, titleID string) error {
	_, err := c.call(ctx, userID, "titles.set_primary", map[string]any{
		"story_id": storyID,
		"title_id": titleID,
	})
	if err != nil {
		return fmt.Errorf("set primary title: %w", err)
	}
	return nil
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

func decodeEpisode(row map[string]any) entity.Episode {
	return entity.Episode{
		ID:             textField(row, "id"),
		SeriesID:       textField(row, "series_id"),
		EpisodeNumber:  intField(row, "episode_number"),
		Idea:           textField(row, "idea"),
		Status:         textField(row, "status"),
		DurationTarget: intField(row, "duration_target"),
	}
}

func decodeStory(row map[string]any) entity.Story {
	return entity.Story{
		ID:          textField(row, "id"),
		EpisodeID:   textField(row, "episode_id"),
		Version:     intField(row, "version"),
		Content:     textField(row, "content"),
		Summary:     textField(row, "summary"),
		Status:      textField(row, "status"),
		ConfirmedBy: textField(row, "confirmed_by"),
	}
}

func decodeCharacter(row map[string]any) entity.Character {
	return entity.Character{
		ID:          textField(row, "id"),
		Name:        textField(row, "name"),
		Role:        textField(row, "role"),
		Description: textField(row, "description"),
	}
}

func decodeTitle(row map[string]any) entity.Title {
	return entity.Title{
		ID:        textField(row, "id"),
		StoryID:   textField(row, "story_id"),
		Title:     textField(row, "title"),
		IsPrimary: boolField(row, "is_primary"),
	}
}

func intField(fields map[string]any, key string) int {
	switch value := fields[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		var result int
		_, _ = fmt.Sscanf(strings.TrimSpace(value), "%d", &result)
		return result
	default:
		return 0
	}
}

func boolField(fields map[string]any, key string) bool {
	switch value := fields[key].(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(value, "true")
	default:
		return false
	}
}
