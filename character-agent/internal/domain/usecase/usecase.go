// Package usecase defines character-agent ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

// Character handles one A2A task.
type Character interface {
	Handle(ctx context.Context, task entity.Task) entity.Result
}

// CharacterStore is the mcp-db persistence port.
type CharacterStore interface {
	GetSeries(ctx context.Context, userID, seriesID string) (entity.Series, error)
	CreateCharacter(ctx context.Context, userID, name, role, description, status string) (entity.Character, error)
	GetCharacter(ctx context.Context, userID, characterID string) (entity.Character, error)
	ListCharacters(ctx context.Context, userID string) ([]entity.Character, error)
	SetCharacterStatus(ctx context.Context, userID, characterID, status string) (entity.Character, error)
	CreateVersion(ctx context.Context, userID, characterID, summary, status string) (entity.Version, error)
	ListVersions(ctx context.Context, userID, characterID string) ([]entity.Version, error)
	SetVersionStatus(ctx context.Context, userID, versionID, status string) (entity.Version, error)
	UpsertAttribute(ctx context.Context, userID, versionID, key, value string) error
	ListAttributes(ctx context.Context, userID, versionID string) ([]entity.Attribute, error)
	UpsertAccessory(ctx context.Context, userID, versionID string, accessory entity.Accessory) error
	ListAccessories(ctx context.Context, userID, versionID string) ([]entity.Accessory, error)
	CreateImage(ctx context.Context, userID, characterID string, image entity.ReferenceImage) (entity.ReferenceImage, error)
	ListImages(ctx context.Context, userID, characterID string) ([]entity.ReferenceImage, error)
	SetPrimaryImage(ctx context.Context, userID, imageID string) error
	CreateEditRequest(ctx context.Context, userID, characterID, instruction string) (string, error)
	UpdateEditRequestStatus(ctx context.Context, userID, requestID, status string) error
	LinkSeriesCharacter(ctx context.Context, userID, seriesID, characterID, role string) error
}

// Designer generates and revises character definitions.
type Designer interface {
	Define(ctx context.Context, input entity.DesignInput) (entity.Design, error)
	Revise(ctx context.Context, input entity.DesignInput) (entity.Design, error)
	AnalyzeReferences(ctx context.Context, images []entity.ReferenceImage) (map[string]any, error)
}

// Consultant delegates a consultation to another agent.
type Consultant interface {
	Consult(ctx context.Context, userID, agent, task string, fields map[string]any) (map[string]any, error)
}
