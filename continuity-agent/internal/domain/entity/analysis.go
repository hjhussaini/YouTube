package entity

// ValidationInput carries context for continuity validation.
type ValidationInput struct {
	Series          map[string]any
	TargetType      string
	TargetID        string
	EpisodeNumber   int
	Content         map[string]any
	CanonFacts      []map[string]any
	Timeline        []map[string]any
	CharacterStates []map[string]any
	ContinuityNotes []string
	PreviousSummary string
	Constraints     string
}

// ValidationReport is the analyzer output.
type ValidationReport struct {
	Result    string
	Conflicts []Conflict
	Summary   string
}

// CanonInput carries context for canon extraction.
type CanonInput struct {
	Series        map[string]any
	TargetType    string
	TargetID      string
	EpisodeNumber int
	Content       map[string]any
	CanonFacts    []map[string]any
}
