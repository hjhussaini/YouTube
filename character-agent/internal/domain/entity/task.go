// Package entity contains character-agent domain task decoding.
package entity

import "fmt"

// TaskFromFields decodes an A2A Struct payload into a Task.
func TaskFromFields(fields map[string]any) Task {
	return Task{
		UserID:           stringField(fields, "user_id", "userId"),
		SeriesID:         stringField(fields, "series_id"),
		Name:             stringField(fields, "task"),
		Brief:            stringField(fields, "character_brief", "brief"),
		Tone:             stringField(fields, "tone"),
		TargetAudience:   stringField(fields, "target_audience"),
		Language:         stringField(fields, "language"),
		ArtStyle:         stringField(fields, "art_style"),
		Constraints:      stringField(fields, "constraints"),
		CharacterID:      stringField(fields, "character_id", "target_id"),
		CharacterVersion: intField(fields, "character_version", "target_version", "version"),
		EditInstruction:  stringField(fields, "edit_instruction"),
		ReferenceImages:  imagesField(fields),
		Fields:           fields,
	}
}

func imagesField(fields map[string]any) []ReferenceImage {
	items, _ := fields["reference_images"].([]any)
	images := make([]ReferenceImage, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		images = append(images, ReferenceImage{
			Kind:        stringField(row, "kind"),
			StorageURI:  stringField(row, "storage_uri", "uri", "storageUri"),
			Source:      stringField(row, "source"),
			MimeType:    stringField(row, "mime_type"),
			Description: stringField(row, "description"),
			IsPrimary:   boolField(row, "is_primary"),
		})
	}
	return images
}

func stringField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && value != "" {
			return value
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
			_, _ = fmt.Sscanf(value, "%d", &result)
			if result != 0 {
				return result
			}
		}
	}
	return 0
}

func boolField(fields map[string]any, key string) bool {
	value, _ := fields[key].(bool)
	return value
}
