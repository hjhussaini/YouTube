package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
)

func (c *Coordinator) advance(ctx context.Context, userID string, runID string) (entity.Response, error) {
	for step := 0; step < maxAdvanceSteps; step++ {
		run, err := c.runs.GetRun(ctx, userID, runID)
		if err != nil {
			return mapError(userID, err, "advance", "The workflow run could not be read."), nil
		}
		if run.UserID != userID {
			return entity.ErrorResponse(userID, "not_found", "The workflow run could not be found."), nil
		}
		if terminalRun(run.Status) {
			return c.snapshot(ctx, run, responseStatus(run.Status), runMessage(run.Status)), nil
		}
		tasks, err := c.runs.ListTasks(ctx, userID, run.ID)
		if err != nil {
			return mapError(userID, err, "advance", "The workflow tasks could not be read."), nil
		}
		approvals, err := c.runs.ListApprovals(ctx, userID, run.ID)
		if err != nil {
			return mapError(userID, err, "advance", "The workflow approvals could not be read."), nil
		}
		artifacts := collectArtifacts(tasks, approvals)
		conflicts := collectConflicts(tasks, approvals)
		changed, err := c.cancelStaleTasks(ctx, userID, run.ID, tasks, conflicts)
		if err != nil {
			return mapError(userID, err, "advance", "Stale tasks could not be cancelled."), nil
		}
		if changed {
			continue
		}
		task := readyTask(tasks, conflicts)
		if task == nil {
			return c.finish(ctx, run, tasks, artifacts, conflicts)
		}
		if err := c.runs.UpdateRunStatus(ctx, userID, run.ID, entity.RunInProgress); err != nil {
			return mapError(userID, err, "advance", "The workflow status could not be updated."), nil
		}
		resp, stop := c.execute(ctx, run, *task, tasks)
		if stop {
			return resp, nil
		}
	}
	return entity.ErrorResponse(userID, "progress_limit", "The workflow exceeded the maximum number of steps."), nil
}

func (c *Coordinator) execute(ctx context.Context, run entity.Run, task entity.Task, tasks []entity.Task) (entity.Response, bool) {
	task.Status = entity.TaskDispatched
	task.Attempts++
	if err := c.runs.UpdateTask(ctx, run.UserID, task); err != nil {
		return mapError(run.UserID, err, "dispatch", "The task could not be recorded."), true
	}
	if c.logger != nil {
		c.logger.Info("dispatch_task", "run_id", run.ID, "task", task.Name, "agent", task.Agent, "attempt", task.Attempts)
	}

	result, err := c.agents.Dispatch(ctx, task)
	if err != nil {
		return c.taskFailure(ctx, run, task, err)
	}
	switch strings.ToLower(strings.TrimSpace(result.String("status"))) {
	case "error":
		cause := result.String("error")
		if cause == "" {
			cause = result.String("message")
		}
		if cause == "" {
			cause = "the agent reported an error"
		}
		return c.taskFailure(ctx, run, task, fmt.Errorf("%w: %s", entity.ErrUnavailable, cause))
	case "needs_input":
		task.Status = entity.TaskPending
		if err := c.runs.UpdateTask(ctx, run.UserID, task); err != nil {
			return mapError(run.UserID, err, "dispatch", "The task could not be recorded."), true
		}
		question := result.String("message")
		if question == "" {
			question = "The agent needs more information before it can continue."
		}
		return entity.NeedsInput(run.UserID, []string{question}), true
	}

	task.Result = result.Fields
	task.Status = entity.TaskCompleted
	if err := c.runs.UpdateTask(ctx, run.UserID, task); err != nil {
		return mapError(run.UserID, err, "dispatch", "The task result could not be recorded."), true
	}

	switch task.Name {
	case entity.TaskValidateStory, entity.TaskValidateCharacter:
		verdict := strings.ToLower(strings.TrimSpace(result.String("result")))
		if verdict == "" {
			verdict = strings.ToLower(strings.TrimSpace(result.String("status")))
		}
		switch verdict {
		case entity.ResultPass, "completed", "approved", "ok":
		case entity.ResultConflictsFound:
			if err := c.routeConflicts(ctx, run, task, result, appendCopy(tasks, task)); err != nil {
				return c.taskFailure(ctx, run, task, err)
			}
		default:
			return c.taskFailure(ctx, run, task, fmt.Errorf("%w: unexpected validation result", entity.ErrInvalidRequest))
		}
	case entity.TaskReviseStory, entity.TaskReviseCharacter:
		if err := c.createValidationForRevision(ctx, run, task, appendCopy(tasks, task)); err != nil {
			return mapError(run.UserID, err, "revision", "The revision could not be validated."), true
		}
	case entity.TaskPersistFinal:
		if err := c.createFollowUps(ctx, run, task, tasks); err != nil {
			return mapError(run.UserID, err, "persist", "The approved draft could not be finalized."), true
		}
	}
	return entity.Response{}, false
}

