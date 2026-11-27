package entity

import (
	"fmt"
	"strings"
)

// TaskFromFields decodes an A2A Struct payload into a Task.
func TaskFromFields(fields map[string]any) Task {
	content, _ := fields["content"].(map[string]any)
	if content == nil {
		content = map[string]any{}
		// lift common artifact fields into content for convenience
		for _, k := range []string{"story", "title", "summary", "profile", "accessories", "name", "description", "character_brief", "episode_idea", "idea"} {
			if v, ok := fields[k]; ok {
				content[k] = v
			}
		}
	}
	return Task{
		UserID:                 stringField(fields, "user_id", "userId"),
		SeriesID:               stringField(fields, "series_id"),
		Name:                   stringField(fields, "task"),
		TargetType:             stringField(fields, "target_type"),
		TargetID:               stringField(fields, "target_id", "story_id", "character_version_id"),
		EpisodeNumber:          intField(fields, "episode_number"),
		StoryID:                stringField(fields, "story_id"),
		CharacterVersionID:     stringField(fields, "character_version_id", "target_id"),
		ConflictID:             stringField(fields, "conflict_id"),
		ResolutionInstruction:  stringField(fields, "resolution_instruction", "edit_instruction"),
		Content:                content,
		PreviousEpisodeSummary: stringField(fields, "previous_episode_summary"),
		Constraints:            stringField(fields, "constraints"),
		Fields:                 fields,
	}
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
