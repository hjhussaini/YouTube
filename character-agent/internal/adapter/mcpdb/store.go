package mcpdb

import (
	"context"
	"fmt"
	"strings"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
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
		ArtStyle:       textField(row, "art_style"),
		Status:         textField(row, "status"),
	}, nil
}

// CreateCharacter creates an owned character record.
func (c *Client) CreateCharacter(ctx context.Context, userID, name, role, description, status string) (entity.Character, error) {
	row, err := c.call(ctx, userID, "characters.create", map[string]any{
		"name": name, "role": role, "description": description, "status": status,
	})
	if err != nil {
		return entity.Character{}, fmt.Errorf("create character: %w", err)
	}
	return decodeCharacter(row), nil
}

// GetCharacter reads an owned character record.
func (c *Client) GetCharacter(ctx context.Context, userID, characterID string) (entity.Character, error) {
	row, err := c.call(ctx, userID, "characters.get", map[string]any{"character_id": characterID})
	if err != nil {
		return entity.Character{}, fmt.Errorf("get character: %w", err)
	}
	return decodeCharacter(row), nil
}

// ListCharacters lists the user's characters.
func (c *Client) ListCharacters(ctx context.Context, userID string) ([]entity.Character, error) {
	rows, err := c.list(ctx, userID, "characters.list", nil)
	if err != nil {
		return nil, fmt.Errorf("list characters: %w", err)
	}
	characters := make([]entity.Character, 0, len(rows))
	for _, row := range rows {
		characters = append(characters, decodeCharacter(row))
	}
	return characters, nil
}

// SetCharacterStatus updates the character status.
func (c *Client) SetCharacterStatus(ctx context.Context, userID, characterID, status string) (entity.Character, error) {
	row, err := c.call(ctx, userID, "characters.set_status", map[string]any{
		"character_id": characterID, "status": status,
	})
	if err != nil {
		return entity.Character{}, fmt.Errorf("set character status: %w", err)
	}
	return decodeCharacter(row), nil
}

// CreateVersion creates the next character definition version.
func (c *Client) CreateVersion(ctx context.Context, userID, characterID, summary, status string) (entity.Version, error) {
	row, err := c.call(ctx, userID, "character_versions.create", map[string]any{
		"character_id": characterID, "summary": summary, "status": status,
	})
	if err != nil {
		return entity.Version{}, fmt.Errorf("create character version: %w", err)
	}
	return decodeVersion(row), nil
}

// ListVersions lists all versions of a character.
func (c *Client) ListVersions(ctx context.Context, userID, characterID string) ([]entity.Version, error) {
	rows, err := c.list(ctx, userID, "character_versions.list", map[string]any{"character_id": characterID})
	if err != nil {
		return nil, fmt.Errorf("list character versions: %w", err)
	}
	versions := make([]entity.Version, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, decodeVersion(row))
	}
	return versions, nil
}

// SetVersionStatus updates a character version status.
func (c *Client) SetVersionStatus(ctx context.Context, userID, versionID, status string) (entity.Version, error) {
	row, err := c.call(ctx, userID, "character_versions.set_status", map[string]any{
		"character_version_id": versionID, "status": status,
	})
	if err != nil {
		return entity.Version{}, fmt.Errorf("set character version status: %w", err)
	}
	return decodeVersion(row), nil
}

// UpsertAttribute writes one profile attribute.
func (c *Client) UpsertAttribute(ctx context.Context, userID, versionID, key, value string) error {
	_, err := c.call(ctx, userID, "character_attributes.upsert", map[string]any{
		"character_version_id": versionID,
		"attribute_key":        key,
		"attribute_value":      value,
	})
	if err != nil {
		return fmt.Errorf("upsert character attribute: %w", err)
	}
	return nil
}

// ListAttributes reads all profile attributes of a version.
func (c *Client) ListAttributes(ctx context.Context, userID, versionID string) ([]entity.Attribute, error) {
	rows, err := c.list(ctx, userID, "character_attributes.list", map[string]any{"character_version_id": versionID})
	if err != nil {
		return nil, fmt.Errorf("list character attributes: %w", err)
	}
	attributes := make([]entity.Attribute, 0, len(rows))
	for _, row := range rows {
		attributes = append(attributes, entity.Attribute{
			Key:   textField(row, "attribute_key"),
			Value: textField(row, "attribute_value"),
		})
	}
	return attributes, nil
}

// UpsertAccessory writes one accessory of a version.
func (c *Client) UpsertAccessory(ctx context.Context, userID, versionID string, accessory entity.Accessory) error {
	_, err := c.call(ctx, userID, "character_accessories.upsert", map[string]any{
		"character_version_id": versionID,
		"name":                 accessory.Name,
		"category":             accessory.Category,
		"description":          accessory.Description,
		"placement":            accessory.Placement,
		"is_signature":         accessory.IsSignature,
	})
	if err != nil {
		return fmt.Errorf("upsert character accessory: %w", err)
	}
	return nil
}

