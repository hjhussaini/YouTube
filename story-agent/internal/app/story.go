// Package app implements story-agent task handling.
package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/story-agent/internal/domain/usecase"
)

// Service handles story tasks through domain ports.
type Service struct {
	store      usecase.StoryStore
	writer     usecase.Writer
	consultant usecase.Consultant
}

// New creates a Service.
func New(store usecase.StoryStore, writer usecase.Writer, consultant usecase.Consultant) *Service {
	return &Service{store: store, writer: writer, consultant: consultant}
}

// Handle processes one A2A task and always returns a structured result.
func (s *Service) Handle(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.UserID) == "" {
		return errorResult("", "", 0, "user_id is required")
	}
	switch strings.ToLower(strings.TrimSpace(task.Name)) {
	case entity.TaskGenerateStory:
		return s.generate(ctx, task)
	case entity.TaskReviseStory:
		return s.revise(ctx, task)
	case entity.TaskGetStory:
		return s.get(ctx, task)
	case entity.TaskPersistFinal:
		return s.persist(ctx, task)
	default:
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, "unsupported task: "+task.Name)
	}
}

func (s *Service) generate(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.SeriesID) == "" {
		return needsInput(task, "series_id is required")
	}
	if task.EpisodeNumber <= 0 {
		return needsInput(task, "episode_number is required")
	}
	if strings.TrimSpace(task.EpisodeIdea) == "" {
		return needsInput(task, "episode_idea is required")
	}

	series, err := s.store.GetSeries(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("load series: %v", err))
	}
	seriesPurpose := first(task.SeriesPurpose, series.Purpose)
	if strings.TrimSpace(seriesPurpose) == "" {
		return needsInput(task, "series_purpose is required")
	}

	episode, err := s.resolveEpisode(ctx, task)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}
	reference, err := s.buildReference(ctx, task, series, episode)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}

	draft, err := s.writer.Write(ctx, entity.WriteInput{
		Series:         series,
		Episode:        episode,
		EpisodeIdea:    task.EpisodeIdea,
		SeriesPurpose:  seriesPurpose,
		Tone:           first(task.Tone, series.Tone),
		TargetAudience: first(task.TargetAudience, series.TargetAudience),
		Language:       first(task.Language, series.Language),
		DurationTarget: task.DurationTarget,
		Constraints:    task.Constraints,
		Reference:      reference,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("write story: %v", err))
	}

	story, err := s.store.CreateStoryDraft(ctx, task.UserID, episode.ID, draft.Story, draft.Summary, entity.StatusPendingConfirmation)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("create story draft: %v", err))
	}
	if err := s.persistTitles(ctx, task.UserID, story.ID, draft); err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}
	if err := s.linkCharacters(ctx, task, story.ID, reference.Characters, draft.CharactersUsed); err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}

	s.consultContinuity(ctx, task, story, draft)
	return draftResult(task, story, draft, "Story draft created and awaiting human confirmation.")
}

