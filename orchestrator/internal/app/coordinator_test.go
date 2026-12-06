package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
)

type fakeRuns struct {
	runs       map[string]entity.Run
	tasks      map[string][]entity.Task
	approvals  map[string][]entity.Approval
	pauseCount int
	seq        int
}

func newFakeRuns() *fakeRuns {
	return &fakeRuns{
		runs:      map[string]entity.Run{},
		tasks:     map[string][]entity.Task{},
		approvals: map[string][]entity.Approval{},
	}
}

func (f *fakeRuns) nextID(prefix string) string {
	f.seq++
	return prefix + "-" + strconv.Itoa(f.seq)
}

func (f *fakeRuns) CreateRun(_ context.Context, userID string, run entity.Run) (entity.Run, error) {
	run.ID = f.nextID("run")
	run.UserID = userID
	if run.Status == "" {
		run.Status = entity.RunInProgress
	}
	f.runs[run.ID] = run
	f.tasks[run.ID] = nil
	return run, nil
}

func (f *fakeRuns) GetRun(_ context.Context, userID string, runID string) (entity.Run, error) {
	run, ok := f.runs[runID]
	if !ok || run.UserID != userID {
		return entity.Run{}, entity.ErrNotFound
	}
	return run, nil
}

func (f *fakeRuns) ListRuns(_ context.Context, userID string, seriesID string) ([]entity.Run, error) {
	var runs []entity.Run
	for _, run := range f.runs {
		if run.UserID == userID && (seriesID == "" || run.SeriesID == seriesID) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

func (f *fakeRuns) PauseRuns(_ context.Context, _ string) error {
	f.pauseCount++
	return nil
}

func (f *fakeRuns) UpdateRunStatus(_ context.Context, userID string, runID string, status string) error {
	run, ok := f.runs[runID]
	if !ok || run.UserID != userID {
		return entity.ErrNotFound
	}
	run.Status = status
	f.runs[runID] = run
	return nil
}

func (f *fakeRuns) CreateTask(_ context.Context, userID string, task entity.Task) (entity.Task, error) {
	run, ok := f.runs[task.RunID]
	if !ok || run.UserID != userID {
		return entity.Task{}, entity.ErrNotFound
	}
	task.ID = f.nextID("task")
	if task.Status == "" {
		task.Status = entity.TaskPending
	}
	task.CreatedAt = time.Unix(0, int64(f.seq)*int64(time.Millisecond))
	if task.Payload == nil {
		task.Payload = map[string]any{}
	}
	f.tasks[task.RunID] = append(f.tasks[task.RunID], task)
	return task, nil
}

func (f *fakeRuns) UpdateTask(_ context.Context, userID string, task entity.Task) error {
	run, ok := f.runs[task.RunID]
	if !ok || run.UserID != userID {
		return entity.ErrNotFound
	}
	for i := range f.tasks[task.RunID] {
		if f.tasks[task.RunID][i].ID == task.ID {
			f.tasks[task.RunID][i] = task
			return nil
		}
	}
	return entity.ErrNotFound
}

func (f *fakeRuns) ListTasks(_ context.Context, userID string, runID string) ([]entity.Task, error) {
	run, ok := f.runs[runID]
	if !ok || run.UserID != userID {
		return nil, entity.ErrNotFound
	}
	return append([]entity.Task(nil), f.tasks[runID]...), nil
}

func (f *fakeRuns) CreateApproval(_ context.Context, userID string, runID string, approval entity.Approval) error {
	run, ok := f.runs[runID]
	if !ok || run.UserID != userID {
		return entity.ErrNotFound
	}
	approval.DecidedBy = userID
	approval.CreatedAt = time.Now()
	f.approvals[runID] = append(f.approvals[runID], approval)
	return nil
}

func (f *fakeRuns) ListApprovals(_ context.Context, userID string, runID string) ([]entity.Approval, error) {
	run, ok := f.runs[runID]
	if !ok || run.UserID != userID {
		return nil, entity.ErrNotFound
	}
	return append([]entity.Approval(nil), f.approvals[runID]...), nil
}

type fakeContent struct {
	seriesStatuses map[string]string
	episodes       int
	lastSeries     entity.SeriesInput
}

func newFakeContent() *fakeContent {
	return &fakeContent{seriesStatuses: map[string]string{}}
}

func (f *fakeContent) GetSeries(_ context.Context, _ string, seriesID string) (entity.Series, error) {
	if seriesID != "series-1" {
		return entity.Series{}, entity.ErrNotFound
	}
	return entity.Series{ID: seriesID, Purpose: "Teach geometry", Tone: "playful", Audience: "kids", Language: "en", ArtStyle: "2d"}, nil
}

func (f *fakeContent) CreateSeries(_ context.Context, _ string, input entity.SeriesInput) (entity.Series, error) {
	f.lastSeries = input
	return entity.Series{ID: "series-1", Purpose: input.Purpose}, nil
}

func (f *fakeContent) CreateEpisode(_ context.Context, _ string, seriesID string, number int, idea string) (entity.Episode, error) {
	f.episodes++
	return entity.Episode{ID: "episode-1", SeriesID: seriesID, EpisodeNumber: number, Status: "pending"}, nil
}

func (f *fakeContent) UpdateEpisodeStatus(_ context.Context, _ string, _ string, status string) error {
	f.seriesStatuses["episode-1"] = status
	return nil
}

type agentReply struct {
	result entity.AgentResult
	err    error
}

type fakeAgents struct {
	replies  map[string][]agentReply
	calls    []string
	payloads []map[string]any
	counts   map[string]int
}

func (f *fakeAgents) Dispatch(_ context.Context, task entity.Task) (entity.AgentResult, error) {
	f.calls = append(f.calls, task.Name)
	f.payloads = append(f.payloads, cloneFields(task.Payload))
	f.counts[task.Name]++
	replies := f.replies[task.Name]
	if len(replies) == 0 {
		return entity.AgentResult{Fields: map[string]any{"status": "completed"}}, nil
	}
	index := f.counts[task.Name] - 1
	if index >= len(replies) {
		index = len(replies) - 1
	}
	return replies[index].result, replies[index].err
}

type fixture struct {
	runs    *fakeRuns
	content usecase.ContentStore
	agents  *fakeAgents
	service *Coordinator
}

func success(fields map[string]any) agentReply {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["status"] = "completed"
	return agentReply{result: entity.AgentResult{Fields: fields}}
}

func newFixture() *fixture {
	agents := &fakeAgents{
		replies: map[string][]agentReply{
			entity.TaskGetContext:        {success(map[string]any{"context": "ctx"})},
			entity.TaskGenerateStory:     {{result: entity.AgentResult{Fields: map[string]any{"status": "awaiting_confirmation", "story_id": "story-1", "story_version": 1, "title": "Title", "story": "Story"}}}},
			entity.TaskReviseStory:       {{result: entity.AgentResult{Fields: map[string]any{"status": "awaiting_confirmation", "story_id": "story-1", "story_version": 2, "title": "Title", "story": "Story v2"}}}},
			entity.TaskDefineCharacter:   {{result: entity.AgentResult{Fields: map[string]any{"status": "awaiting_confirmation", "character_id": "char-1", "character_version": 1, "name": "Hero"}}}},
			entity.TaskValidateStory:     {success(map[string]any{"result": "pass"})},
			entity.TaskValidateCharacter: {success(map[string]any{"result": "pass"})},
			entity.TaskPersistFinal:      {success(nil)},
			entity.TaskRecordCanon:       {success(map[string]any{"canon_updates": []any{map[string]any{"canon_fact_id": "fact-1", "version": 1}}})},
		},
		counts: map[string]int{},
	}
	runs := newFakeRuns()
	content := newFakeContent()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &fixture{runs: runs, content: content, agents: agents, service: New(agents, runs, content, logger)}
}

func episodeRequest() entity.Request {
	return entity.Request{UserID: "user-1", Payload: map[string]any{
		"goal": "produce_episode", "series_id": "series-1", "episode_number": 3, "episode_idea": "A triangle finds its angles",
	}}
}

func TestHandleRequiresGatewayIdentity(t *testing.T) {
	f := newFixture()
	resp, err := f.service.Handle(context.Background(), entity.Request{Payload: episodeRequest().Payload})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAuthRequired {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusAuthRequired)
	}
	if resp.UserID != "" || len(f.runs.runs) != 0 {
		t.Fatalf("auth_required request created state: %+v", resp)
	}
}

func TestHandleIgnoresClientIdentityAndSessionSignal(t *testing.T) {
	f := newFixture()
	payload := cloneFields(episodeRequest().Payload)
	payload["user_id"] = "attacker"
	payload["session_revoked"] = true
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: payload})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAuthRequired {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusAuthRequired)
	}
	if f.runs.pauseCount != 1 {
		t.Fatalf("pauseCount = %d, want 1", f.runs.pauseCount)
	}
}

