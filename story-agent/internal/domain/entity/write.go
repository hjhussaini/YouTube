package entity

// WriteInput carries all context available to the story writer.
type WriteInput struct {
	Series          Series
	Episode         Episode
	EpisodeIdea     string
	SeriesPurpose   string
	Tone            string
	TargetAudience  string
	Language        string
	DurationTarget  string
	Constraints     string
	Reference       Reference
	Current         Draft
	EditInstruction string
}
