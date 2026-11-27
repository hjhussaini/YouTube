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

	req := WorkflowRequest(session, workflow, "write the pilot", decision)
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

	req := WorkflowRequest(entity.Session{}, entity.Context{}, "", Decision{})
	for _, key := range []string{"message", "series_id", "episode_number", "run_id", "decision", "target_type", "target_id", "edit_instruction", "session_token"} {
		if _, ok := req.Payload[key]; ok {
			t.Fatalf("Payload unexpectedly contains %q", key)
		}
	}
}
