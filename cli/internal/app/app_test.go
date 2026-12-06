package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

type scriptInput struct {
	mu    sync.Mutex
	lines []string
}

func (i *scriptInput) ReadLine(_ context.Context, _ string, _ bool) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.lines) == 0 {
		return "", io.EOF
	}
	line := i.lines[0]
	i.lines = i.lines[1:]
	return line, nil
}

type bufferOutput struct {
	mu     sync.Mutex
	buffer strings.Builder
}

func (o *bufferOutput) Print(_ context.Context, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fmt.Fprint(&o.buffer, args...)
}

func (o *bufferOutput) Printf(_ context.Context, format string, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fmt.Fprintf(&o.buffer, format, args...)
}

func (o *bufferOutput) Println(_ context.Context, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fmt.Fprintln(&o.buffer, args...)
}

func (o *bufferOutput) IsInteractive(_ context.Context) bool { return false }

func (o *bufferOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.String()
}

type memorySessions struct {
	mu      sync.Mutex
	session entity.Session
}

func (s *memorySessions) Load(_ context.Context) (entity.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session, nil
}

func (s *memorySessions) Save(_ context.Context, session entity.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = session
	return nil
}

func (s *memorySessions) Clear(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = entity.Session{}
	return nil
}

type memoryHistory struct {
	mu       sync.Mutex
	messages []entity.Message
}

func (h *memoryHistory) Append(_ context.Context, message entity.Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messages = append(h.messages, message)
	return nil
}

func (h *memoryHistory) Recent(_ context.Context, limit int) ([]entity.Message, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.messages) <= limit {
		return append([]entity.Message(nil), h.messages...), nil
	}
	return append([]entity.Message(nil), h.messages[len(h.messages)-limit:]...), nil
}

func (h *memoryHistory) Clear(_ context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messages = nil
	return nil
}

type fakeGateway struct {
	mu       sync.Mutex
	requests []entity.GatewayRequest
	handle   func(int, entity.GatewayRequest) (entity.GatewayResponse, error)
}

func (g *fakeGateway) HandleRequest(_ context.Context, req entity.GatewayRequest) (entity.GatewayResponse, error) {
	g.mu.Lock()
	g.requests = append(g.requests, req)
	index := len(g.requests) - 1
	g.mu.Unlock()
	return g.handle(index, req)
}

func TestRunLoginWorkflowAndApproval(t *testing.T) {
	t.Parallel()

	gateway := &fakeGateway{}
	gateway.handle = func(index int, req entity.GatewayRequest) (entity.GatewayResponse, error) {
		switch req.Action {
		case entity.ActionLogin:
			return entity.GatewayResponse{
				Status:       entity.StatusCompleted,
				AccessToken:  "token-1",
				RefreshToken: "refresh-1",
				ExpiresIn:    3600,
				User:         entity.User{ID: "user-1", Username: "alice"},
			}, nil
		case entity.ActionWorkflow:
			if index == 1 {
				return entity.GatewayResponse{
					Status:  entity.StatusAwaitingConfirmation,
					Message: "Review the outline.",
					Artifacts: []entity.Artifact{{
						ID:    "artifact-1",
						Type:  "outline",
						Title: "Pilot outline",
					}},
				}, nil
			}
			return entity.GatewayResponse{Status: entity.StatusCompleted, Message: "Approved.", SeriesID: "series-1"}, nil
		default:
			return entity.GatewayResponse{}, fmt.Errorf("unexpected action %q", req.Action)
		}
	}

	input := &scriptInput{lines: []string{"alice", "secret", "write the pilot", "/approve", "/quit"}}
	output := &bufferOutput{}
	sessions := &memorySessions{}
	history := &memoryHistory{}
	cli := New(Dependencies{Gateway: gateway, Sessions: sessions, History: history, Input: input, Output: output})

	err := cli.Run(context.Background())
	if !errors.Is(err, entity.ErrQuit) {
		t.Fatalf("Run error = %v, want ErrQuit", err)
	}
	session, err := sessions.Load(context.Background())
	if err != nil {
		t.Fatalf("Load session: %v", err)
	}
	if session.AccessToken != "token-1" || session.User.Username != "alice" {
		t.Fatalf("saved session = %+v", session)
	}
	for _, want := range []string{"Signed in as alice", "Review the outline.", "Approved."} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("output missing %q: %s", want, output.String())
		}
	}
	if len(gateway.requests) != 3 {
		t.Fatalf("gateway requests = %d, want 3", len(gateway.requests))
	}
	approval := gateway.requests[2]
	if approval.Payload["decision"] != "approve" || approval.Payload["target_id"] != "artifact-1" {
		t.Fatalf("approval payload = %+v", approval.Payload)
	}
	messages, ok := approval.Payload["messages"].([]any)
	if !ok || len(messages) < 2 {
		t.Fatalf("approval payload messages = %#v, want prior conversation", approval.Payload["messages"])
	}
	if len(history.messages) == 0 {
		t.Fatal("history is empty")
	}
}

