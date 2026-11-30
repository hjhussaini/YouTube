package app

import (
	"strings"
	"testing"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

func TestSanitizeRemovesControlCharacters(t *testing.T) {
	t.Parallel()

	got := Sanitize("hello\x1b[31m\nworld\x00")
	if strings.ContainsRune(got, '\x1b') || strings.ContainsRune(got, '\x00') {
		t.Fatalf("Sanitize left control characters: %q", got)
	}
	if !strings.Contains(got, "hello[31m\nworld") {
		t.Fatalf("Sanitize returned %q", got)
	}
}

func TestFormatResponseRedactsSecretsInRawMode(t *testing.T) {
	t.Parallel()

	resp := entity.GatewayResponse{Raw: map[string]any{
		"status":       "completed",
		"access_token": "super-secret",
		"nested":       map[string]any{"password": "hunter2"},
	}}
	got := FormatResponse(resp, true)
	if strings.Contains(got, "super-secret") || strings.Contains(got, "hunter2") {
		t.Fatalf("raw response leaked secrets: %s", got)
	}
	if !strings.Contains(got, "[redacted]") {
		t.Fatalf("raw response did not redact secrets: %s", got)
	}
}

func TestFormatResponseKeepsConversationHuman(t *testing.T) {
	t.Parallel()

	resp := entity.GatewayResponse{
		Status:  entity.StatusCompleted,
		Message: "Hey! Good to see you.",
		UserID:  "7fa1ec90-0000-0000-0000-000000000000",
	}
	got := FormatResponse(resp, false)
	if !strings.Contains(got, "assistant: Hey! Good to see you.") {
		t.Fatalf("FormatResponse missing conversational reply: %s", got)
	}
	if strings.Contains(got, "ids:") {
		t.Fatalf("conversational reply leaked technical ids: %s", got)
	}
}

func TestFormatResponseShowsConfirmationHint(t *testing.T) {
	t.Parallel()

	resp := entity.GatewayResponse{
		Status:    entity.StatusAwaitingConfirmation,
		Message:   "Review the outline.",
		Artifacts: []entity.Artifact{{ID: "a-1", Type: "outline", Title: "Episode 1"}},
	}
	got := FormatResponse(resp, false)
	for _, want := range []string{"awaiting confirmation", "Review the outline.", "/approve", "/edit", "/reject"} {
		if !strings.Contains(got, want) {
			t.Fatalf("FormatResponse missing %q: %s", want, got)
		}
	}
}
