// Package app implements the orchestrator coordination logic.
package app

import (
	"context"
	"log/slog"
	"strings"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
)

// Coordinator plans, dispatches, and tracks workflow state for one request.
type Coordinator struct {
	agents  usecase.AgentClient
	runs    usecase.RunStore
	content usecase.ContentStore
	logger  *slog.Logger
}

var _ usecase.Workflow = (*Coordinator)(nil)

// New creates a Coordinator from downstream ports.
func New(agents usecase.AgentClient, runs usecase.RunStore, content usecase.ContentStore, logger *slog.Logger) *Coordinator {
	return &Coordinator{agents: agents, runs: runs, content: content, logger: logger}
}

// Handle processes one gateway-authenticated workflow request.
func (c *Coordinator) Handle(ctx context.Context, req entity.Request) (entity.Response, error) {
	userID := strings.TrimSpace(req.UserID)
	if userID == "" {
		return entity.AuthRequired("Sign in to continue."), nil
	}
	payload := sanitizedFields(req.Payload)
	if sessionSignal(payload) {
		if err := c.runs.PauseRuns(ctx, userID); err != nil {
			return entity.ErrorResponse(userID, "state_error", "Workflow state could not be paused."), nil
		}
		return entity.AuthRequired("The session is no longer valid. Sign in again."), nil
	}
	if runID := stringField(payload, "run_id"); runID != "" {
		return c.resume(ctx, userID, runID, payload)
	}
	if decision := stringField(payload, "decision"); decision != "" {
		return entity.NeedsInput(userID, []string{"I can apply that decision. Which workflow run is it for?"}), nil
	}
	return c.start(ctx, userID, payload)
}

func (c *Coordinator) start(ctx context.Context, userID string, payload map[string]any) (entity.Response, error) {
	goal := strings.ToLower(stringField(payload, "goal", "task"))
	switch goal {
	case entity.GoalCreateSeries:
		return c.createSeries(ctx, userID, payload)
	case entity.GoalDefineCharacter:
		return c.defineCharacter(ctx, userID, payload)
	case entity.GoalProduceEpisode:
		return c.produceEpisode(ctx, userID, payload)
	}

	if hasCharacterBrief(payload) {
		return c.defineCharacter(ctx, userID, payload)
	}
	if hasSeriesCreation(payload) {
		return c.createSeries(ctx, userID, payload)
	}

	// Use the prior transcript to understand short replies. A message such as
	// "teaching English to newcomers" is the answer to the last question, not
	// a brand-new request. Social messages are handled first so a stray
	// "thanks" is never mistaken for a workflow answer.
	message := stringField(payload, "message", "text", "content")
	turns := conversationTurns(payload)
	if classifyMessage(message) == conversationUnknown {
		if resp, handled, err := c.continueConversation(ctx, userID, payload, turns, message); handled {
			return resp, err
		}
	}

	// A greeting or simple question is conversation, not a broken workflow.
	// Answer it naturally instead of asking for a series_id.
	if reply, ok := conversationalReply(userID, payload); ok {
		return reply, nil
	}

	if hasSeriesIntent(payload) {
		return entity.NeedsInput(userID, []string{"What should we call the series, and what is it about?"}), nil
	}

	if hasCharacterIntent(message) && !hasEpisodeIntent(message) && !hasStoryIntent(message) {
		return entity.NeedsInput(userID, []string{"Tell me about the character you'd like to create — their role, look, and personality."}), nil
	}

	if hasWorkflowContext(payload) {
		return c.produceEpisode(ctx, userID, payload)
	}

	return entity.NeedsInput(userID, []string{
		"I'd be glad to help with that. Tell me whether you want to start a series, work on a character, or add an episode, and I'll take it from there.",
	}), nil
}

