package app

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
)

type fakeStore struct {
	series      entity.Series
	episode     entity.Episode
	stories     map[string]entity.Story
	versions    []entity.Story
	titles      []entity.Title
	characters  map[string]entity.Character
	linked      []string
	editReqID   string
	editStatus  string
	setStatus   string
}

func (f *fakeStore) GetSeries(_ context.Context, _, _ string) (entity.Series, error) {
	return f.series, nil
}
func (f *fakeStore) GetEpisode(_ context.Context, _, _ string) (entity.Episode, error) {
	return f.episode, nil
}
func (f *fakeStore) ListEpisodes(_ context.Context, _, _ string) ([]entity.Episode, error) {
	return []entity.Episode{f.episode}, nil
}
func (f *fakeStore) GetCharacter(_ context.Context, _, id string) (entity.Character, error) {
	if c, ok := f.characters[id]; ok {
		return c, nil
	}
	return entity.Character{}, entity.ErrNotFound
}
func (f *fakeStore) ListContinuityNotes(_ context.Context, _, _ string) ([]string, error) {
	return []string{"Keep the glowing compass"}, nil
}
func (f *fakeStore) CreateStoryDraft(_ context.Context, _, episodeID, content, summary, status string) (entity.Story, error) {
	version := len(f.versions) + 1
	story := entity.Story{ID: "story-" + string(rune('0'+version)), EpisodeID: episodeID, Version: version, Content: content, Summary: summary, Status: status}
	if f.stories == nil {
		f.stories = map[string]entity.Story{}
	}
	f.stories[story.ID] = story
	f.versions = append(f.versions, story)
	return story, nil
}
func (f *fakeStore) GetStory(_ context.Context, _, storyID string) (entity.Story, error) {
	s, ok := f.stories[storyID]
	if !ok {
		return entity.Story{}, entity.ErrNotFound
	}
	return s, nil
}
func (f *fakeStore) ListStoryVersions(_ context.Context, _, _ string) ([]entity.Story, error) {
	return f.versions, nil
}
func (f *fakeStore) SetStoryStatus(_ context.Context, _, storyID, status string) (entity.Story, error) {
	f.setStatus = status
	s := f.stories[storyID]
	s.Status = status
	f.stories[storyID] = s
	return s, nil
}
func (f *fakeStore) LinkStoryCharacter(_ context.Context, _, _, characterID string) error {
	f.linked = append(f.linked, characterID)
	return nil
}
func (f *fakeStore) ListStoryCharacters(_ context.Context, _, _ string) ([]entity.Character, error) {
	return []entity.Character{{ID: "char-1", Name: "Luna"}}, nil
}
func (f *fakeStore) CreateStoryEditRequest(_ context.Context, _, _, _ string) (string, error) {
	f.editReqID = "edit-1"
	return f.editReqID, nil
}
func (f *fakeStore) UpdateStoryEditRequestStatus(_ context.Context, _, _, status string) error {
	f.editStatus = status
	return nil
}
func (f *fakeStore) CreateTitle(_ context.Context, _, storyID, title string, isPrimary bool) (entity.Title, error) {
	t := entity.Title{ID: "title-" + title[:1], StoryID: storyID, Title: title, IsPrimary: isPrimary}
	f.titles = append(f.titles, t)
	return t, nil
}
func (f *fakeStore) ListTitles(_ context.Context, _, _ string) ([]entity.Title, error) {
	return f.titles, nil
}
func (f *fakeStore) SetPrimaryTitle(_ context.Context, _, _, _ string) error { return nil }

type fakeWriter struct {
	draft entity.Draft
	err   error
}

func (f fakeWriter) Write(_ context.Context, _ entity.WriteInput) (entity.Draft, error) {
	return f.draft, f.err
}
func (f fakeWriter) Revise(_ context.Context, _ entity.WriteInput) (entity.Draft, error) {
	return f.draft, f.err
}

type fakeConsultant struct{}

func (fakeConsultant) Consult(_ context.Context, _, _, _ string, _ map[string]any) (map[string]any, error) {
	return map[string]any{"status": "ok"}, nil
}

