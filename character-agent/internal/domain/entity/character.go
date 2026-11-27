// Package entity contains character-agent domain data and constants.
package entity

// Task names dispatched by the orchestrator.
const (
	TaskDefineCharacter  = "define_character"
	TaskReviseCharacter  = "revise_character"
	TaskAnalyzeReference = "analyze_reference"
	TaskGetCharacter     = "get_character"
	TaskPersistFinal     = "persist_final"
)

// Draft and result statuses.
const (
	StatusDraft                = "draft"
	StatusPendingConfirmation  = "pending_confirmation"
	StatusAwaitingConfirmation = "awaiting_confirmation"
	StatusApproved             = "approved"
	StatusRejected             = "rejected"
	StatusNeedsInput           = "needs_input"
	StatusError                = "error"
)

// Agent names used for A2A consultations.
const (
	AgentStory      = "story-agent"
	AgentContinuity = "continuity-agent"
)

// Character is an owned character record.
type Character struct {
	ID          string
	UserID      string
	Name        string
	Role        string
	Description string
	Status      string
}

// Version is a versioned character definition.
type Version struct {
	ID          string
	CharacterID string
	Number      int
	Summary     string
	Status      string
	ConfirmedBy string
}

// Attribute is one key/value entry of a character profile.
type Attribute struct {
	Key   string
	Value string
}

// Accessory is a visual item belonging to a character definition.
type Accessory struct {
	Name        string
	Category    string
	Description string
	Placement   string
	IsSignature bool
}

// ReferenceImage is a user-uploaded 2D or 3D reference.
type ReferenceImage struct {
	ID          string
	Kind        string
	StorageURI  string
	Source      string
	MimeType    string
	Description string
	IsPrimary   bool
}

// Series supplies the context a character must fit.
type Series struct {
	ID             string
	UserID         string
	Name           string
	Purpose        string
	Tone           string
	TargetAudience string
	Language       string
	ArtStyle       string
	Status         string
}

// Design is the generated character definition before persistence.
type Design struct {
	Name        string
	Role        string
	Description string
	Summary     string
	Profile     map[string]any
	Accessories []Accessory
}

// DesignInput carries all context available to the designer.
type DesignInput struct {
	Brief           string
	Series          Series
	Tone            string
	TargetAudience  string
	Language        string
	ArtStyle        string
	Constraints     string
	References      []ReferenceImage
	Observations    map[string]any
	Current         Design
	EditInstruction string
}

// Task is one A2A task request.
type Task struct {
	UserID           string
	SeriesID         string
	Name             string
	Brief            string
	Tone             string
	TargetAudience   string
	Language         string
	ArtStyle         string
	Constraints      string
	CharacterID      string
	CharacterVersion int
	EditInstruction  string
	ReferenceImages  []ReferenceImage
	Fields           map[string]any
}

// Result is the structured A2A response.
type Result struct {
	UserID           string
	SeriesID         string
	CharacterID      string
	CharacterVersion int
	Name             string
	Profile          map[string]any
	Accessories      []Accessory
	Images           []ReferenceImage
	Status           string
	Message          string
	Error            string
}