func TestHandleNeedsInput(t *testing.T) {
	tests := []struct {
		name    string
		payload map[string]any
	}{
		{name: "missing series", payload: map[string]any{"goal": "produce_episode", "episode_number": 1, "episode_idea": "idea"}},
		{name: "missing idea", payload: map[string]any{"goal": "produce_episode", "series_id": "series-1", "episode_number": 1}},
		{name: "missing character brief", payload: map[string]any{"goal": "define_character"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: tt.payload})
			if err != nil {
				t.Fatalf("Handle returned error: %v", err)
			}
			if resp.Status != entity.StatusNeedsInput {
				t.Fatalf("status = %q, want %q", resp.Status, entity.StatusNeedsInput)
			}
			if strings.TrimSpace(resp.Message) == "" {
				t.Fatal("expected a human-readable message")
			}
			if len(resp.NextActions) != 0 {
				t.Fatalf("next actions = %v, want none (message already contains the question)", resp.NextActions)
			}
		})
	}
}

func TestHandleSeriesIntentAsksForDetails(t *testing.T) {
	f := newFixture()
	resp, err := f.service.Handle(context.Background(), entity.Request{
		UserID:  "user-1",
		Payload: map[string]any{"message": "Start a series"},
	})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusNeedsInput)
	}
	if !strings.Contains(strings.ToLower(resp.Message), "call the series") {
		t.Fatalf("message = %q, want a request for the series name and purpose", resp.Message)
	}
	if len(f.runs.runs) != 0 {
		t.Fatalf("series intent created %d workflow runs", len(f.runs.runs))
	}
}

