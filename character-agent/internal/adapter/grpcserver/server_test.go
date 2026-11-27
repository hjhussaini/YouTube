package grpcserver

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/character-agent/pkg/contract"
	"google.golang.org/protobuf/types/known/structpb"
)

type stubService struct {
	result entity.Result
	task   entity.Task
}

func (s *stubService) Handle(_ context.Context, task entity.Task) entity.Result {
	s.task = task
	return s.result
}

func TestHandleTaskEncodesResult(t *testing.T) {
	t.Parallel()

	service := &stubService{result: entity.Result{
		UserID: "user-1", CharacterID: "character-1", CharacterVersion: 2, Name: "Nova",
		Status:      entity.StatusAwaitingConfirmation,
		Profile:     map[string]any{"age": "12"},
		Accessories: []entity.Accessory{{Name: "Compass", IsSignature: true}},
	}}
	server := New(service, nil)
	request, err := structpb.NewStruct(map[string]any{
		"user_id": "user-1", "task": entity.TaskDefineCharacter, "character_brief": "brief",
	})
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	response, err := server.HandleTask(context.Background(), request)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	fields := response.AsMap()
	if fields["status"] != entity.StatusAwaitingConfirmation {
		t.Fatalf("status = %v", fields["status"])
	}
	if fields["character_version"] != float64(2) {
		t.Fatalf("version = %v", fields["character_version"])
	}
	if service.task.Name != entity.TaskDefineCharacter {
		t.Fatalf("task = %q", service.task.Name)
	}
}

func TestServiceDescUsesA2ANames(t *testing.T) {
	t.Parallel()

	desc := New(&stubService{}, nil).ServiceDesc()
	if desc.ServiceName != contract.ServiceName {
		t.Fatalf("service = %q", desc.ServiceName)
	}
	if len(desc.Methods) != 1 || desc.Methods[0].MethodName != contract.HandleTaskRPC {
		t.Fatalf("methods = %+v", desc.Methods)
	}
}
