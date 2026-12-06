package app

import (
	"testing"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

func TestWorkflowRequestIncludesSessionContextAndDecision(t *testing.T) {
	t.Parallel()

	session := entity.Session{AccessToken: "session-token"}
	workflow := entity.Context{SeriesID: "series-1", EpisodeNumber: 2, RunID: "run-1"}
	decision := Decision{Action: "edit", TargetType: "episode_outline", TargetID: "artifact-1", Instruction: "make it darker"}

	req := WorkflowRequest(session, workflow, "write the pilot", decision, nil)
	if req.ClientType != entity.ClientTypeCLI {
		t.Fatalf("ClientType = %q, want %q", req.ClientType, entity.ClientTypeCLI)
	}
	if req.Action != entity.ActionWorkflow {
		t.Fatalf("Action = %q, want %q", req.Action, entity.ActionWorkflow)
	}
	if req.SessionToken != "session-token" {
		t.Fatalf("SessionToken = %q, want %q", req.SessionToken, "session-token")
	}
	for key, want := range map[string]any{
		"message":          "write the pilot",
		"series_id":        "series-1",
		"episode_number":   2,
		"run_id":           "run-1",
		"decision":         "edit",
		"target_type":      "episode_outline",
		"target_id":        "artifact-1",
		"edit_instruction": "make it darker",
	} {
		if got := req.Payload[key]; got != want {
			t.Fatalf("Payload[%q] = %v, want %v", key, got, want)
		}
	}
}

func TestWorkflowRequestOmitsEmptyFields(t *testing.T) {
	t.Parallel()

	req := WorkflowRequest(entity.Session{}, entity.Context{}, "", Decision{}, nil)
	for _, key := range []string{"message", "messages", "series_id", "episode_number", "run_id", "decision", "target_type", "target_id", "edit_instruction", "session_token"} {
		if _, ok := req.Payload[key]; ok {
			t.Fatalf("Payload unexpectedly contains %q", key)
		}
	}
}

func TestWorkflowRequestIncludesPriorConversation(t *testing.T) {
	t.Parallel()

	conversation := []entity.Message{
		{Role: "you", Content: "who are you?"},
		{Role: "assistant", Content: "I'm your creative assistant."},
	}
	req := WorkflowRequest(entity.Session{}, entity.Context{}, "start a series", Decision{}, conversation)

	messages, ok := req.Payload["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %#v, want 2 entries", req.Payload["messages"])
	}
	first, _ := messages[0].(map[string]any)
	if first["role"] != "user" || first["content"] != "who are you?" {
		t.Fatalf("first message = %#v", first)
	}
	second, _ := messages[1].(map[string]any)
	if second["role"] != "assistant" || second["content"] != "I'm your creative assistant." {
		t.Fatalf("second message = %#v", second)
	}
}