func TestHandleSeriesPurposeFollowUp(t *testing.T) {
	f := newFixture()
	messages := []any{
		map[string]any{"role": "user", "content": "Start a series"},
		map[string]any{"role": "assistant", "content": "assistant: What should we call the series, and what is it about?"},
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"message":  "The series is about teaching English to non-native English speakers",
		"messages": messages,
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusNeedsInput)
	}
	if !strings.Contains(strings.ToLower(resp.Message), "call the series") {
		t.Fatalf("message = %q, want a request for the series name", resp.Message)
	}
	if len(f.runs.runs) != 0 {
		t.Fatalf("incomplete series details created %d workflow runs", len(f.runs.runs))
	}
}

func TestHandleSeriesFollowUpCreatesSeries(t *testing.T) {
	f := newFixture()
	messages := []any{
		map[string]any{"role": "user", "content": "Start a series"},
		map[string]any{"role": "assistant", "content": "assistant: What should we call the series, and what is it about?"},
		map[string]any{"role": "user", "content": "The series is about teaching English to non-native English speakers"},
		map[string]any{"role": "assistant", "content": "assistant: Got it. What should we call the series?"},
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"message":  "English Made Easy",
		"messages": messages,
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusCompleted {
		t.Fatalf("status = %q, want %q; error=%s", resp.Status, entity.StatusCompleted, resp.Error)
	}
	if resp.SeriesID == "" {
		t.Fatal("expected a created series id")
	}
	if f.content.(*fakeContent).lastSeries.Name != "English Made Easy" {
		t.Fatalf("series name = %q, want English Made Easy", f.content.(*fakeContent).lastSeries.Name)
	}
	if f.content.(*fakeContent).lastSeries.Purpose != "teaching English to non-native English speakers" {
		t.Fatalf("series purpose = %q", f.content.(*fakeContent).lastSeries.Purpose)
	}
}

func TestHandleFreshSeriesDoesNotReuseOldDetails(t *testing.T) {
	f := newFixture()
	messages := []any{
		map[string]any{"role": "user", "content": "Start a series"},
		map[string]any{"role": "assistant", "content": "assistant: What should we call the series, and what is it about?"},
		map[string]any{"role": "user", "content": "The series is about teaching English"},
		map[string]any{"role": "assistant", "content": "assistant: Got it. What should we call the series?"},
		map[string]any{"role": "user", "content": "English Made Easy"},
		map[string]any{"role": "assistant", "content": "assistant: Series created. Provide an episode idea or a character brief to continue."},
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"message":  "Start a series",
		"messages": messages,
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusNeedsInput)
	}
	if !strings.Contains(strings.ToLower(resp.Message), "call the series") {
		t.Fatalf("message = %q, want a request for new series details", resp.Message)
	}
	if len(f.runs.runs) != 0 {
		t.Fatalf("fresh series request reused old details and created %d runs", len(f.runs.runs))
	}
}