func (s *Service) revise(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.StoryID) == "" {
		return needsInput(task, "story_id is required to revise a story")
	}
	if strings.TrimSpace(task.EditInstruction) == "" {
		return needsInput(task, "edit_instruction is required to revise a story")
	}
	story, err := s.store.GetStory(ctx, task.UserID, task.StoryID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get story: %v", err))
	}
	episode, err := s.store.GetEpisode(ctx, task.UserID, story.EpisodeID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get episode: %v", err))
	}
	if task.EpisodeNumber <= 0 {
		task.EpisodeNumber = episode.EpisodeNumber
	}
	series, err := s.store.GetSeries(ctx, task.UserID, first(task.SeriesID, episode.SeriesID))
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get series: %v", err))
	}
	task.SeriesID = series.ID
	seriesPurpose := first(task.SeriesPurpose, series.Purpose)
	if strings.TrimSpace(seriesPurpose) == "" {
		return needsInput(task, "series_purpose is required")
	}

	requestID, err := s.store.CreateStoryEditRequest(ctx, task.UserID, story.ID, task.EditInstruction)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("record edit request: %v", err))
	}

	current := s.loadDraft(ctx, task.UserID, story)
	reference, err := s.buildReference(ctx, task, series, episode)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}
	draft, err := s.writer.Revise(ctx, entity.WriteInput{
		Series:          series,
		Episode:         episode,
		EpisodeIdea:     first(task.EpisodeIdea, episode.Idea),
		SeriesPurpose:   seriesPurpose,
		Tone:            first(task.Tone, series.Tone),
		TargetAudience:  first(task.TargetAudience, series.TargetAudience),
		Language:        first(task.Language, series.Language),
		DurationTarget:  task.DurationTarget,
		Constraints:     task.Constraints,
		Reference:       reference,
		Current:         current,
		EditInstruction: task.EditInstruction,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("revise story: %v", err))
	}

	newStory, err := s.store.CreateStoryDraft(ctx, task.UserID, episode.ID, draft.Story, draft.Summary, entity.StatusPendingConfirmation)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("create revised draft: %v", err))
	}
	if err := s.persistTitles(ctx, task.UserID, newStory.ID, draft); err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}
	if err := s.linkCharacters(ctx, task, newStory.ID, reference.Characters, draft.CharactersUsed); err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, err.Error())
	}
	if requestID != "" {
		if err := s.store.UpdateStoryEditRequestStatus(ctx, task.UserID, requestID, "applied"); err != nil {
			return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("resolve edit request: %v", err))
		}
	}

	s.consultContinuity(ctx, task, newStory, draft)
	return draftResult(task, newStory, draft, "Story revision created as a new draft awaiting human confirmation.")
}

func (s *Service) get(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.StoryID) == "" {
		return needsInput(task, "story_id is required to get a story")
	}
	story, err := s.store.GetStory(ctx, task.UserID, task.StoryID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get story: %v", err))
	}
	episode, err := s.store.GetEpisode(ctx, task.UserID, story.EpisodeID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get episode: %v", err))
	}
	task.EpisodeNumber = episode.EpisodeNumber
	task.SeriesID = episode.SeriesID
	draft := s.loadDraft(ctx, task.UserID, story)
	status := entity.StatusAwaitingConfirmation
	if story.Status == entity.StatusApproved {
		status = entity.StatusApproved
	}
	result := draftResult(task, story, draft, "")
	result.Status = status
	return result
}

func (s *Service) persist(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.StoryID) == "" {
		return needsInput(task, "story_id is required to approve a story")
	}
	story, err := s.store.GetStory(ctx, task.UserID, task.StoryID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get story: %v", err))
	}
	episode, err := s.store.GetEpisode(ctx, task.UserID, story.EpisodeID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("get episode: %v", err))
	}
	task.EpisodeNumber = episode.EpisodeNumber
	task.SeriesID = episode.SeriesID
	if story.Status != entity.StatusApproved {
		story, err = s.store.SetStoryStatus(ctx, task.UserID, story.ID, entity.StatusApproved)
		if err != nil {
			return errorResult(task.UserID, task.SeriesID, task.EpisodeNumber, fmt.Sprintf("approve story: %v", err))
		}
	}
	draft := s.loadDraft(ctx, task.UserID, story)
	s.consult(ctx, task, entity.AgentContinuity, "canon_updated", map[string]any{
		"series_id":     task.SeriesID,
		"story_id":      story.ID,
		"story_version": story.Version,
		"status":        entity.StatusApproved,
		"summary":       story.Summary,
	})
	result := draftResult(task, story, draft, "")
	result.Status = entity.StatusApproved
	return result
}

func (s *Service) resolveEpisode(ctx context.Context, task entity.Task) (entity.Episode, error) {
	episodes, err := s.store.ListEpisodes(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return entity.Episode{}, fmt.Errorf("list episodes: %w", err)
	}
	for _, episode := range episodes {
		if episode.EpisodeNumber == task.EpisodeNumber {
			return episode, nil
		}
	}
	return entity.Episode{}, fmt.Errorf("%w: episode %d not found", entity.ErrNotFound, task.EpisodeNumber)
}