func (c *Coordinator) taskFailure(ctx context.Context, run entity.Run, task entity.Task, cause error) (entity.Response, bool) {
	if errors.Is(cause, entity.ErrUnavailable) && idempotentTask(task.Name) && task.Attempts < maxTaskAttempts {
		task.Status = entity.TaskPending
		if err := c.runs.UpdateTask(ctx, run.UserID, task); err != nil {
			return mapError(run.UserID, err, "retry", "The task could not be queued for retry."), true
		}
		return entity.Response{}, false
	}
	if errors.Is(cause, entity.ErrInvalidRequest) || errors.Is(cause, entity.ErrConflict) {
		task.Status = entity.TaskFailed
	} else {
		task.Status = entity.TaskBlocked
	}
	if err := c.runs.UpdateTask(ctx, run.UserID, task); err != nil {
		return mapError(run.UserID, err, "dispatch", "The failed task could not be recorded."), true
	}
	if err := c.runs.UpdateRunStatus(ctx, run.UserID, run.ID, entity.RunBlocked); err != nil {
		return mapError(run.UserID, err, "dispatch", "The workflow status could not be updated."), true
	}
	message := fmt.Sprintf("The %s step could not be completed. %s", task.Name, cause.Error())
	return entity.ErrorResponse(run.UserID, codeForError(cause), message), true
}

func (c *Coordinator) finish(ctx context.Context, run entity.Run, tasks []entity.Task, artifacts []entity.Artifact, conflicts []entity.Conflict) (entity.Response, error) {
	if hasUnhealthyTask(tasks) {
		if err := c.runs.UpdateRunStatus(ctx, run.UserID, run.ID, entity.RunBlocked); err != nil {
			return mapError(run.UserID, err, "finish", "The workflow status could not be updated."), nil
		}
		return responseFor(run, tasks, artifacts, conflicts, entity.StatusError, "The workflow stopped because a task is blocked or failed."), nil
	}
	if pending := pendingArtifact(artifacts); pending != nil {
		if err := c.runs.UpdateRunStatus(ctx, run.UserID, run.ID, entity.RunAwaitingConfirmation); err != nil {
			return mapError(run.UserID, err, "confirmation", "The workflow status could not be updated."), nil
		}
		message := "Review the draft before approval."
		if hasOpenConflict(conflicts) {
			message = "Review the draft and the listed continuity findings before approval."
		}
		return responseFor(run, tasks, artifacts, conflicts, entity.StatusAwaitingConfirmation, message), nil
	}
	if allTasksDone(tasks) {
		if err := c.runs.UpdateRunStatus(ctx, run.UserID, run.ID, entity.RunCompleted); err != nil {
			return mapError(run.UserID, err, "finish", "The workflow status could not be updated."), nil
		}
		return responseFor(run, tasks, artifacts, conflicts, entity.StatusCompleted, "The workflow is complete."), nil
	}
	return responseFor(run, tasks, artifacts, conflicts, entity.StatusInProgress, "The workflow is still in progress."), nil
}

