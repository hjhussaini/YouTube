package a2a

import (
	"context"
	"errors"
	"testing"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestWireFieldsConvertsNestedSlices(t *testing.T) {
	fields := map[string]any{
		"characters": []map[string]any{{"character_id": "char-1"}},
		"user_id":    "user-1",
	}
	wire := wireFields(fields)
	characters, ok := wire["characters"].([]any)
	if !ok || len(characters) != 1 {
		t.Fatalf("characters = %+v", wire["characters"])
	}
	if _, err := structpb.NewStruct(wire); err != nil {
		t.Fatalf("wire fields are not structpb compatible: %v", err)
	}
}

func TestRouterRejectsUnknownAgent(t *testing.T) {
	router := NewRouter(nil)
	_, err := router.Dispatch(context.Background(), entity.Task{Agent: "unknown-agent"})
	if !errors.Is(err, entity.ErrUnavailable) {
		t.Fatalf("Dispatch error = %v, want unavailable", err)
	}
}