func (s *Service) buildReference(ctx context.Context, task entity.Task, series entity.Series, episode entity.Episode) (entity.Reference, error) {
	reference := entity.Reference{
		PreviousEpisodeSummary: task.PreviousEpisodeSummary,
		WorldFacts:             task.WorldFacts,
	}
	characters, err := s.resolveCharacters(ctx, task)
	if err != nil {
		return entity.Reference{}, err
	}
	reference.Characters = characters
	if len(reference.WorldFacts) == 0 {
		notes, err := s.store.ListContinuityNotes(ctx, task.UserID, series.ID)
		if err != nil {
			return entity.Reference{}, fmt.Errorf("list continuity notes: %w", err)
		}
		reference.ContinuityNotes = notes
	}
	if reference.PreviousEpisodeSummary == "" {
		summary, err := s.previousEpisodeSummary(ctx, task.UserID, series.ID, episode.EpisodeNumber)
		if err != nil {
			return entity.Reference{}, err
		}
		reference.PreviousEpisodeSummary = summary
	}
	s.consultContinuityContext(ctx, task, &reference)
	return reference, nil
}

func (s *Service) resolveCharacters(ctx context.Context, task entity.Task) ([]entity.Character, error) {
	characters := make([]entity.Character, 0, len(task.Characters))
	seen := map[string]bool{}
	for _, character := range task.Characters {
		if character.ID != "" && !seen[character.ID] {
			loaded, err := s.store.GetCharacter(ctx, task.UserID, character.ID)
			if err == nil {
				if character.Name != "" {
					loaded.Name = character.Name
				}
				if character.Role != "" {
					loaded.Role = character.Role
				}
				if character.Description != "" {
					loaded.Description = character.Description
				}
				if len(character.Profile) > 0 {
					loaded.Profile = character.Profile
				}
				character = loaded
			}
		}
		key := character.ID
		if key == "" {
			key = strings.ToLower(character.Name)
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		characters = append(characters, character)
	}
	return characters, nil
}

func (s *Service) previousEpisodeSummary(ctx context.Context, userID, seriesID string, episodeNumber int) (string, error) {
	episodes, err := s.store.ListEpisodes(ctx, userID, seriesID)
	if err != nil {
		return "", fmt.Errorf("list episodes: %w", err)
	}
	var previous *entity.Episode
	for i := range episodes {
		ep := episodes[i]
		if ep.EpisodeNumber >= episodeNumber {
			continue
		}
		if previous == nil || ep.EpisodeNumber > previous.EpisodeNumber {
			previous = &ep
		}
	}
	if previous == nil {
		return "", nil
	}
	versions, err := s.store.ListStoryVersions(ctx, userID, previous.ID)
	if err != nil {
		return "", fmt.Errorf("list previous story versions: %w", err)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].Version > versions[j].Version })
	for _, story := range versions {
		if story.Status == entity.StatusApproved && strings.TrimSpace(story.Summary) != "" {
			return story.Summary, nil
		}
	}
	for _, story := range versions {
		if strings.TrimSpace(story.Summary) != "" {
			return story.Summary, nil
		}
	}
	return "", nil
}

func (s *Service) persistTitles(ctx context.Context, userID, storyID string, draft entity.Draft) error {
	primary, err := s.store.CreateTitle(ctx, userID, storyID, draft.Title, true)
	if err != nil {
		return fmt.Errorf("create primary title: %w", err)
	}
	if primary.ID != "" {
		if err := s.store.SetPrimaryTitle(ctx, userID, storyID, primary.ID); err != nil {
			return fmt.Errorf("set primary title: %w", err)
		}
	}
	seen := map[string]bool{strings.ToLower(strings.TrimSpace(draft.Title)): true}
	for _, title := range draft.TitleAlternatives {
		normalized := strings.ToLower(strings.TrimSpace(title))
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		if _, err := s.store.CreateTitle(ctx, userID, storyID, title, false); err != nil {
			return fmt.Errorf("create title alternative: %w", err)
		}
	}
	return nil
}