func (c *Coordinator) applyDecision(ctx context.Context, userID string, run entity.Run, payload map[string]any) error {
	decision := strings.ToLower(strings.TrimSpace(stringField(payload, "decision")))
	switch decision {
	case entity.DecisionApprove, entity.DecisionEdit, entity.DecisionReject:
	default:
		return fmt.Errorf("%w: unsupported decision", entity.ErrInvalidRequest)
	}
	tasks, err := c.runs.ListTasks(ctx, userID, run.ID)
	if err != nil {
		return err
	}
	approvals, err := c.runs.ListApprovals(ctx, userID, run.ID)
	if err != nil {
		return err
	}
	artifacts := collectArtifacts(tasks, approvals)
	conflicts := collectConflicts(tasks, approvals)

	targetType := normalizeTargetType(stringField(payload, "target_type"))
	targetID := stringField(payload, "target_id")
	artifact := findArtifact(artifacts, targetType, targetID)
	conflict := findConflict(conflicts, targetID)
	if targetType == entity.TargetConflictWaiver && conflict == nil {
		return fmt.Errorf("%w: the continuity finding could not be found", entity.ErrNotFound)
	}
	if artifact == nil && conflict == nil {
		pending := pendingArtifact(artifacts)
		if pending == nil {
			return fmt.Errorf("%w: no draft is awaiting confirmation", entity.ErrInvalidRequest)
		}
		artifact = pending
		targetType, targetID = artifact.Type, artifact.ID
	}
	if artifact != nil && artifact.Status != entity.StatusPendingConfirmation {
		return fmt.Errorf("%w: the artifact is not awaiting confirmation", entity.ErrInvalidRequest)
	}
	if decision == entity.DecisionEdit && artifact == nil {
		return fmt.Errorf("%w: an edit requires an artifact", entity.ErrInvalidRequest)
	}
	if decision == entity.DecisionApprove && conflict == nil && blockingConflict(conflicts, artifact.ID) {
		return fmt.Errorf("%w: resolve or waive blocking conflicts before approval", entity.ErrConflict)
	}

	if err := c.runs.CreateApproval(ctx, userID, run.ID, entity.Approval{
		TargetType:  targetType,
		TargetID:    targetID,
		Decision:    decision,
		Instruction: stringField(payload, "edit_instruction", "instruction"),
		DecidedBy:   userID,
	}); err != nil {
		return err
	}
	if conflict != nil {
		return nil
	}

	if decision == entity.DecisionReject {
		if err := c.runs.UpdateRunStatus(ctx, userID, run.ID, entity.RunCancelled); err != nil {
			return err
		}
		for i := range tasks {
			if tasks[i].Terminal() {
				continue
			}
			tasks[i].Status = entity.TaskCancelled
			if err := c.runs.UpdateTask(ctx, userID, tasks[i]); err != nil {
				return err
			}
		}
		return nil
	}
	last, err := c.lastTask(ctx, userID, run.ID)
	if err != nil {
		return err
	}
	agent := agentForTarget(artifact.Type)
	if agent == "" {
		return fmt.Errorf("%w: unsupported artifact type", entity.ErrInvalidRequest)
	}

	switch decision {
	case entity.DecisionApprove:
		_, err = c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     agent,
			Name:      entity.TaskPersistFinal,
			Status:    entity.TaskPending,
			DependsOn: last.ID,
			Payload: map[string]any{
				"user_id":        userID,
				"series_id":      run.SeriesID,
				"task":           entity.TaskPersistFinal,
				"target_type":    artifact.Type,
				"target_id":      artifact.ID,
				"target_version": artifact.Version,
				"decided_by":     userID,
			},
		})
		return err
	case entity.DecisionEdit:
		instruction := stringField(payload, "edit_instruction", "instruction")
		if instruction == "" {
			return fmt.Errorf("%w: an edit_instruction is required", entity.ErrInvalidRequest)
		}
		revision := revisionTask(agent)
		if revision == "" {
			return fmt.Errorf("%w: the artifact cannot be revised", entity.ErrInvalidRequest)
		}
		payloadFields := map[string]any{
			"user_id":          userID,
			"series_id":        run.SeriesID,
			"task":             revision,
			"target_type":      artifact.Type,
			"target_id":        artifact.ID,
			"target_version":   artifact.Version,
			"edit_instruction": instruction,
			"episode_number":   run.EpisodeNumber,
		}
		if source := findSourceTask(tasks, artifact.ID, agent); source != nil {
			copyRevisionFields(payloadFields, source.Payload)
		}
		_, err = c.runs.CreateTask(ctx, userID, entity.Task{
			RunID:     run.ID,
			Agent:     agent,
			Name:      revision,
			Status:    entity.TaskPending,
			DependsOn: last.ID,
			Payload:   payloadFields,
		})
		return err
	}
	return nil
}

