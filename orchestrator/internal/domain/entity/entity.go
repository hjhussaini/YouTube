// Package entity contains orchestrator workflow data and domain behavior.
package entity

import (
	"strings"
	"time"
)

const (
	StatusAuthRequired         = "auth_required"
	StatusNeedsInput           = "needs_input"
	StatusInProgress           = "in_progress"
	StatusAwaitingConfirmation = "awaiting_confirmation"
	StatusCompleted            = "completed"
	StatusError                = "error"

	AgentCharacter  = "character-agent"
	AgentStory      = "story-agent"
	AgentContinuity = "continuity-agent"

	GoalCreateSeries    = "create_series"
	GoalDefineCharacter = "define_character"
	GoalProduceEpisode  = "produce_episode"

	TaskGetContext        = "get_context"
	TaskDefineCharacter   = "define_character"
	TaskReviseCharacter   = "revise_character"
	TaskGenerateStory     = "generate_story"
	TaskReviseStory       = "revise_story"
	TaskValidateCharacter = "validate_character"
	TaskValidateStory     = "validate_story"
	TaskValidateIdea      = "validate_idea"
	TaskRecordCanon       = "record_canon"
	TaskReviseCanon       = "revise_canon"
	TaskResolveConflict   = "resolve_conflict"
	TaskPersistFinal      = "persist_final"

	TargetCharacterVersion = "character_version"
	TargetStory            = "story"
	TargetCanonFact        = "canon_fact"
	TargetConflictWaiver   = "conflict_waiver"

	DecisionApprove = "approve"
	DecisionEdit    = "edit"
	DecisionReject  = "reject"

	StatusPendingConfirmation = "pending_confirmation"
	StatusApproved            = "approved"
	StatusRejected            = "rejected"

	ResultPass           = "pass"
	ResultConflictsFound = "conflicts_found"

	SeverityBlocking = "blocking"

	RunInProgress           = "in_progress"
	RunAwaitingConfirmation = "awaiting_confirmation"
	RunBlocked              = "blocked"
	RunCompleted            = "completed"
	RunFailed               = "failed"
	RunCancelled            = "cancelled"

	TaskPending    = "pending"
	TaskDispatched = "dispatched"
	TaskInProgress = "in_progress"
	TaskCompleted  = "completed"
	TaskBlocked    = "blocked"
	TaskFailed     = "failed"
	TaskCancelled  = "cancelled"
)

// Request is a workflow request forwarded by the api-gateway.
// UserID is supplied by the gateway and is the only trusted identity.
type Request struct {
	UserID  string
	Payload map[string]any
}

// Response is the structured workflow result returned to the gateway.
type Response struct {
	Status        string
	ErrorCode     string
	Error         string
	Message       string
	UserID        string
	SeriesID      string
	RunID         string
	EpisodeNumber int
	TargetType    string
	TargetID      string
	Tasks         []map[string]any
	Artifacts     []map[string]any
	Conflicts     []map[string]any
	NextActions   []string
}

// AuthRequired builds a fail-closed response for a missing gateway identity.
func AuthRequired(message string) Response {
	return Response{Status: StatusAuthRequired, ErrorCode: "auth_required", Message: message}
}

// NeedsInput builds a human-readable response asking for missing workflow inputs.
// The questions live in Message only; clients render that text, so mirroring
// them into NextActions would make the assistant repeat itself.
func NeedsInput(userID string, questions []string) Response {
	message := "I need a little more information to continue."
	if len(questions) > 0 {
		message = strings.Join(questions, " ")
	}
	return Response{Status: StatusNeedsInput, UserID: userID, Message: message}
}

// ErrorResponse builds a structured failure response.
func ErrorResponse(userID string, code string, message string) Response {
	return Response{Status: StatusError, UserID: userID, ErrorCode: code, Error: message}
}

// AgentResult is the structured response returned by a specialized agent.
type AgentResult struct {
	Fields map[string]any
}

