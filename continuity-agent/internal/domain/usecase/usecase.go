// Package usecase defines continuity-agent ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
)

// Continuity handles one A2A task.
type Continuity interface {
	Handle(ctx context.Context, task entity.Task) entity.Result
}

// ContinuityStore is the mcp-db persistence port.
type ContinuityStore interface {
	GetSeries(ctx context.Context, userID, seriesID string) (map[string]any, error)
	GetEpisode(ctx context.Context, userID, episodeID string) (map[string]any, error)
	ListEpisodes(ctx context.Context, userID, seriesID string) ([]map[string]any, error)
	GetApprovedStory(ctx context.Context, userID, storyID string) (map[string]any, error)
	GetApprovedCharacterVersion(ctx context.Context, userID, versionID string) (map[string]any, error)
	ListCharacterAttributes(ctx context.Context, userID, versionID string) ([]map[string]any, error)
	ListCharacterAccessories(ctx context.Context, userID, versionID string) ([]map[string]any, error)
	ListSeriesCharacters(ctx context.Context, userID, seriesID string) ([]map[string]any, error)
	ListActiveCanonFacts(ctx context.Context, userID, seriesID string, episodeNumber int) ([]map[string]any, error)
	CreateCanonFact(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error)
	SetCanonFactStatus(ctx context.Context, userID, factID, status string) (map[string]any, error)
	SupersedeCanonFact(ctx context.Context, userID, factID string, fields map[string]any) (map[string]any, error)
	CreateContinuityCheck(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error)
	GetContinuityCheck(ctx context.Context, userID, checkID string) (map[string]any, error)
	CreateContinuityConflict(ctx context.Context, userID, checkID string, fields map[string]any) (map[string]any, error)
	ListContinuityConflicts(ctx context.Context, userID, seriesID, status string) ([]map[string]any, error)
	ResolveContinuityConflict(ctx context.Context, userID, conflictID, status, resolution string) (map[string]any, error)
	CreateTimelineEvent(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error)
	ListTimelineEvents(ctx context.Context, userID, seriesID string) ([]map[string]any, error)
	CreateContinuityNote(ctx context.Context, userID, seriesID string, fields map[string]any) (map[string]any, error)
	ListContinuityNotes(ctx context.Context, userID, seriesID string) ([]map[string]any, error)
}

// Analyzer evaluates artifacts against canon and extracts canon proposals.
type Analyzer interface {
	Validate(ctx context.Context, input entity.ValidationInput) (entity.ValidationReport, error)
	ExtractCanon(ctx context.Context, input entity.CanonInput) ([]entity.CanonUpdate, error)
}

// Consultant delegates a consultation to another agent.
type Consultant interface {
	Consult(ctx context.Context, userID, agent, task string, fields map[string]any) (map[string]any, error)
}