// ListAccessories reads all accessories of a version.
func (c *Client) ListAccessories(ctx context.Context, userID, versionID string) ([]entity.Accessory, error) {
	rows, err := c.list(ctx, userID, "character_accessories.list", map[string]any{"character_version_id": versionID})
	if err != nil {
		return nil, fmt.Errorf("list character accessories: %w", err)
	}
	accessories := make([]entity.Accessory, 0, len(rows))
	for _, row := range rows {
		accessories = append(accessories, entity.Accessory{
			Name:        textField(row, "name"),
			Category:    textField(row, "category"),
			Description: textField(row, "description"),
			Placement:   textField(row, "placement"),
			IsSignature: boolField(row, "is_signature"),
		})
	}
	return accessories, nil
}

// CreateImage registers an uploaded reference image.
func (c *Client) CreateImage(ctx context.Context, userID, characterID string, image entity.ReferenceImage) (entity.ReferenceImage, error) {
	source := image.Source
	if strings.TrimSpace(source) == "" {
		source = "user_upload"
	}
	row, err := c.call(ctx, userID, "character_images.create", map[string]any{
		"character_id": characterID,
		"kind":         image.Kind,
		"storage_uri":  image.StorageURI,
		"source":       source,
		"mime_type":    image.MimeType,
		"description":  image.Description,
		"is_primary":   image.IsPrimary,
	})
	if err != nil {
		return entity.ReferenceImage{}, fmt.Errorf("create character image: %w", err)
	}
	return decodeImage(row), nil
}

// ListImages reads reference images of a character.
func (c *Client) ListImages(ctx context.Context, userID, characterID string) ([]entity.ReferenceImage, error) {
	rows, err := c.list(ctx, userID, "character_images.list", map[string]any{"character_id": characterID})
	if err != nil {
		return nil, fmt.Errorf("list character images: %w", err)
	}
	images := make([]entity.ReferenceImage, 0, len(rows))
	for _, row := range rows {
		images = append(images, decodeImage(row))
	}
	return images, nil
}

// SetPrimaryImage marks one image as the character's primary reference.
func (c *Client) SetPrimaryImage(ctx context.Context, userID, imageID string) error {
	_, err := c.call(ctx, userID, "character_images.set_primary", map[string]any{"image_id": imageID})
	if err != nil {
		return fmt.Errorf("set primary character image: %w", err)
	}
	return nil
}

// CreateEditRequest records a human edit request for a character.
func (c *Client) CreateEditRequest(ctx context.Context, userID, characterID, instruction string) (string, error) {
	row, err := c.call(ctx, userID, "character_edit_requests.create", map[string]any{
		"character_id": characterID,
		"instruction":  instruction,
	})
	if err != nil {
		return "", fmt.Errorf("create character edit request: %w", err)
	}
	return textField(row, "id"), nil
}

// UpdateEditRequestStatus resolves a recorded edit request.
func (c *Client) UpdateEditRequestStatus(ctx context.Context, userID, requestID, status string) error {
	_, err := c.call(ctx, userID, "character_edit_requests.update_status", map[string]any{
		"request_id": requestID,
		"status":     status,
	})
	if err != nil {
		return fmt.Errorf("update character edit request: %w", err)
	}
	return nil
}

// LinkSeriesCharacter links a character to a series owned by the same user.
func (c *Client) LinkSeriesCharacter(ctx context.Context, userID, seriesID, characterID, role string) error {
	_, err := c.call(ctx, userID, "series_characters.link", map[string]any{
		"series_id":      seriesID,
		"character_id":   characterID,
		"role_in_series": role,
	})
	if err != nil {
		return fmt.Errorf("link series character: %w", err)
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

func decodeCharacter(row map[string]any) entity.Character {
	return entity.Character{
		ID:          textField(row, "id"),
		UserID:      textField(row, "user_id"),
		Name:        textField(row, "name"),
		Role:        textField(row, "role"),
		Description: textField(row, "description"),
		Status:      textField(row, "status"),
	}
}

func decodeVersion(row map[string]any) entity.Version {
	return entity.Version{
		ID:          textField(row, "id"),
		CharacterID: textField(row, "character_id"),
		Number:      intField(row, "version"),
		Summary:     textField(row, "summary"),
		Status:      textField(row, "status"),
		ConfirmedBy: textField(row, "confirmed_by"),
	}
}

func decodeImage(row map[string]any) entity.ReferenceImage {
	return entity.ReferenceImage{
		ID:          textField(row, "id"),
		Kind:        textField(row, "kind"),
		StorageURI:  textField(row, "storage_uri"),
		Source:      textField(row, "source"),
		MimeType:    textField(row, "mime_type"),
		Description: textField(row, "description"),
		IsPrimary:   boolField(row, "is_primary"),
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
		_, _ = fmt.Sscanf(value, "%d", &result)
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
