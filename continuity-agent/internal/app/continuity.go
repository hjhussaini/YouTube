// Package app implements continuity-agent task handling.
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/continuity-agent/internal/domain/usecase"
)

// Service handles continuity tasks through domain ports.
type Service struct {
	store      usecase.ContinuityStore
	analyzer   usecase.Analyzer
	consultant usecase.Consultant
}

// New creates a Service.
func New(store usecase.ContinuityStore, analyzer usecase.Analyzer, consultant usecase.Consultant) *Service {
	return &Service{store: store, analyzer: analyzer, consultant: consultant}
}

// Handle processes one A2A task and always returns a structured result.
func (s *Service) Handle(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.UserID) == "" {
		return errorResult("", "", task.Name, "user_id is required")
	}
	if strings.TrimSpace(task.SeriesID) == "" {
		return errorResult(task.UserID, "", task.Name, "series_id is required")
	}
	switch strings.ToLower(strings.TrimSpace(task.Name)) {
	case entity.TaskValidateStory, entity.TaskValidateCharacter, entity.TaskValidateIdea:
		return s.validate(ctx, task)
	case entity.TaskRecordCanon:
		return s.recordCanon(ctx, task)
	case entity.TaskGetContext:
		return s.getContext(ctx, task)
	case entity.TaskResolveConflict:
		return s.resolveConflict(ctx, task)
	case entity.TaskReviseCanon:
		return s.reviseCanon(ctx, task)
	default:
		return errorResult(task.UserID, task.SeriesID, task.Name, "unsupported task: "+task.Name)
	}
}

func (s *Service) validate(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.TargetType) == "" {
		task.TargetType = inferTargetType(task.Name)
	}
	targetID := strings.TrimSpace(task.TargetID)
	if targetID == "" {
		targetID = first(task.StoryID, task.CharacterVersionID)
	}
	if targetID == "" {
		return needsInput(task, "target_id is required for validation")
	}
	task.TargetID = targetID

	series, err := s.store.GetSeries(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("load series: %v", err))
	}
	canon, err := s.store.ListActiveCanonFacts(ctx, task.UserID, task.SeriesID, task.EpisodeNumber)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list canon facts: %v", err))
	}
	timeline, err := s.store.ListTimelineEvents(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list timeline: %v", err))
	}
	notes, err := s.store.ListContinuityNotes(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list continuity notes: %v", err))
	}
	charStates, err := s.loadCharacterStates(ctx, task)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, err.Error())
	}

	report, err := s.analyzer.Validate(ctx, entity.ValidationInput{
		Series: series, TargetType: task.TargetType, TargetID: task.TargetID, EpisodeNumber: task.EpisodeNumber,
		Content: task.Content, CanonFacts: canon, Timeline: timeline, CharacterStates: charStates,
		ContinuityNotes: noteStrings(notes), PreviousSummary: task.PreviousEpisodeSummary, Constraints: task.Constraints,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("validate continuity: %v", err))
	}

	check, err := s.store.CreateContinuityCheck(ctx, task.UserID, task.SeriesID, map[string]any{
		"target_type": task.TargetType, "target_id": task.TargetID, "result": report.Result, "summary": report.Summary,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("create continuity check: %v", err))
	}
	checkID := stringField(check, "id")

	conflicts := make([]entity.Conflict, 0, len(report.Conflicts))
	for _, finding := range report.Conflicts {
		row, err := s.store.CreateContinuityConflict(ctx, task.UserID, checkID, map[string]any{
			"canon_fact_id": finding.CanonFactID, "description": finding.Description, "severity": finding.Severity,
			"suggested_resolution": finding.SuggestedResolution, "owning_agent": finding.OwningAgent,
		})
		if err != nil {
			return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("create continuity conflict: %v", err))
		}
		finding.ConflictID = stringField(row, "id")
		finding.Status = stringField(row, "status")
		conflicts = append(conflicts, finding)
	}

	return entity.Result{
		UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name, CheckID: checkID,
		Result: report.Result, Conflicts: conflicts, Status: entity.StatusCompleted, Message: report.Summary,
	}
}