func (s *Service) linkCharacters(ctx context.Context, task entity.Task, storyID string, characters []entity.Character, used []string) error {
	ids := map[string]bool{}
	for _, character := range characters {
		if character.ID != "" {
			ids[character.ID] = true
		}
	}
	for _, name := range used {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		for _, character := range characters {
			if strings.EqualFold(character.Name, name) && character.ID != "" {
				ids[character.ID] = true
			}
		}
	}
	for id := range ids {
		if err := s.store.LinkStoryCharacter(ctx, task.UserID, storyID, id); err != nil {
			return fmt.Errorf("link character %s: %w", id, err)
		}
	}
	return nil
}

func (s *Service) loadDraft(ctx context.Context, userID string, story entity.Story) entity.Draft {
	draft := entity.Draft{Story: story.Content, Summary: story.Summary}
	titles, err := s.store.ListTitles(ctx, userID, story.ID)
	if err == nil {
		for _, title := range titles {
			if title.IsPrimary && draft.Title == "" {
				draft.Title = title.Title
				continue
			}
			draft.TitleAlternatives = append(draft.TitleAlternatives, title.Title)
		}
		if draft.Title == "" && len(draft.TitleAlternatives) > 0 {
			draft.Title = draft.TitleAlternatives[0]
			draft.TitleAlternatives = draft.TitleAlternatives[1:]
		}
	}
	characters, err := s.store.ListStoryCharacters(ctx, userID, story.ID)
	if err == nil {
		for _, character := range characters {
			if strings.TrimSpace(character.Name) != "" {
				draft.CharactersUsed = append(draft.CharactersUsed, character.Name)
			}
		}
	}
	return draft
}

func (s *Service) consultContinuityContext(ctx context.Context, task entity.Task, reference *entity.Reference) {
	if s.consultant == nil {
		return
	}
	_, _ = s.consultant.Consult(ctx, task.UserID, entity.AgentContinuity, "get_context", map[string]any{
		"series_id":      task.SeriesID,
		"episode_number": task.EpisodeNumber,
		"episode_idea":   task.EpisodeIdea,
	})
}

func (s *Service) consultContinuity(ctx context.Context, task entity.Task, story entity.Story, draft entity.Draft) {
	s.consult(ctx, task, entity.AgentContinuity, "validate_story", map[string]any{
		"series_id":      task.SeriesID,
		"story_id":       story.ID,
		"story_version":  story.Version,
		"episode_number": task.EpisodeNumber,
		"title":          draft.Title,
		"summary":        draft.Summary,
	})
}

func (s *Service) consult(ctx context.Context, task entity.Task, agent, name string, fields map[string]any) {
	if s.consultant == nil {
		return
	}
	_, _ = s.consultant.Consult(ctx, task.UserID, agent, name, fields)
}

func draftResult(task entity.Task, story entity.Story, draft entity.Draft, message string) entity.Result {
	return entity.Result{
		UserID:            task.UserID,
		SeriesID:          task.SeriesID,
		EpisodeNumber:     task.EpisodeNumber,
		StoryID:           story.ID,
		StoryVersion:      story.Version,
		Title:             draft.Title,
		TitleAlternatives: draft.TitleAlternatives,
		Story:             draft.Story,
		Summary:           draft.Summary,
		CharactersUsed:    draft.CharactersUsed,
		Status:            entity.StatusAwaitingConfirmation,
		Message:           message,
	}
}

func errorResult(userID, seriesID string, episodeNumber int, message string) entity.Result {
	return entity.Result{UserID: userID, SeriesID: seriesID, EpisodeNumber: episodeNumber, Status: entity.StatusError, Error: message}
}

func needsInput(task entity.Task, message string) entity.Result {
	return entity.Result{UserID: task.UserID, SeriesID: task.SeriesID, EpisodeNumber: task.EpisodeNumber, Status: entity.StatusNeedsInput, Message: message}
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
