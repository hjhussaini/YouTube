package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"google.golang.org/protobuf/types/known/structpb"
)

type fakeWorkflow struct {
	request  entity.Request
	response entity.Response
}

func (f *fakeWorkflow) Handle(_ context.Context, req entity.Request) (entity.Response, error) {
	f.request = req
	return f.response, nil
}

func TestHandleRequestDecodesAndEncodesContract(t *testing.T) {
	workflow := &fakeWorkflow{response: entity.Response{
		Status:      entity.StatusAwaitingConfirmation,
		UserID:      "user-1",
		SeriesID:    "series-1",
		RunID:       "run-1",
		TargetType:  entity.TargetStory,
		TargetID:    "story-1",
		Tasks:       []map[string]any{{"task_id": "task-1", "status": "completed"}},
		Artifacts:   []map[string]any{{"target_id": "story-1", "version": 1}},
		NextActions: []string{"/approve story-1"},
	}}
	server := New(workflow, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request, err := structpb.NewStruct(map[string]any{
		"user_id": "user-1",
		"payload": map[string]any{"goal": "produce_episode", "series_id": "series-1"},
	})
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	response, err := server.HandleRequest(context.Background(), request)
	if err != nil {
		t.Fatalf("HandleRequest returned error: %v", err)
	}
	if workflow.request.UserID != "user-1" || workflow.request.Payload["series_id"] != "series-1" {
		t.Fatalf("decoded request = %+v", workflow.request)
	}
	fields := response.AsMap()
	if fields["status"] != entity.StatusAwaitingConfirmation || fields["run_id"] != "run-1" {
		t.Fatalf("response = %+v", fields)
	}
	tasks, ok := fields["tasks"].([]any)
	if !ok || len(tasks) != 1 {
		t.Fatalf("tasks = %+v", fields["tasks"])
	}
}

func TestServiceDescUsesGatewayContract(t *testing.T) {
	server := New(&fakeWorkflow{}, nil)
	desc := server.ServiceDesc()
	if desc.ServiceName != "orchestrator.WorkflowService" || len(desc.Methods) != 1 {
		t.Fatalf("service desc = %+v", desc)
	}
	if desc.Methods[0].MethodName != "HandleRequest" {
		t.Fatalf("method = %q", desc.Methods[0].MethodName)
	}
}