func (s *Service) recordCanon(ctx context.Context, task entity.Task) entity.Result {
	targetType := strings.TrimSpace(task.TargetType)
	targetID := first(task.TargetID, task.StoryID, task.CharacterVersionID)
	if targetID == "" {
		return needsInput(task, "target_id is required for record_canon")
	}
	if targetType == "" {
		if task.StoryID != "" {
			targetType = entity.TargetStory
		} else {
			targetType = entity.TargetCharacterVersion
		}
	}

	content := task.Content
	var err error
	switch targetType {
	case entity.TargetStory:
		if len(content) == 0 {
			content, err = s.store.GetApprovedStory(ctx, task.UserID, targetID)
			if err != nil {
				return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("load approved story: %v", err))
			}
		}
	case entity.TargetCharacterVersion:
		if len(content) == 0 {
			content, err = s.store.GetApprovedCharacterVersion(ctx, task.UserID, targetID)
			if err != nil {
				return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("load approved character version: %v", err))
			}
		}
	default:
		return needsInput(task, "target_type must be story or character_version for record_canon")
	}

	series, err := s.store.GetSeries(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("load series: %v", err))
	}
	canon, err := s.store.ListActiveCanonFacts(ctx, task.UserID, task.SeriesID, task.EpisodeNumber)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list canon facts: %v", err))
	}

	updates, err := s.analyzer.ExtractCanon(ctx, entity.CanonInput{
		Series: series, TargetType: targetType, TargetID: targetID, EpisodeNumber: task.EpisodeNumber, Content: content, CanonFacts: canon,
	})
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("extract canon: %v", err))
	}

	proposals := make([]entity.CanonUpdate, 0, len(updates))
	for _, update := range updates {
		fields := map[string]any{
			"category": update.Category, "subject": update.Subject, "fact": update.Fact, "status": entity.StatusPendingConfirmation,
		}
		if targetType == entity.TargetStory {
			fields["established_in_story"] = targetID
		}
		if targetType == entity.TargetCharacterVersion {
			fields["established_in_char_version"] = targetID
		}
		if task.EpisodeNumber > 0 {
			fields["valid_from_episode"] = task.EpisodeNumber
		}
		row, err := s.store.CreateCanonFact(ctx, task.UserID, task.SeriesID, fields)
		if err != nil {
			return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("create canon fact proposal: %v", err))
		}
		update.CanonFactID = stringField(row, "id")
		update.Status = entity.StatusPendingConfirmation
		proposals = append(proposals, update)
	}

	return entity.Result{
		UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name,
		CanonUpdates: proposals, Status: entity.StatusAwaitingConfirmation,
		Message: "Canon proposals created and awaiting human confirmation.",
	}
}

func (s *Service) getContext(ctx context.Context, task entity.Task) entity.Result {
	canon, err := s.store.ListActiveCanonFacts(ctx, task.UserID, task.SeriesID, task.EpisodeNumber)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list canon facts: %v", err))
	}
	timeline, err := s.store.ListTimelineEvents(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list timeline: %v", err))
	}
	notes, err := s.store.ListContinuityNotes(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list continuity notes: %v", err))
	}
	conflicts, err := s.store.ListContinuityConflicts(ctx, task.UserID, task.SeriesID, "open")
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("list conflicts: %v", err))
	}
	charStates, err := s.loadCharacterStates(ctx, task)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, err.Error())
	}
	context := map[string]any{
		"series_id":        task.SeriesID,
		"canon_summary":    canon,
		"character_states": charStates,
		"timeline":         timeline,
		"open_conflicts":   conflicts,
		"continuity_notes": noteStrings(notes),
	}
	return entity.Result{UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name, Context: context, Status: entity.StatusCompleted}
}

