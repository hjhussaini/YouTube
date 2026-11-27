// Package usecase defines the orchestrator ports.
package usecase

import (
	"context"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
)

// Workflow coordinates one authenticated workflow request.
type Workflow interface {
	Handle(ctx context.Context, req entity.Request) (entity.Response, error)
}

// AgentClient dispatches a task to a specialized agent over A2A.
type AgentClient interface {
	Dispatch(ctx context.Context, task entity.Task) (entity.AgentResult, error)
}

// RunStore persists workflow runs, tasks, and approvals via mcp-db tools.
type RunStore interface {
	CreateRun(ctx context.Context, userID string, run entity.Run) (entity.Run, error)
	GetRun(ctx context.Context, userID string, runID string) (entity.Run, error)
	ListRuns(ctx context.Context, userID string, seriesID string) ([]entity.Run, error)
	PauseRuns(ctx context.Context, userID string) error
	UpdateRunStatus(ctx context.Context, userID string, runID string, status string) error
	CreateTask(ctx context.Context, userID string, task entity.Task) (entity.Task, error)
	UpdateTask(ctx context.Context, userID string, task entity.Task) error
	ListTasks(ctx context.Context, userID string, runID string) ([]entity.Task, error)
	CreateApproval(ctx context.Context, userID string, runID string, approval entity.Approval) error
	ListApprovals(ctx context.Context, userID string, runID string) ([]entity.Approval, error)
}

// ContentStore reads and writes series and episode records via mcp-db tools.
type ContentStore interface {
	GetSeries(ctx context.Context, userID string, seriesID string) (entity.Series, error)
	CreateSeries(ctx context.Context, userID string, input entity.SeriesInput) (entity.Series, error)
	CreateEpisode(ctx context.Context, userID string, seriesID string, number int, idea string) (entity.Episode, error)
	UpdateEpisodeStatus(ctx context.Context, userID string, episodeID string, status string) error
}