// continueConversation interprets the current message in the context of the
// assistant's last question. It reports handled=false when the message does
// not fit the ongoing conversation, so normal intent handling can run.
func (c *Coordinator) continueConversation(ctx context.Context, userID string, payload map[string]any, turns []chatTurn, message string) (entity.Response, bool, error) {
	if message == "" {
		return entity.Response{}, false, nil
	}
	topic := pendingTopic(turns)

	// Series details: the assistant asked for them, or the message itself
	// describes the series. Only reuse earlier answers while the series
	// question is still pending, so a fresh request never resurrects an old
	// series. An explicit change of direction wins over the pending question.
	if topic == topicSeriesDetails || hasSeriesDescription(message) || hasSeriesIntentText(message) {
		if !wantsCharacterWork(message) {
			var name, purpose string
			if topic == topicSeriesDetails {
				name, purpose = seriesSlots(turns, message)
			} else {
				name, purpose = parseSeriesText(message)
			}
			switch {
			case name != "" && purpose != "":
				enriched := cloneFields(payload)
				enriched["name"] = name
				enriched["purpose"] = purpose
				resp, err := c.createSeries(ctx, userID, enriched)
				return resp, true, err
			case purpose != "":
				return entity.NeedsInput(userID, []string{"Got it. What should we call the series?"}), true, nil
			case name != "":
				return entity.NeedsInput(userID, []string{"What is the series about?"}), true, nil
			case topic == topicSeriesDetails:
				return entity.NeedsInput(userID, []string{"What should we call the series, and what is it about?"}), true, nil
			}
		}
	}

	// Character work: the assistant asked for a brief, or the user is asking
	// to work on a character.
	if topic == topicCharacterBrief || wantsCharacterWork(message) {
		brief := characterBrief(message)
		if brief == "" {
			return entity.NeedsInput(userID, []string{"Tell me about the character you'd like to create — their role, look, and personality."}), true, nil
		}
		enriched := cloneFields(payload)
		enriched["character_brief"] = brief
		resp, err := c.defineCharacter(ctx, userID, enriched)
		return resp, true, err
	}

	if topic == topicEpisodeIdea {
		enriched := cloneFields(payload)
		enriched["episode_idea"] = message
		resp, err := c.produceEpisode(ctx, userID, enriched)
		return resp, true, err
	}
	if topic == topicEpisodeNumber {
		if number := firstNumber(message); number > 0 {
			enriched := cloneFields(payload)
			enriched["episode_number"] = number
			resp, err := c.produceEpisode(ctx, userID, enriched)
			return resp, true, err
		}
	}
	if topic == topicIntentChoice && hasEpisodeIntent(message) {
		resp, err := c.produceEpisode(ctx, userID, payload)
		return resp, true, err
	}

	return entity.Response{}, false, nil
}

func hasSeriesIntent(payload map[string]any) bool {
	return hasSeriesIntentText(stringField(payload, "message", "text", "content"))
}

func hasWorkflowContext(payload map[string]any) bool {
	return stringField(payload, "episode_idea", "idea") != "" ||
		stringField(payload, "series_id") != "" ||
		intField(payload, "episode_number") > 0
}

func (c *Coordinator) createSeries(ctx context.Context, userID string, payload map[string]any) (entity.Response, error) {
	name := stringField(payload, "name", "series_name")
	purpose := stringField(payload, "purpose", "series_purpose")
	if name == "" || purpose == "" {
		return entity.NeedsInput(userID, []string{"What should we call the series, and what is it about?", "You can also tell me the tone, audience, language, or art style if you have a preference."}), nil
	}
	series, err := c.content.CreateSeries(ctx, userID, entity.SeriesInput{
		Name:     name,
		Purpose:  purpose,
		Tone:     stringField(payload, "tone"),
		Audience: stringField(payload, "target_audience"),
		Language: stringField(payload, "language", "en"),
		ArtStyle: stringField(payload, "art_style"),
	})
	if err != nil {
		return mapError(userID, err, "create_series", "The series could not be created."), nil
	}
	run, err := c.runs.CreateRun(ctx, userID, entity.Run{UserID: userID, SeriesID: series.ID, Goal: entity.GoalCreateSeries, Status: entity.RunCompleted})
	if err != nil {
		return mapError(userID, err, "create_series", "The series was created but the workflow run could not be recorded."), nil
	}
	return entity.Response{
		Status:      entity.StatusCompleted,
		UserID:      userID,
		SeriesID:    series.ID,
		RunID:       run.ID,
		Message:     "Series created. Provide an episode idea or a character brief to continue.",
		NextActions: []string{"Send an episode idea to start producing an episode."},
	}, nil
}