func (s *Service) resolveConflict(ctx context.Context, task entity.Task) entity.Result {
	if strings.TrimSpace(task.ConflictID) == "" {
		return needsInput(task, "conflict_id is required")
	}
	if strings.TrimSpace(task.ResolutionInstruction) == "" {
		return needsInput(task, "resolution_instruction is required")
	}
	severity := strings.ToLower(strings.TrimSpace(stringField(task.Fields, "severity")))
	status := "resolved"
	if strings.Contains(strings.ToLower(task.ResolutionInstruction), "waive") {
		status = "waived"
	}
	if severity == entity.SeverityBlocking && status == "waived" && !boolField(task.Fields, "human_approved") {
		return entity.Result{
			UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name,
			Status: entity.StatusAwaitingConfirmation,
			Message: "Blocking conflicts cannot be waived without explicit human approval.",
			CanonUpdates: []entity.CanonUpdate{{Status: entity.StatusPendingConfirmation, Fact: task.ResolutionInstruction, Subject: task.ConflictID, Category: "world"}},
		}
	}
	row, err := s.store.ResolveContinuityConflict(ctx, task.UserID, task.ConflictID, status, task.ResolutionInstruction)
	if err != nil {
		return errorResult(task.UserID, task.SeriesID, task.Name, fmt.Sprintf("resolve conflict: %v", err))
	}
	return entity.Result{UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name, Status: entity.StatusCompleted, Message: "Conflict " + stringField(row, "status") + "."}
}

func (s *Service) reviseCanon(ctx context.Context, task entity.Task) entity.Result {
	// Canon revisions are treated as new proposals; never mutate approved facts in place.
	task.Name = entity.TaskRecordCanon
	result := s.recordCanon(ctx, task)
	result.Task = entity.TaskReviseCanon
	return result
}

func (s *Service) loadCharacterStates(ctx context.Context, task entity.Task) ([]map[string]any, error) {
	links, err := s.store.ListSeriesCharacters(ctx, task.UserID, task.SeriesID)
	if err != nil {
		return nil, fmt.Errorf("list series characters: %w", err)
	}
	states := make([]map[string]any, 0, len(links))
	for _, link := range links {
		versionID := stringField(link, "active_version_id", "character_version_id")
		if versionID == "" {
			states = append(states, link)
			continue
		}
		version, err := s.store.GetApprovedCharacterVersion(ctx, task.UserID, versionID)
		if err != nil {
			continue
		}
		attrs, _ := s.store.ListCharacterAttributes(ctx, task.UserID, versionID)
		acc, _ := s.store.ListCharacterAccessories(ctx, task.UserID, versionID)
		state := map[string]any{"character": link, "version": version, "attributes": attrs, "accessories": acc}
		states = append(states, state)
	}
	return states, nil
}

func inferTargetType(task string) string {
	switch task {
	case entity.TaskValidateStory:
		return entity.TargetStory
	case entity.TaskValidateCharacter:
		return entity.TargetCharacterVersion
	case entity.TaskValidateIdea:
		return entity.TargetEpisodeIdea
	default:
		return ""
	}
}

func noteStrings(rows []map[string]any) []string {
	notes := make([]string, 0, len(rows))
	for _, row := range rows {
		if note := stringField(row, "note"); note != "" {
			notes = append(notes, note)
		}
	}
	return notes
}

func stringField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func boolField(fields map[string]any, key string) bool {
	value, _ := fields[key].(bool)
	return value
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func errorResult(userID, seriesID, task, message string) entity.Result {
	return entity.Result{UserID: userID, SeriesID: seriesID, Task: task, Status: entity.StatusError, Error: message}
}

func needsInput(task entity.Task, message string) entity.Result {
	return entity.Result{UserID: task.UserID, SeriesID: task.SeriesID, Task: task.Name, Status: entity.StatusNeedsInput, Message: message}
}
