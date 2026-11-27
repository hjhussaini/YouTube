// Package entity contains story-agent task decoding.
package entity

import (
	"fmt"
	"strings"
)

// TaskFromFields decodes an A2A Struct payload into a Task.
func TaskFromFields(fields map[string]any) Task {
	return Task{
		UserID:                 stringField(fields, "user_id", "userId"),
		SeriesID:               stringField(fields, "series_id"),
		EpisodeNumber:          intField(fields, "episode_number"),
		EpisodeIdea:            stringField(fields, "episode_idea", "idea"),
		SeriesPurpose:          stringField(fields, "series_purpose", "purpose"),
		Name:                   stringField(fields, "task"),
		Tone:                   stringField(fields, "tone"),
		TargetAudience:         stringField(fields, "target_audience"),
		Language:               stringField(fields, "language"),
		DurationTarget:         stringField(fields, "duration_target"),
		Constraints:            stringField(fields, "constraints"),
		PreviousEpisodeSummary: stringField(fields, "previous_episode_summary"),
		Characters:             charactersField(fields),
		WorldFacts:             stringSliceField(fields, "world_facts"),
		StoryID:                stringField(fields, "story_id", "target_id"),
		StoryVersion:           intField(fields, "story_version", "target_version", "version"),
		EditInstruction:        stringField(fields, "edit_instruction"),
		Fields:                 fields,
	}
}

func charactersField(fields map[string]any) []Character {
	items, _ := fields["characters"].([]any)
	characters := make([]Character, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case string:
			if strings.TrimSpace(value) == "" {
				continue
			}
			characters = append(characters, Character{Name: value})
		case map[string]any:
			character := Character{
				ID:          stringField(value, "character_id", "id"),
				Name:        stringField(value, "name"),
				Role:        stringField(value, "role"),
				Description: stringField(value, "description"),
			}
			if profile, ok := value["profile"].(map[string]any); ok {
				character.Profile = profile
			}
			if character.Name == "" && character.ID == "" {
				continue
			}
			characters = append(characters, character)
		}
	}
	return characters
}

func stringSliceField(fields map[string]any, key string) []string {
	items, _ := fields[key].([]any)
	values := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		values = append(values, strings.TrimSpace(text))
	}
	return values
}

func stringField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func intField(fields map[string]any, keys ...string) int {
	for _, key := range keys {
		switch value := fields[key].(type) {
		case float64:
			return int(value)
		case int:
			return value
		case string:
			var result int
			_, _ = fmt.Sscanf(strings.TrimSpace(value), "%d", &result)
			if result != 0 {
				return result
			}
		}
	}
	return 0
}
