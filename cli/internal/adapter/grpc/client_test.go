package grpc

import (
	"errors"
	"testing"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDecodeResponse(t *testing.T) {
	t.Parallel()

	resp := decodeResponse(map[string]any{
		"status":         "awaiting_confirmation",
		"message":        "Review the outline.",
		"series_id":      "series-1",
		"target_type":    "outline",
		"target_id":      "artifact-1",
		"episode_number": float64(3),
		"user":           map[string]any{"id": "user-1", "username": "alice"},
		"expires_in":     float64(600),
		"next_actions":   []any{"approve", map[string]any{"label": "edit"}},
		"artifacts":      []any{map[string]any{"id": "artifact-1", "type": "outline", "title": "Pilot", "content": "story text"}},
		"conflicts":      []any{map[string]any{"id": "conflict-1", "severity": "high", "description": "canon mismatch"}},
		"tasks":          []any{map[string]any{"id": "task-1", "agent": "story", "task": "write", "status": "done", "attempts": float64(1)}},
	})

	if resp.Status != entity.StatusAwaitingConfirmation || resp.Message != "Review the outline." {
		t.Fatalf("response = %+v", resp)
	}
	if resp.User.ID != "user-1" || resp.User.Username != "alice" {
		t.Fatalf("user = %+v", resp.User)
	}
	if resp.SeriesID != "series-1" || resp.EpisodeNumber != 3 || resp.TargetID != "artifact-1" {
		t.Fatalf("context = %+v", resp)
	}
	if resp.ExpiresIn != 600 {
		t.Fatalf("ExpiresIn = %d, want 600", resp.ExpiresIn)
	}
	if len(resp.Artifacts) != 1 || resp.Artifacts[0].Content != "story text" {
		t.Fatalf("artifacts = %+v", resp.Artifacts)
	}
	if len(resp.Conflicts) != 1 || resp.Conflicts[0].Severity != "high" {
		t.Fatalf("conflicts = %+v", resp.Conflicts)
	}
	if len(resp.Tasks) != 1 || resp.Tasks[0].Agent != "story" {
		t.Fatalf("tasks = %+v", resp.Tasks)
	}
	if len(resp.NextActions) != 2 || resp.NextActions[1] != "edit" {
		t.Fatalf("next actions = %+v", resp.NextActions)
	}
}

func TestEncodeRequestNestsPayload(t *testing.T) {
	t.Parallel()

	wire, err := encodeRequest(entity.GatewayRequest{
		ClientType:   entity.ClientTypeCLI,
		Action:       entity.ActionLogin,
		SessionToken: "session",
		Payload: map[string]any{
			"username":      "alice",
			"password":      "secret",
			"session_token": "spoofed",
			"client_type":   "web",
			"action":        "workflow",
		},
	})
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}
	fields := wire.AsMap()
	if fields["client_type"] != entity.ClientTypeCLI || fields["action"] != entity.ActionLogin {
		t.Fatalf("fields = %+v", fields)
	}
	payload, ok := fields["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %#v, want nested map", fields["payload"])
	}
	if payload["username"] != "alice" || payload["password"] != "secret" {
		t.Fatalf("payload = %+v", payload)
	}
	for _, key := range []string{"session_token", "client_type", "action"} {
		if _, ok := payload[key]; ok {
			t.Fatalf("payload contains protected field %q", key)
		}
	}
}

func TestMapGRPCError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		code codes.Code
		want error
	}{
		{code: codes.Unauthenticated, want: entity.ErrAuthRequired},
		{code: codes.Unavailable, want: entity.ErrNetwork},
		{code: codes.InvalidArgument, want: entity.ErrProtocol},
	}
	for _, test := range tests {
		got := mapGRPCError(status.Error(test.code, "details"))
		if !errors.Is(got, test.want) {
			t.Fatalf("mapGRPCError(%s) = %v, want %v", test.code, got, test.want)
		}
	}
}