func TestRunSendsPersistedConversationToBackend(t *testing.T) {
	t.Parallel()

	gateway := &fakeGateway{}
	gateway.handle = func(_ int, req entity.GatewayRequest) (entity.GatewayResponse, error) {
		if req.Action != entity.ActionWorkflow {
			return entity.GatewayResponse{}, fmt.Errorf("unexpected action %q", req.Action)
		}
		return entity.GatewayResponse{Status: entity.StatusCompleted, Message: "ok"}, nil
	}

	sessions := &memorySessions{session: entity.Session{
		AccessToken:  "token-1",
		RefreshToken: "refresh-1",
		ExpiresAt:    time.Now().Add(time.Hour),
		User:         entity.User{ID: "user-1", Username: "alice"},
	}}
	history := &memoryHistory{messages: []entity.Message{
		{Role: "you", Content: "who are you?"},
		{Role: "assistant", Content: "I'm your creative assistant."},
	}}
	input := &scriptInput{lines: []string{"start a series", "/quit"}}
	cli := New(Dependencies{Gateway: gateway, Sessions: sessions, History: history, Input: input, Output: &bufferOutput{}})

	if err := cli.Run(context.Background()); !errors.Is(err, entity.ErrQuit) {
		t.Fatalf("Run error = %v, want ErrQuit", err)
	}
	if len(gateway.requests) != 1 {
		t.Fatalf("gateway requests = %d, want 1", len(gateway.requests))
	}
	messages, ok := gateway.requests[0].Payload["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %#v, want persisted conversation", gateway.requests[0].Payload["messages"])
	}
}

func TestWorkflowRefreshesOnceOnAuthRequired(t *testing.T) {
	t.Parallel()

	gateway := &fakeGateway{}
	gateway.handle = func(index int, req entity.GatewayRequest) (entity.GatewayResponse, error) {
		switch req.Action {
		case entity.ActionWorkflow:
			if index == 0 {
				return entity.GatewayResponse{Status: entity.StatusAuthRequired}, nil
			}
			return entity.GatewayResponse{Status: entity.StatusCompleted, Message: "done"}, nil
		case entity.ActionRefresh:
			return entity.GatewayResponse{
				Status:       entity.StatusCompleted,
				AccessToken:  "token-2",
				RefreshToken: "refresh-2",
				ExpiresIn:    3600,
				User:         entity.User{ID: "user-1"},
			}, nil
		default:
			return entity.GatewayResponse{}, fmt.Errorf("unexpected action %q", req.Action)
		}
	}

	sessions := &memorySessions{session: entity.Session{
		AccessToken:  "token-1",
		RefreshToken: "refresh-1",
		ExpiresAt:    time.Now().Add(time.Hour),
		User:         entity.User{ID: "user-1"},
	}}
	output := &bufferOutput{}
	cli := New(Dependencies{Gateway: gateway, Sessions: sessions, Input: &scriptInput{}, Output: output})
	cli.state.session = sessions.session

	req := AuthRequest(entity.ActionWorkflow, sessions.session, map[string]any{"message": "write"})
	resp, err := cli.workflow(context.Background(), req)
	if err != nil {
		t.Fatalf("workflow: %v", err)
	}
	if resp.Status != entity.StatusCompleted {
		t.Fatalf("status = %q, want completed", resp.Status)
	}
	if len(gateway.requests) != 3 {
		t.Fatalf("gateway requests = %d, want 3", len(gateway.requests))
	}
	if gateway.requests[2].SessionToken != "token-2" {
		t.Fatalf("retried with token %q, want token-2", gateway.requests[2].SessionToken)
	}
}