func TestGenerateStoryAwaitingConfirmation(t *testing.T) {
	store := &fakeStore{
		series:  entity.Series{ID: "series-1", UserID: "user-1", Purpose: "Teach curiosity", Tone: "warm"},
		episode: entity.Episode{ID: "ep-1", SeriesID: "series-1", EpisodeNumber: 1, Idea: "A map glows"},
		characters: map[string]entity.Character{
			"char-1": {ID: "char-1", Name: "Luna", Role: "Explorer"},
		},
	}
	svc := New(store, fakeWriter{draft: entity.Draft{
		Title: "The Glowing Map", TitleAlternatives: []string{"Map of Stars"},
		Story: "Luna finds a glowing map.", Summary: "Luna discovers a map.",
		CharactersUsed: []string{"Luna"},
	}}, fakeConsultant{})

	result := svc.Handle(context.Background(), entity.Task{
		UserID: "user-1", SeriesID: "series-1", EpisodeNumber: 1,
		EpisodeIdea: "A map glows", SeriesPurpose: "Teach curiosity",
		Name: entity.TaskGenerateStory,
		Characters: []entity.Character{{ID: "char-1"}},
	})

	if result.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want %q (%s)", result.Status, entity.StatusAwaitingConfirmation, result.Error)
	}
	if result.StoryID == "" || result.Title != "The Glowing Map" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(store.linked) != 1 || store.linked[0] != "char-1" {
		t.Fatalf("linked = %#v, want [char-1]", store.linked)
	}
}

func TestReviseStoryCreatesNewVersion(t *testing.T) {
	store := &fakeStore{
		series:  entity.Series{ID: "series-1", UserID: "user-1", Purpose: "Teach curiosity"},
		episode: entity.Episode{ID: "ep-1", SeriesID: "series-1", EpisodeNumber: 1, Idea: "A map glows"},
		stories: map[string]entity.Story{
			"story-1": {ID: "story-1", EpisodeID: "ep-1", Version: 1, Content: "Old", Summary: "Old", Status: entity.StatusPendingConfirmation},
		},
		versions: []entity.Story{{ID: "story-1", EpisodeID: "ep-1", Version: 1, Content: "Old", Summary: "Old", Status: entity.StatusPendingConfirmation}},
		titles:   []entity.Title{{ID: "t1", StoryID: "story-1", Title: "Old", IsPrimary: true}},
	}
	svc := New(store, fakeWriter{draft: entity.Draft{Title: "New", Story: "New story", Summary: "New summary"}}, fakeConsultant{})

	result := svc.Handle(context.Background(), entity.Task{
		UserID: "user-1", SeriesID: "series-1", EpisodeNumber: 1,
		Name: entity.TaskReviseStory, StoryID: "story-1", EditInstruction: "Make it brighter",
	})

	if result.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, error=%s", result.Status, result.Error)
	}
	if result.StoryVersion != 2 {
		t.Fatalf("version = %d, want 2", result.StoryVersion)
	}
	if store.editStatus != "applied" {
		t.Fatalf("edit status = %q, want applied", store.editStatus)
	}
}

func TestPersistFinalApprovesStory(t *testing.T) {
	store := &fakeStore{
		series:  entity.Series{ID: "series-1", UserID: "user-1"},
		episode: entity.Episode{ID: "ep-1", SeriesID: "series-1", EpisodeNumber: 1},
		stories: map[string]entity.Story{
			"story-1": {ID: "story-1", EpisodeID: "ep-1", Version: 1, Content: "Story", Summary: "Sum", Status: entity.StatusPendingConfirmation},
		},
	}
	svc := New(store, fakeWriter{}, fakeConsultant{})
	result := svc.Handle(context.Background(), entity.Task{UserID: "user-1", Name: entity.TaskPersistFinal, StoryID: "story-1"})
	if result.Status != entity.StatusApproved {
		t.Fatalf("status = %q, error=%s", result.Status, result.Error)
	}
	if store.setStatus != entity.StatusApproved {
		t.Fatalf("setStatus = %q, want approved", store.setStatus)
	}
}

func TestGenerateStoryNeedsInput(t *testing.T) {
	svc := New(&fakeStore{}, fakeWriter{}, fakeConsultant{})
	result := svc.Handle(context.Background(), entity.Task{UserID: "user-1", Name: entity.TaskGenerateStory, SeriesID: "series-1"})
	if result.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want needs_input", result.Status)
	}
}
