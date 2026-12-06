package app

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/api-gateway/internal/domain/entity"
)

type fakeAuth struct {
	loginCalls   int
	refreshCalls int
	verifyCalls  int
	logoutCalls  int
	identity     entity.Identity
	err          error
	result       entity.AuthResult
}

func (f *fakeAuth) Login(context.Context, string, string) (entity.AuthResult, error) {
	f.loginCalls++
	return f.result, f.err
}

func (f *fakeAuth) Refresh(context.Context, string) (entity.AuthResult, error) {
	f.refreshCalls++
	return f.result, f.err
}

func (f *fakeAuth) VerifySession(context.Context, string, string) (entity.Identity, error) {
	f.verifyCalls++
	return f.identity, f.err
}

func (f *fakeAuth) Logout(context.Context, string, string) error {
	f.logoutCalls++
	return f.err
}

type fakeOrchestrator struct {
	calls int
	req   entity.WorkflowRequest
	resp  entity.Response
	err   error
}

func (f *fakeOrchestrator) HandleWorkflow(_ context.Context, req entity.WorkflowRequest) (entity.Response, error) {
	f.calls++
	f.req = req
	return f.resp, f.err
}

func validAuthResult() entity.AuthResult {
	return entity.AuthResult{
		AccessToken:  "access",
		RefreshToken: "refresh",
		ExpiresIn:    900,
		User:         entity.User{ID: "user-1", Username: "alice", Role: "user"},
	}
}

func workflowRequest() entity.Request {
	return entity.Request{
		ClientType:   entity.ClientTypeCLI,
		Action:       entity.ActionWorkflow,
		SessionToken: "session",
		Payload: map[string]any{
			"message":   "write the pilot",
			"series_id": "series-1",
			"user_id":   "attacker",
			"password":  "secret",
		},
	}
}

func TestRouterLoginUsesAuthServerOnly(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{result: validAuthResult()}
	orchestrator := &fakeOrchestrator{}
	router := New(auth, orchestrator)

	resp, err := router.Handle(context.Background(), entity.Request{
		ClientType: entity.ClientTypeCLI,
		Action:     entity.ActionLogin,
		Payload:    map[string]any{"username": "alice", "password": "password"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusCompleted || resp.AccessToken != "access" || resp.UserID != "user-1" {
		t.Fatalf("response = %+v", resp)
	}
	if auth.loginCalls != 1 || orchestrator.calls != 0 {
		t.Fatalf("auth calls = %d, orchestrator calls = %d", auth.loginCalls, orchestrator.calls)
	}
}

func TestRouterWorkflowWithoutSessionFailsClosed(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{}
	orchestrator := &fakeOrchestrator{}
	router := New(auth, orchestrator)

	req := workflowRequest()
	req.SessionToken = ""
	resp, err := router.Handle(context.Background(), req)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusAuthRequired {
		t.Fatalf("status = %q, want auth_required", resp.Status)
	}
	if auth.verifyCalls != 0 || orchestrator.calls != 0 {
		t.Fatal("downstream services were called without a session")
	}
}

func TestRouterWorkflowInjectsVerifiedIdentity(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{identity: entity.Identity{
		UserID:  "user-1",
		Allowed: true,
		Role:    "user",
	}}
	orchestrator := &fakeOrchestrator{resp: entity.Response{
		Status:  entity.StatusAwaitingConfirmation,
		Message: "Review the draft.",
		UserID:  "attacker",
	}}
	router := New(auth, orchestrator)

	resp, err := router.Handle(context.Background(), workflowRequest())
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusAwaitingConfirmation || resp.UserID != "user-1" {
		t.Fatalf("response = %+v", resp)
	}
	if auth.verifyCalls != 1 || orchestrator.calls != 1 {
		t.Fatalf("auth calls = %d, orchestrator calls = %d", auth.verifyCalls, orchestrator.calls)
	}
	if orchestrator.req.UserID != "user-1" {
		t.Fatalf("forwarded user_id = %q", orchestrator.req.UserID)
	}
	for _, key := range []string{"password", "session_token"} {
		if _, ok := orchestrator.req.Payload[key]; ok {
			t.Fatalf("forwarded payload contains protected field %q", key)
		}
	}
	if orchestrator.req.Payload["user_id"] != "user-1" {
		t.Fatalf("forwarded user_id = %v, want verified user-1", orchestrator.req.Payload["user_id"])
	}
	if orchestrator.req.Payload["message"] != "write the pilot" || orchestrator.req.Payload["series_id"] != "series-1" {
		t.Fatalf("forwarded payload = %+v", orchestrator.req.Payload)
	}
}

func TestRouterPreservesConversationRoles(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{identity: entity.Identity{UserID: "user-1", Allowed: true, Role: "user"}}
	orchestrator := &fakeOrchestrator{}
	router := New(auth, orchestrator)

	req := entity.Request{
		ClientType:   entity.ClientTypeCLI,
		Action:       entity.ActionWorkflow,
		SessionToken: "session",
		Payload: map[string]any{
			"message": "The series is about teaching English",
			"messages": []any{
				map[string]any{"role": "user", "content": "Start a series"},
				map[string]any{"role": "assistant", "content": "What should we call the series?"},
			},
		},
	}
	if _, err := router.Handle(context.Background(), req); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	messages, ok := orchestrator.req.Payload["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %#v, want 2 entries", orchestrator.req.Payload["messages"])
	}
	for i, wantRole := range []string{"user", "assistant"} {
		message, ok := messages[i].(map[string]any)
		if !ok {
			t.Fatalf("message %d = %#v", i, messages[i])
		}
		if message["role"] != wantRole {
			t.Fatalf("message %d role = %v, want %q", i, message["role"], wantRole)
		}
		if message["content"] == "" {
			t.Fatalf("message %d content is empty", i)
		}
	}
}

func TestRouterStopsOnVerificationFailure(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{err: entity.ErrAuthRequired}
	orchestrator := &fakeOrchestrator{}
	router := New(auth, orchestrator)

	resp, err := router.Handle(context.Background(), workflowRequest())
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusAuthRequired {
		t.Fatalf("status = %q", resp.Status)
	}
	if orchestrator.calls != 0 {
		t.Fatal("orchestrator was called after failed verification")
	}
}

func TestRouterDeniesMissingPermission(t *testing.T) {
	t.Parallel()
	auth := &fakeAuth{identity: entity.Identity{UserID: "user-1", Allowed: false}}
	orchestrator := &fakeOrchestrator{}
	router := New(auth, orchestrator)

	resp, err := router.Handle(context.Background(), workflowRequest())
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusError || resp.ErrorCode != "permission_denied" {
		t.Fatalf("response = %+v", resp)
	}
	if orchestrator.calls != 0 {
		t.Fatal("orchestrator was called without permission")
	}
}

func TestRouterInvalidRequest(t *testing.T) {
	t.Parallel()
	router := New(&fakeAuth{}, &fakeOrchestrator{})

	resp, err := router.Handle(context.Background(), entity.Request{ClientType: "mobile", Action: "workflow"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp.Status != entity.StatusError || resp.ErrorCode != "invalid_request" {
		t.Fatalf("response = %+v", resp)
	}
}