func (c *Coordinator) routeConflicts(ctx context.Context, run entity.Run, validation entity.Task, result entity.AgentResult, tasks []entity.Task) error {
	conflicts := decodeConflicts(result)
	if len(conflicts) == 0 {
		return fmt.Errorf("%w: validation returned no findings", entity.ErrInvalidRequest)
	}
	for _, conflict := range conflicts {
		if !conflict.Open() {
			continue
		}
		revision := revisionTask(conflict.OwningAgent)
		if revision == "" || fixPending(tasks, conflict.ID) {
			continue
		}
		payload := map[string]any{
			"user_id":          run.UserID,
			"series_id":        run.SeriesID,
			"task":             revision,
			"conflict_id":      conflict.ID,
			"target_id":        conflict.TargetID,
			"edit_instruction": conflict.SuggestedResolution,
			"description":      conflict.Description,
			"severity":         conflict.Severity,
			"episode_number":   run.EpisodeNumber,
		}
		if source := findSourceTask(tasks, conflict.TargetID, conflict.OwningAgent); source != nil {
			copyRevisionFields(payload, source.Payload)
		}
		if _, err := c.runs.CreateTask(ctx, run.UserID, entity.Task{
			RunID:     run.ID,
			Agent:     conflict.OwningAgent,
			Name:      revision,
			Status:    entity.TaskPending,
			DependsOn: validation.ID,
			Payload:   payload,
		}); err != nil {
			return err
		}
	}
	rounds := 0
	for _, task := range tasks {
		if task.Name == validation.Name {
			rounds++
		}
	}
	if rounds >= maxValidationRounds {
		return fmt.Errorf("%w: %d validation rounds reached", entity.ErrConflict, rounds)
	}
	return nil
}

func (c *Coordinator) createValidationForRevision(ctx context.Context, run entity.Run, revision entity.Task, tasks []entity.Task) error {
	targetType := normalizeTargetType(stringField(revision.Payload, "target_type"))
	targetID := stringField(revision.Payload, "target_id")
	if targetID == "" {
		targetID = stringField(revision.Result, "character_id", "story_id")
	}
	name := ""
	switch revision.Agent {
	case entity.AgentCharacter:
		name, targetType = entity.TaskValidateCharacter, entity.TargetCharacterVersion
	case entity.AgentStory:
		name, targetType = entity.TaskValidateStory, entity.TargetStory
	default:
		return fmt.Errorf("%w: unsupported revision agent", entity.ErrInvalidRequest)
	}
	if targetID == "" {
		return fmt.Errorf("%w: the revision has no target", entity.ErrInvalidRequest)
	}
	if validationPending(tasks, name, targetID) {
		return nil
	}
	payload := map[string]any{
		"user_id":        run.UserID,
		"series_id":      run.SeriesID,
		"task":           name,
		"target_type":    targetType,
		"target_id":      targetID,
		"episode_number": run.EpisodeNumber,
	}
	for _, key := range []string{"character_brief", "story", "title", "summary", "profile", "series_purpose", "episode_idea", "previous_episode_summary"} {
		if value, ok := revision.Result[key]; ok {
			payload[key] = value
		}
	}
	_, err := c.runs.CreateTask(ctx, run.UserID, entity.Task{
		RunID:     run.ID,
		Agent:     entity.AgentContinuity,
		Name:      name,
		Status:    entity.TaskPending,
		DependsOn: revision.ID,
		Payload:   payload,
	})
	return err
}

func (c *Coordinator) createFollowUps(ctx context.Context, run entity.Run, persist entity.Task, tasks []entity.Task) error {
	targetType := normalizeTargetType(stringField(persist.Payload, "target_type"))
	targetID := stringField(persist.Payload, "target_id")
	if targetType == "" || targetID == "" {
		return fmt.Errorf("%w: the persist task has no target", entity.ErrInvalidRequest)
	}
	canonPayload := map[string]any{
		"user_id":        run.UserID,
		"series_id":      run.SeriesID,
		"task":           entity.TaskRecordCanon,
		"target_type":    targetType,
		"target_id":      targetID,
		"episode_number": run.EpisodeNumber,
	}
	if targetType == entity.TargetStory {
		canonPayload["story_id"] = targetID
	} else {
		canonPayload["character_version_id"] = targetID
	}
	created, err := c.runs.CreateTask(ctx, run.UserID, entity.Task{
		RunID:     run.ID,
		Agent:     entity.AgentContinuity,
		Name:      entity.TaskRecordCanon,
		Status:    entity.TaskPending,
		DependsOn: persist.ID,
		Payload:   canonPayload,
	})
	if err != nil {
		return err
	}
	if targetType == entity.TargetStory && run.EpisodeID != "" {
		if err := c.content.UpdateEpisodeStatus(ctx, run.UserID, run.EpisodeID, "approved"); err != nil {
			return err
		}
	}
	if targetType == entity.TargetCharacterVersion && run.Goal == entity.GoalProduceEpisode && !hasTask(tasks, entity.TaskGenerateStory) {
		return c.createStoryTasks(ctx, run.UserID, run, created.ID)
	}
	return nil
}

