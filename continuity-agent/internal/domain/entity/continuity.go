// Package entity contains continuity-agent domain data and constants.
package entity

// Task names dispatched by the orchestrator.
const (
	TaskValidateStory     = "validate_story"
	TaskValidateCharacter = "validate_character"
	TaskValidateIdea      = "validate_idea"
	TaskRecordCanon       = "record_canon"
	TaskGetContext        = "get_context"
	TaskResolveConflict   = "resolve_conflict"
	TaskReviseCanon       = "revise_canon"
)

// Result and status values.
const (
	ResultPass           = "pass"
	ResultConflictsFound = "conflicts_found"

	StatusCompleted            = "completed"
	StatusAwaitingConfirmation = "awaiting_confirmation"
	StatusNeedsInput           = "needs_input"
	StatusError                = "error"

	StatusPendingConfirmation = "pending_confirmation"
	StatusApproved            = "approved"
	StatusSuperseded          = "superseded"
	StatusRejected            = "rejected"
)

// Severity values.
const (
	SeverityMinor    = "minor"
	SeverityMajor    = "major"
	SeverityBlocking = "blocking"
)

// Agent names.
const (
	AgentStory     = "story-agent"
	AgentCharacter = "character-agent"
)

// Target types.
const (
	TargetStory            = "story"
	TargetCharacterVersion = "character_version"
	TargetEpisodeIdea      = "episode_idea"
)

// Conflict is a continuity finding.
type Conflict struct {
	ConflictID         string
	CanonFactID        string
	Description        string
	Severity           string
	SuggestedResolution string
	OwningAgent        string
	Status             string
}

// CanonUpdate is a proposed or applied canon change.
type CanonUpdate struct {
	CanonFactID string
	Category    string
	Subject     string
	Fact        string
	Status      string
	Source      string
}

// Context is continuity context served to other agents.
type Context struct {
	SeriesID          string
	CanonSummary      []map[string]any
	CharacterStates   []map[string]any
	Timeline          []map[string]any
	OpenConflicts     []map[string]any
	ContinuityNotes   []string
}

// Task is one A2A task request.
type Task struct {
	UserID                 string
	SeriesID               string
	Name                   string
	TargetType             string
	TargetID               string
	EpisodeNumber          int
	StoryID                string
	CharacterVersionID     string
	ConflictID             string
	ResolutionInstruction  string
	Content                map[string]any
	PreviousEpisodeSummary string
	Constraints            string
	Fields                 map[string]any
}

// Result is the structured A2A response.
type Result struct {
	UserID       string
	SeriesID     string
	Task         string
	CheckID      string
	Result       string
	Conflicts    []Conflict
	CanonUpdates []CanonUpdate
	Context      map[string]any
	Status       string
	Message      string
	Error        string
}