func TestHandleCharacterIntentWithTypoAsksForBrief(t *testing.T) {
	f := newFixture()
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"message":   "Work on a chacter",
		"series_id": "series-1",
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusNeedsInput)
	}
	if !strings.Contains(strings.ToLower(resp.Message), "character") {
		t.Fatalf("message = %q, want a request for the character brief", resp.Message)
	}
}

func TestHandleCharacterBriefFollowUpDefinesCharacter(t *testing.T) {
	f := newFixture()
	messages := []any{
		map[string]any{"role": "user", "content": "Work on a character"},
		map[string]any{"role": "assistant", "content": "assistant: Tell me about the character you'd like to create — their role, look, and personality."},
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"message":  "A friendly teacher named Emma",
		"messages": messages,
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want %q; error=%s", resp.Status, entity.StatusAwaitingConfirmation, resp.Error)
	}
	if len(f.agents.calls) == 0 || f.agents.calls[0] != entity.TaskDefineCharacter {
		t.Fatalf("calls = %v, want define_character first", f.agents.calls)
	}
}

func TestHandleConversationalMessage(t *testing.T) {
	tests := []struct {
		name    string
		message string
	}{
		{name: "greeting", message: "Hey there!"},
		{name: "identity", message: "who are you?"},
		{name: "capabilities", message: "what can you do?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			resp, err := f.service.Handle(context.Background(), entity.Request{
				UserID:  "user-1",
				Payload: map[string]any{"message": tt.message},
			})
			if err != nil {
				t.Fatalf("Handle returned error: %v", err)
			}
			if resp.Status != entity.StatusCompleted {
				t.Fatalf("status = %q, want %q", resp.Status, entity.StatusCompleted)
			}
			if strings.TrimSpace(resp.Message) == "" {
				t.Fatal("expected a conversational reply")
			}
			if len(f.runs.runs) != 0 {
				t.Fatalf("conversational message created %d workflow runs", len(f.runs.runs))
			}
		})
	}
}

func TestEpisodeFlowApprovalCompletesRun(t *testing.T) {
	f := newFixture()
	resp, err := f.service.Handle(context.Background(), episodeRequest())
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want %q", resp.Status, entity.StatusAwaitingConfirmation)
	}
	if len(resp.Artifacts) != 1 || resp.Artifacts[0]["target_id"] != "story-1" {
		t.Fatalf("artifacts = %+v", resp.Artifacts)
	}
	if resp.TargetID != "story-1" {
		t.Fatalf("target_id = %q, want story-1", resp.TargetID)
	}
	if !reflect.DeepEqual(f.agents.calls, []string{"get_context", "generate_story", "validate_story"}) {
		t.Fatalf("calls = %v", f.agents.calls)
	}

	resp, err = f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "approve", "target_type": "story", "target_id": "story-1",
	}})
	if err != nil {
		t.Fatalf("Handle decision returned error: %v", err)
	}
	if resp.Status != entity.StatusCompleted {
		t.Fatalf("status = %q, want completed; error=%s", resp.Status, resp.Error)
	}
	wantCalls := []string{"get_context", "generate_story", "validate_story", "persist_final", "record_canon"}
	if !reflect.DeepEqual(f.agents.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", f.agents.calls, wantCalls)
	}
	if status := f.content.(*fakeContent).seriesStatuses["episode-1"]; status != "approved" {
		t.Fatalf("episode status = %q, want approved", status)
	}
	if len(f.runs.approvals["run-1"]) != 1 {
		t.Fatalf("approvals = %+v", f.runs.approvals)
	}
}