func (c *Coordinator) defineCharacter(ctx context.Context, userID string, payload map[string]any) (entity.Response, error) {
	brief := stringField(payload, "character_brief", "brief", "message")
	if brief == "" {
		return entity.NeedsInput(userID, []string{"Tell me about the character you'd like to create — their role, look, and personality."}), nil
	}
	payload["character_brief"] = brief
	seriesID := stringField(payload, "series_id")
	var series *entity.Series
	if seriesID != "" {
		seriesPtr, err := c.content.GetSeries(ctx, userID, seriesID)
		if err != nil {
			return mapError(userID, err, "define_character", "The series could not be found."), nil
		}
		series = &seriesPtr
	}
	contextText, err := encodeContext(payload)
	if err != nil {
		return mapError(userID, err, "define_character", "The request could not be encoded."), nil
	}
	run, err := c.runs.CreateRun(ctx, userID, entity.Run{
		UserID: userID, SeriesID: seriesID, Goal: entity.GoalDefineCharacter,
		Status: entity.RunInProgress, Context: contextText,
	})
	if err != nil {
		return mapError(userID, err, "define_character", "The workflow run could not be created."), nil
	}
	if err := c.plan(ctx, userID, run, payload, series); err != nil {
		return mapError(userID, err, "define_character", "The workflow plan could not be built."), nil
	}
	return c.advance(ctx, userID, run.ID)
}

func (c *Coordinator) produceEpisode(ctx context.Context, userID string, payload map[string]any) (entity.Response, error) {
	seriesID := stringField(payload, "series_id")
	if seriesID == "" {
		return entity.NeedsInput(userID, []string{"Which series should this episode belong to?"}), nil
	}
	series, err := c.content.GetSeries(ctx, userID, seriesID)
	if err != nil {
		return mapError(userID, err, "produce_episode", "The series could not be found."), nil
	}
	idea := stringField(payload, "episode_idea", "idea", "message")
	if idea == "" {
		return entity.NeedsInput(userID, []string{"What's the idea for this episode?"}), nil
	}
	episodeNumber := intField(payload, "episode_number")
	if episodeNumber <= 0 {
		return entity.NeedsInput(userID, []string{"Which episode number is this?"}), nil
	}
	payload["episode_idea"] = idea
	payload["episode_number"] = episodeNumber
	episode, err := c.content.CreateEpisode(ctx, userID, seriesID, episodeNumber, idea)
	if err != nil {
		return mapError(userID, err, "produce_episode", "The episode could not be recorded."), nil
	}
	contextText, err := encodeContext(payload)
	if err != nil {
		return mapError(userID, err, "produce_episode", "The request could not be encoded."), nil
	}
	run, err := c.runs.CreateRun(ctx, userID, entity.Run{
		UserID: userID, SeriesID: seriesID, EpisodeID: episode.ID,
		Goal: entity.GoalProduceEpisode, Status: entity.RunInProgress,
		Context: contextText, EpisodeNumber: episode.EpisodeNumber,
	})
	if err != nil {
		return mapError(userID, err, "produce_episode", "The workflow run could not be created."), nil
	}
	if err := c.plan(ctx, userID, run, payload, &series); err != nil {
		return mapError(userID, err, "produce_episode", "The workflow plan could not be built."), nil
	}
	return c.advance(ctx, userID, run.ID)
}

func (c *Coordinator) resume(ctx context.Context, userID string, runID string, payload map[string]any) (entity.Response, error) {
	run, err := c.runs.GetRun(ctx, userID, runID)
	if err != nil {
		return mapError(userID, err, "resume", "The workflow run could not be found."), nil
	}
	if run.UserID != userID {
		return entity.ErrorResponse(userID, "not_found", "The workflow run could not be found."), nil
	}
	switch run.Status {
	case entity.RunCompleted:
		return c.snapshot(ctx, run, entity.StatusCompleted, "This workflow run is complete."), nil
	case entity.RunCancelled:
		return c.snapshot(ctx, run, entity.StatusCompleted, "This workflow run was stopped."), nil
	case entity.RunFailed, entity.RunBlocked:
		return c.snapshot(ctx, run, entity.StatusError, "This workflow run is blocked and needs attention."), nil
	}
	if decision := stringField(payload, "decision"); decision != "" {
		if err := c.applyDecision(ctx, userID, run, payload); err != nil {
			return mapError(userID, err, "decision", "The decision could not be applied."), nil
		}
	}
	return c.advance(ctx, userID, run.ID)
}

func (c *Coordinator) snapshot(ctx context.Context, run entity.Run, status string, message string) entity.Response {
	tasks, err := c.runs.ListTasks(ctx, run.UserID, run.ID)
	if err != nil {
		return mapError(run.UserID, err, "snapshot", "The workflow state could not be read.")
	}
	approvals, err := c.runs.ListApprovals(ctx, run.UserID, run.ID)
	if err != nil {
		return mapError(run.UserID, err, "snapshot", "The workflow approvals could not be read.")
	}
	return responseFor(run, tasks, collectArtifacts(tasks, approvals), collectConflicts(tasks, approvals), status, message)
}