func (c *Coordinator) cancelStaleTasks(ctx context.Context, userID string, runID string, tasks []entity.Task, conflicts []entity.Conflict) (bool, error) {
	changed := false
	for {
		progress := false
		for i := range tasks {
			if tasks[i].Terminal() {
				continue
			}
			cancel := false
			if id := stringField(tasks[i].Payload, "conflict_id"); id != "" {
				if conflict := findConflict(conflicts, id); conflict != nil && !conflict.Open() {
					cancel = true
				}
			}
			for j := range tasks {
				if tasks[j].ID == tasks[i].DependsOn && tasks[j].Status == entity.TaskCancelled {
					cancel = true
				}
			}
			if !cancel {
				continue
			}
			tasks[i].Status = entity.TaskCancelled
			if err := c.runs.UpdateTask(ctx, userID, tasks[i]); err != nil {
				return changed, err
			}
			progress, changed = true, true
		}
		if !progress {
			return changed, nil
		}
	}
}

func readyTask(tasks []entity.Task, conflicts []entity.Conflict) *entity.Task {
	byID := make(map[string]entity.Task, len(tasks))
	for _, task := range tasks {
		byID[task.ID] = task
	}
	for _, task := range orderedTasks(tasks) {
		switch task.Status {
		case entity.TaskPending, entity.TaskDispatched, entity.TaskInProgress:
		default:
			continue
		}
		if id := stringField(task.Payload, "conflict_id"); id != "" {
			if conflict := findConflict(conflicts, id); conflict != nil && !conflict.Open() {
				continue
			}
		}
		if dependency, ok := byID[task.DependsOn]; ok && dependency.Status != entity.TaskCompleted {
			continue
		}
		return &task
	}
	return nil
}

func orderedTasks(tasks []entity.Task) []entity.Task {
	ordered := append([]entity.Task(nil), tasks...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].CreatedAt.Equal(ordered[j].CreatedAt) {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].CreatedAt.Before(ordered[j].CreatedAt)
	})
	return ordered
}

func appendCopy(tasks []entity.Task, task entity.Task) []entity.Task {
	return append(append([]entity.Task(nil), tasks...), task)
}

func terminalRun(status string) bool {
	switch status {
	case entity.RunCompleted, entity.RunFailed, entity.RunCancelled, entity.RunBlocked:
		return true
	default:
		return false
	}
}

func responseStatus(status string) string {
	switch status {
	case entity.RunCancelled:
		return entity.StatusCompleted
	case entity.RunBlocked, entity.RunFailed:
		return entity.StatusError
	default:
		return status
	}
}

func runMessage(status string) string {
	switch status {
	case entity.RunCompleted:
		return "This workflow run is complete."
	case entity.RunCancelled:
		return "This workflow run was stopped."
	default:
		return "This workflow run is blocked and needs attention."
	}
}

func idempotentTask(name string) bool {
	switch name {
	case entity.TaskGetContext, entity.TaskValidateStory, entity.TaskValidateCharacter,
		entity.TaskValidateIdea, entity.TaskRecordCanon, entity.TaskResolveConflict:
		return true
	default:
		return false
	}
}

func codeForError(err error) string {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return "not_found"
	case errors.Is(err, entity.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, entity.ErrInvalidRequest):
		return "invalid_input"
	case errors.Is(err, entity.ErrConflict):
		return "conflict"
	default:
		return "state_error"
	}
}

func mapError(userID string, err error, operation string, message string) entity.Response {
	code := codeForError(err)
	if operation == "snapshot" && errors.Is(err, entity.ErrUnavailable) {
		code = "unavailable"
	}
	return entity.ErrorResponse(userID, code, message)
}

func normalizeTargetType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "character_version", "character", "character_id":
		return entity.TargetCharacterVersion
	case entity.TargetStory, "story_id", "title":
		return entity.TargetStory
	case entity.TargetConflictWaiver, "canon_conflict", "conflict":
		return entity.TargetConflictWaiver
	default:
		return value
	}
}

func hasOpenConflict(conflicts []entity.Conflict) bool {
	for _, conflict := range conflicts {
		if conflict.Open() {
			return true
		}
	}
	return false
}

func hasUnhealthyTask(tasks []entity.Task) bool {
	for _, task := range tasks {
		if task.Status == entity.TaskBlocked || task.Status == entity.TaskFailed {
			return true
		}
	}
	return false
}

func allTasksDone(tasks []entity.Task) bool {
	for _, task := range tasks {
		if !task.Terminal() {
			return false
		}
	}
	return true
}