// String returns a trimmed string field from the agent result.
func (r AgentResult) String(key string) string {
	if r.Fields == nil {
		return ""
	}
	value, ok := r.Fields[key].(string)
	if !ok {
		return ""
	}
	return value
}

// Objects returns a list of structured objects from the agent result.
func (r AgentResult) Objects(key string) []map[string]any {
	if r.Fields == nil {
		return nil
	}
	values, ok := r.Fields[key].([]any)
	if !ok {
		return nil
	}
	objects := make([]map[string]any, 0, len(values))
	for _, value := range values {
		if object, ok := value.(map[string]any); ok {
			objects = append(objects, object)
		}
	}
	return objects
}

// Series is a series owned by the acting user.
type Series struct {
	ID       string
	UserID   string
	Purpose  string
	Tone     string
	Audience string
	Language string
	ArtStyle string
}

// Episode is one episode of a series.
type Episode struct {
	ID            string
	SeriesID      string
	EpisodeNumber int
	Status        string
}

// SeriesInput contains the fields required to create a series.
type SeriesInput struct {
	Name     string
	Purpose  string
	Tone     string
	Audience string
	Language string
	ArtStyle string
}

// Run is one orchestrated workflow execution.
type Run struct {
	ID            string
	UserID        string
	SeriesID      string
	EpisodeID     string
	Goal          string
	Status        string
	Context       string
	EpisodeNumber int
}

// Task is one dispatched unit of agent work.
type Task struct {
	ID        string
	RunID     string
	Agent     string
	Name      string
	Status    string
	Attempts  int
	DependsOn string
	Payload   map[string]any
	Result    map[string]any
	CreatedAt time.Time
}

// Terminal reports whether the task has reached a final state.
func (t Task) Terminal() bool {
	switch t.Status {
	case TaskCompleted, TaskBlocked, TaskFailed, TaskCancelled:
		return true
	default:
		return false
	}
}

// ToMap converts the task to its wire representation.
func (t Task) ToMap() map[string]any {
	return map[string]any{
		"task_id":  t.ID,
		"agent":    t.Agent,
		"task":     t.Name,
		"status":   t.Status,
		"attempts": t.Attempts,
	}
}

// Artifact is a draft or final creative artifact produced by an agent.
type Artifact struct {
	ID        string
	Type      string
	Version   int
	Status    string
	Agent     string
	TaskID    string
	Data      map[string]any
	CreatedAt time.Time
}

// ToMap converts the artifact to its wire representation.
func (a Artifact) ToMap() map[string]any {
	fields := map[string]any{
		"target_type": a.Type,
		"target_id":   a.ID,
		"status":      a.Status,
		"agent":       a.Agent,
	}
	if a.Version > 0 {
		fields["version"] = a.Version
	}
	if a.Type == TargetCharacterVersion {
		fields["character_id"] = a.ID
	}
	if a.Type == TargetStory {
		fields["story_id"] = a.ID
	}
	for key, value := range a.Data {
		fields[key] = value
	}
	return fields
}

// Conflict is a continuity finding routed to its owning agent.
type Conflict struct {
	ID                  string
	TargetID            string
	Description         string
	Severity            string
	OwningAgent         string
	SuggestedResolution string
	Status              string
}

// Open reports whether the finding still requires action.
func (c Conflict) Open() bool {
	return c.Status == "" || c.Status == "open"
}

// ToMap converts the finding to its wire representation.
func (c Conflict) ToMap() map[string]any {
	status := c.Status
	if status == "" {
		status = "open"
	}
	return map[string]any{
		"conflict_id":          c.ID,
		"target_id":            c.TargetID,
		"description":          c.Description,
		"severity":             c.Severity,
		"owning_agent":         c.OwningAgent,
		"suggested_resolution": c.SuggestedResolution,
		"status":               status,
	}
}

// Approval is a recorded human decision on an artifact or waiver.
type Approval struct {
	TargetType  string
	TargetID    string
	Decision    string
	Instruction string
	DecidedBy   string
	CreatedAt   time.Time
}