func TestConflictRouteWaiveAndApprove(t *testing.T) {
	f := newFixture()
	f.agents.replies[entity.TaskValidateStory] = []agentReply{
		success(map[string]any{"result": "conflicts_found", "conflicts": []any{map[string]any{
			"conflict_id": "conflict-1", "target_id": "story-1", "severity": "major",
			"owning_agent": "story-agent", "description": "contradicts canon",
			"suggested_resolution": "align with canon",
		}}}),
		success(map[string]any{"result": "pass"}),
	}
	resp, err := f.service.Handle(context.Background(), episodeRequest())
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want awaiting_confirmation; error=%s", resp.Status, resp.Error)
	}
	if len(resp.Conflicts) != 1 || resp.Conflicts[0]["status"] != "open" {
		t.Fatalf("conflicts = %+v", resp.Conflicts)
	}
	wantCalls := []string{"get_context", "generate_story", "validate_story", "revise_story", "validate_story"}
	if !reflect.DeepEqual(f.agents.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", f.agents.calls, wantCalls)
	}

	resp, err = f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "approve", "target_type": "conflict_waiver", "target_id": "conflict-1",
	}})
	if err != nil {
		t.Fatalf("waiver returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want awaiting_confirmation; error=%s", resp.Status, resp.Error)
	}

	resp, err = f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "approve", "target_type": "story", "target_id": "story-1",
	}})
	if err != nil {
		t.Fatalf("approval returned error: %v", err)
	}
	if resp.Status != entity.StatusCompleted {
		t.Fatalf("status = %q, want completed; error=%s", resp.Status, resp.Error)
	}
}

func TestBlockingConflictPreventsApproval(t *testing.T) {
	f := newFixture()
	f.agents.replies[entity.TaskValidateStory] = []agentReply{
		success(map[string]any{"result": "conflicts_found", "conflicts": []any{map[string]any{
			"conflict_id": "conflict-1", "target_id": "story-1", "severity": "blocking",
			"owning_agent": "story-agent", "suggested_resolution": "fix",
		}}}),
		success(map[string]any{"result": "pass"}),
	}
	if _, err := f.service.Handle(context.Background(), episodeRequest()); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "approve", "target_type": "story", "target_id": "story-1",
	}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusError || resp.ErrorCode != "conflict" {
		t.Fatalf("status=%q code=%q, want error/conflict", resp.Status, resp.ErrorCode)
	}
	if len(f.runs.approvals["run-1"]) != 0 {
		t.Fatalf("approval was recorded despite blocking conflict: %+v", f.runs.approvals)
	}
}

func TestCharacterApprovalCreatesStoryTasks(t *testing.T) {
	f := newFixture()
	payload := map[string]any{
		"goal": "produce_episode", "series_id": "series-1", "episode_number": 2,
		"episode_idea": "idea", "character_brief": "a curious robot",
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: payload})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation || resp.TargetType != "character_version" {
		t.Fatalf("status=%q target=%q", resp.Status, resp.TargetType)
	}
	resp, err = f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "approve", "target_type": "character_version", "target_id": "char-1",
	}})
	if err != nil {
		t.Fatalf("approval returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation || resp.TargetType != "story" {
		t.Fatalf("status=%q target=%q error=%s", resp.Status, resp.TargetType, resp.Error)
	}
	wantCalls := []string{
		"get_context", "define_character", "validate_character", "persist_final", "record_canon",
		"generate_story", "validate_story",
	}
	if !reflect.DeepEqual(f.agents.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", f.agents.calls, wantCalls)
	}
	var storyPayload map[string]any
	for i, call := range f.agents.calls {
		if call == "generate_story" {
			storyPayload = f.agents.payloads[i]
		}
	}
	characters, ok := storyPayload["characters"].([]map[string]any)
	if !ok || len(characters) != 1 || characters[0]["character_id"] != "char-1" {
		t.Fatalf("characters = %+v", storyPayload["characters"])
	}
}

func TestEditCreatesNewVersionAndRevalidates(t *testing.T) {
	f := newFixture()
	if _, err := f.service.Handle(context.Background(), episodeRequest()); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "edit", "target_type": "story", "target_id": "story-1",
		"edit_instruction": "make the ending brighter",
	}})
	if err != nil {
		t.Fatalf("edit returned error: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %q, want awaiting_confirmation; error=%s", resp.Status, resp.Error)
	}
	wantCalls := []string{"get_context", "generate_story", "validate_story", "revise_story", "validate_story"}
	if !reflect.DeepEqual(f.agents.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", f.agents.calls, wantCalls)
	}
	if len(resp.Artifacts) != 1 || resp.Artifacts[0]["version"] != 2 {
		t.Fatalf("artifacts = %+v", resp.Artifacts)
	}
}

func TestRejectCancelsRun(t *testing.T) {
	f := newFixture()
	if _, err := f.service.Handle(context.Background(), episodeRequest()); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{
		"run_id": "run-1", "decision": "reject", "target_type": "story", "target_id": "story-1",
	}})
	if err != nil {
		t.Fatalf("reject returned error: %v", err)
	}
	if resp.Status != entity.StatusCompleted || f.runs.runs["run-1"].Status != entity.RunCancelled {
		t.Fatalf("status=%q run=%q", resp.Status, f.runs.runs["run-1"].Status)
	}
}