func fixPending(tasks []entity.Task, conflictID string) bool {
	for _, task := range tasks {
		if stringField(task.Payload, "conflict_id") != conflictID {
			continue
		}
		switch task.Status {
		case entity.TaskPending, entity.TaskDispatched, entity.TaskInProgress:
			return true
		}
	}
	return false
}

func validationPending(tasks []entity.Task, name string, targetID string) bool {
	for _, task := range tasks {
		if task.Name == name && stringField(task.Payload, "target_id") == targetID && !task.Terminal() {
			return true
		}
	}
	return false
}

func hasTask(tasks []entity.Task, name string) bool {
	for _, task := range tasks {
		if task.Name == name {
			return true
		}
	}
	return false
}

func findTaskByID(tasks []entity.Task, id string) *entity.Task {
	for i := range tasks {
		if tasks[i].ID == id {
			return &tasks[i]
		}
	}
	return nil
}

func findSourceTask(tasks []entity.Task, targetID string, agent string) *entity.Task {
	var best *entity.Task
	for i := range tasks {
		task := &tasks[i]
		if task.Agent != agent {
			continue
		}
		switch task.Name {
		case entity.TaskDefineCharacter, entity.TaskReviseCharacter, entity.TaskGenerateStory, entity.TaskReviseStory:
		default:
			continue
		}
		id := stringField(task.Result, "character_id", "story_id")
		if id == "" {
			id = stringField(task.Payload, "character_id", "story_id")
		}
		if id != targetID {
			continue
		}
		if best == nil || task.CreatedAt.After(best.CreatedAt) {
			best = task
		}
	}
	return best
}

func copyRevisionFields(destination map[string]any, source map[string]any) {
	for _, key := range []string{
		"character_brief", "brief", "tone", "target_audience", "language", "art_style",
		"reference_images", "series_purpose", "episode_number", "episode_idea",
		"duration_target", "constraints", "previous_episode_summary", "characters",
	} {
		if value, ok := source[key]; ok && value != nil {
			destination[key] = value
		}
	}
}

func approvedCharacters(ctx context.Context, runs usecase.RunStore, userID string, runID string) ([]map[string]any, error) {
	tasks, err := runs.ListTasks(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	approvals, err := runs.ListApprovals(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	var characters []map[string]any
	for _, artifact := range collectArtifacts(tasks, approvals) {
		if artifact.Type != entity.TargetCharacterVersion || artifact.Status != entity.StatusApproved {
			continue
		}
		character := map[string]any{"character_id": artifact.ID, "version": artifact.Version}
		for key, value := range artifact.Data {
			character[key] = value
		}
		characters = append(characters, character)
	}
	return characters, nil
}

func nextActions(status string, artifacts []entity.Artifact, conflicts []entity.Conflict) []string {
	var actions []string
	switch status {
	case entity.StatusAwaitingConfirmation:
		for _, artifact := range artifacts {
			if artifact.Status != entity.StatusPendingConfirmation {
				continue
			}
			actions = append(actions,
				"/approve "+artifact.ID,
				"/edit <instruction> for "+artifact.ID,
				"/reject "+artifact.ID,
			)
		}
		for _, conflict := range conflicts {
			if !conflict.Open() {
				continue
			}
			actions = append(actions, "/approve conflict_waiver "+conflict.ID)
		}
	case entity.StatusCompleted:
		actions = append(actions, "Send another episode idea or character brief to continue.")
	case entity.StatusError:
		actions = append(actions, "Resolve the reported issue, then retry the request.")
	}
	return actions
}

func responseFor(run entity.Run, tasks []entity.Task, artifacts []entity.Artifact, conflicts []entity.Conflict, status string, message string) entity.Response {
	resp := entity.Response{
		Status:        status,
		UserID:        run.UserID,
		SeriesID:      run.SeriesID,
		RunID:         run.ID,
		EpisodeNumber: run.EpisodeNumber,
		Message:       message,
		NextActions:   nextActions(status, artifacts, conflicts),
	}
	if status == entity.StatusAwaitingConfirmation {
		if pending := pendingArtifact(artifacts); pending != nil {
			resp.TargetType, resp.TargetID = pending.Type, pending.ID
		}
	}
	for _, task := range tasks {
		resp.Tasks = append(resp.Tasks, task.ToMap())
	}
	for _, artifact := range artifacts {
		resp.Artifacts = append(resp.Artifacts, artifact.ToMap())
	}
	for _, conflict := range conflicts {
		resp.Conflicts = append(resp.Conflicts, conflict.ToMap())
	}
	return resp
}
