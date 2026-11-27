// Package usecase defines story-agent ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
)

// Story handles one A2A task.
type Story interface {
	Handle(ctx context.Context, task entity.Task) entity.Result
}

// StoryStore is the mcp-db persistence port.
type StoryStore interface {
	GetSeries(ctx context.Context, userID, seriesID string) (entity.Series, error)
	GetEpisode(ctx context.Context, userID, episodeID string) (entity.Episode, error)
	ListEpisodes(ctx context.Context, userID, seriesID string) ([]entity.Episode, error)
	GetCharacter(ctx context.Context, userID, characterID string) (entity.Character, error)
	ListContinuityNotes(ctx context.Context, userID, seriesID string) ([]string, error)
	CreateStoryDraft(ctx context.Context, userID, episodeID, content, summary, status string) (entity.Story, error)
	GetStory(ctx context.Context, userID, storyID string) (entity.Story, error)
	ListStoryVersions(ctx context.Context, userID, episodeID string) ([]entity.Story, error)
	SetStoryStatus(ctx context.Context, userID, storyID, status string) (entity.Story, error)
	LinkStoryCharacter(ctx context.Context, userID, storyID, characterID string) error
	ListStoryCharacters(ctx context.Context, userID, storyID string) ([]entity.Character, error)
	CreateStoryEditRequest(ctx context.Context, userID, storyID, instruction string) (string, error)
	UpdateStoryEditRequestStatus(ctx context.Context, userID, requestID, status string) error
	CreateTitle(ctx context.Context, userID, storyID, title string, isPrimary bool) (entity.Title, error)
	ListTitles(ctx context.Context, userID, storyID string) ([]entity.Title, error)
	SetPrimaryTitle(ctx context.Context, userID, storyID, titleID string) error
}

// Writer generates and revises episode stories.
type Writer interface {
	Write(ctx context.Context, input entity.WriteInput) (entity.Draft, error)
	Revise(ctx context.Context, input entity.WriteInput) (entity.Draft, error)
}

// Consultant delegates a consultation to another agent.
type Consultant interface {
	Consult(ctx context.Context, userID, agent, task string, fields map[string]any) (map[string]any, error)
}
