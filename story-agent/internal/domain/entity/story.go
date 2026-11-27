// Package entity contains story-agent domain data and constants.
package entity

// Task names dispatched by the orchestrator.
const (
	TaskGenerateStory = "generate_story"
	TaskReviseStory   = "revise_story"
	TaskGetStory      = "get_story"
	TaskPersistFinal  = "persist_final"
)

// Story and result statuses.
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
	AgentCharacter  = "character-agent"
	AgentContinuity = "continuity-agent"
)

// Series supplies the story context for an episode.
type Series struct {
	ID             string
	UserID         string
	Name           string
	Purpose        string
	Tone           string
	TargetAudience string
	Language       string
	NamingStyle    string
	ArtStyle       string
	Status         string
}

// Episode is the episode record for the requested story.
type Episode struct {
	ID             string
	SeriesID       string
	EpisodeNumber  int
	Idea           string
	Status         string
	DurationTarget int
}

// Story is a persisted story version.
type Story struct {
	ID          string
	EpisodeID   string
	Version     int
	Content     string
	Summary     string
	Status      string
	ConfirmedBy string
}

// Title is a story title candidate.
type Title struct {
	ID        string
	StoryID   string
	Title     string
	IsPrimary bool
}

// Character is the minimum character context needed for storytelling.
type Character struct {
	ID          string
	Name        string
	Role        string
	Description string
	Profile     map[string]any
}

// Reference is continuity context for the current episode.
type Reference struct {
	PreviousEpisodeSummary string
	ContinuityNotes        []string
	Characters             []Character
	WorldFacts             []string
}

// Draft is the generated story before or after persistence.
type Draft struct {
	Title             string
	TitleAlternatives []string
	Story             string
	Summary           string
	CharactersUsed    []string
}

// Task is one A2A task request.
type Task struct {
	UserID                 string
	SeriesID               string
	EpisodeNumber          int
	EpisodeIdea            string
	SeriesPurpose          string
	Name                   string
	Tone                   string
	TargetAudience         string
	Language               string
	DurationTarget         string
	Constraints            string
	PreviousEpisodeSummary string
	Characters             []Character
	WorldFacts             []string
	StoryID                string
	StoryVersion           int
	EditInstruction        string
	Fields                 map[string]any
}

// Result is the structured A2A response.
type Result struct {
	UserID            string
	SeriesID          string
	EpisodeNumber     int
	StoryID           string
	StoryVersion      int
	Title             string
	TitleAlternatives []string
	Story             string
	Summary           string
	CharactersUsed    []string
	Status            string
	Message           string
	Error             string
}