func TestUnavailableAgentRetryAndBlock(t *testing.T) {
	t.Run("idempotent task retried", func(t *testing.T) {
		f := newFixture()
		f.agents.replies[entity.TaskGetContext] = []agentReply{{err: entity.ErrUnavailable}, success(map[string]any{"context": "ctx"})}
		resp, err := f.service.Handle(context.Background(), episodeRequest())
		if err != nil {
			t.Fatalf("Handle returned error: %v", err)
		}
		if resp.Status != entity.StatusAwaitingConfirmation {
			t.Fatalf("status = %q, want awaiting_confirmation; error=%s", resp.Status, resp.Error)
		}
		if f.agents.counts[entity.TaskGetContext] != 2 {
			t.Fatalf("get_context attempts = %d, want 2", f.agents.counts[entity.TaskGetContext])
		}
	})
	t.Run("exhausted retries block run", func(t *testing.T) {
		f := newFixture()
		f.agents.replies[entity.TaskGetContext] = []agentReply{{err: entity.ErrUnavailable}}
		resp, err := f.service.Handle(context.Background(), episodeRequest())
		if err != nil {
			t.Fatalf("Handle returned error: %v", err)
		}
		if resp.Status != entity.StatusError || resp.ErrorCode != "unavailable" {
			t.Fatalf("status=%q code=%q", resp.Status, resp.ErrorCode)
		}
		if f.agents.counts[entity.TaskGetContext] != maxTaskAttempts {
			t.Fatalf("attempts = %d, want %d", f.agents.counts[entity.TaskGetContext], maxTaskAttempts)
		}
	})
	t.Run("creative task is not retried", func(t *testing.T) {
		f := newFixture()
		f.agents.replies[entity.TaskGenerateStory] = []agentReply{{err: entity.ErrUnavailable}}
		resp, err := f.service.Handle(context.Background(), episodeRequest())
		if err != nil {
			t.Fatalf("Handle returned error: %v", err)
		}
		if resp.Status != entity.StatusError {
			t.Fatalf("status = %q, want error", resp.Status)
		}
		if f.agents.counts[entity.TaskGenerateStory] != 1 {
			t.Fatalf("generate_story attempts = %d, want 1", f.agents.counts[entity.TaskGenerateStory])
		}
	})
}

func TestResumeRejectsAnotherUsersRun(t *testing.T) {
	f := newFixture()
	if _, err := f.service.Handle(context.Background(), episodeRequest()); err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-2", Payload: map[string]any{"run_id": "run-1"}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusError || resp.ErrorCode != "not_found" {
		t.Fatalf("status=%q code=%q, want error/not_found", resp.Status, resp.ErrorCode)
	}
}

func TestDecisionRequiresRunID(t *testing.T) {
	f := newFixture()
	resp, err := f.service.Handle(context.Background(), entity.Request{UserID: "user-1", Payload: map[string]any{"decision": "approve"}})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusNeedsInput {
		t.Fatalf("status = %q, want needs_input", resp.Status)
	}
}

func TestHandlePropagatesStoreErrors(t *testing.T) {
	f := newFixture()
	f.content = &failingContent{}
	f.service = New(f.agents, f.runs, f.content, slog.New(slog.NewTextHandler(io.Discard, nil)))
	resp, err := f.service.Handle(context.Background(), episodeRequest())
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if resp.Status != entity.StatusError || resp.ErrorCode != "not_found" {
		t.Fatalf("status=%q code=%q, want error/not_found", resp.Status, resp.ErrorCode)
	}
}

type failingContent struct{}

func (failingContent) GetSeries(context.Context, string, string) (entity.Series, error) {
	return entity.Series{}, entity.ErrNotFound
}
func (failingContent) CreateSeries(context.Context, string, entity.SeriesInput) (entity.Series, error) {
	return entity.Series{}, entity.ErrNotFound
}
func (failingContent) CreateEpisode(context.Context, string, string, int, string) (entity.Episode, error) {
	return entity.Episode{}, entity.ErrNotFound
}
func (failingContent) UpdateEpisodeStatus(context.Context, string, string, string) error {
	return errors.New("unexpected call")
}
