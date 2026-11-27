package app

import (
	"context"
	"errors"
	"testing"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

type fakeAuth struct {
	agent entity.Agent
	err   error
}

func (f fakeAuth) Authenticate(context.Context, string) (entity.Agent, error) {
	return f.agent, f.err
}

type fakeRegistry struct {
	tools map[string]entity.Tool
	err   error
}

func (f fakeRegistry) Seed(context.Context, []entity.Tool, map[string][]string, map[string]string) error {
	return nil
}

func (f fakeRegistry) ListGrantedTools(context.Context, string) ([]entity.Tool, error) {
	if f.err != nil {
		return nil, f.err
	}
	result := make([]entity.Tool, 0, len(f.tools))
	for _, item := range f.tools {
		result = append(result, item)
	}
	return result, nil
}

func (f fakeRegistry) GetGrantedTool(_ context.Context, _ string, name string) (entity.Tool, error) {
	if f.err != nil {
		return entity.Tool{}, f.err
	}
	item, ok := f.tools[name]
	if !ok {
		return entity.Tool{}, entity.ErrDenied
	}
	return item, nil
}

type fakeStore struct {
	call    entity.ToolCall
	result  map[string]any
	err     error
	invoked bool
}

func (f *fakeStore) Execute(_ context.Context, call entity.ToolCall, _ entity.Tool) (map[string]any, error) {
	f.call = call
	f.invoked = true
	return f.result, f.err
}

type fakeAudit struct {
	records []entity.Audit
}

func (f *fakeAudit) Record(_ context.Context, audit entity.Audit) error {
	f.records = append(f.records, audit)
	return nil
}

func testTool() entity.Tool {
	return entity.Tool{
		Name:          "series.get",
		Entity:        "series",
		Action:        "get",
		AccessMode:    entity.AccessRead,
		RequiredScope: []string{"user_id", "series_id"},
	}
}

const testUser = "11111111-1111-4111-8111-111111111111"
const testSeries = "22222222-2222-4222-8222-222222222222"

func TestInitializeRequiresAgentCredential(t *testing.T) {
	service := NewService(fakeAuth{err: entity.ErrUnauthorized}, fakeRegistry{}, &fakeStore{}, &fakeAudit{})
	if _, err := service.Initialize(context.Background(), "", entity.InitializeRequest{}); !errors.Is(err, entity.ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
}

func TestInitializeReturnsSession(t *testing.T) {
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1", Name: entity.AgentOrchestrator}}, fakeRegistry{}, &fakeStore{}, &fakeAudit{})
	result, err := service.Initialize(context.Background(), "key", entity.InitializeRequest{})
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if result.SessionID == "" || result.ServerInfo["name"] != "mcp-db" {
		t.Fatalf("unexpected initialize result: %+v", result)
	}
}

func TestToolSpecsOnlyIncludesGrantedScopes(t *testing.T) {
	registry := fakeRegistry{tools: map[string]entity.Tool{"series.get": testTool()}}
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1"}}, registry, &fakeStore{}, &fakeAudit{})
	specs, err := service.ToolSpecs(context.Background(), "key")
	if err != nil {
		t.Fatalf("tool specs: %v", err)
	}
	if len(specs) != 1 || specs[0].Name != "series.get" {
		t.Fatalf("unexpected specs: %+v", specs)
	}
	required, ok := specs[0].InputSchema["required"].([]string)
	if !ok || len(required) != 2 {
		t.Fatalf("expected two required scope fields, got %+v", specs[0].InputSchema["required"])
	}
}

func TestCallToolSuccessIsAudited(t *testing.T) {
	registry := fakeRegistry{tools: map[string]entity.Tool{"series.get": testTool()}}
	store := &fakeStore{result: map[string]any{"id": testSeries}}
	audit := &fakeAudit{}
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1"}}, registry, store, audit)
	result, err := service.CallTool(context.Background(), "key", "series.get", map[string]any{
		"user_id": testUser, "series_id": testSeries,
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if result["id"] != testSeries || store.call.UserID != testUser {
		t.Fatalf("unexpected result/call: %+v %+v", result, store.call)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "ok" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}

func TestCallToolDeniedAndAudited(t *testing.T) {
	registry := fakeRegistry{tools: map[string]entity.Tool{}}
	audit := &fakeAudit{}
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1"}}, registry, &fakeStore{}, audit)
	_, err := service.CallTool(context.Background(), "key", "series.update", map[string]any{
		"user_id": testUser, "series_id": testSeries,
	})
	if !errors.Is(err, entity.ErrDenied) {
		t.Fatalf("expected denied, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "denied" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}

func TestCallToolInvalidScopeAudited(t *testing.T) {
	registry := fakeRegistry{tools: map[string]entity.Tool{"series.get": testTool()}}
	audit := &fakeAudit{}
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1"}}, registry, &fakeStore{}, audit)
	_, err := service.CallTool(context.Background(), "key", "series.get", map[string]any{"user_id": testUser})
	if code := entity.FromError(err).Code; code != "invalid_scope" {
		t.Fatalf("expected invalid_scope, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "invalid_scope" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}

func TestCallToolNotFoundAudited(t *testing.T) {
	registry := fakeRegistry{tools: map[string]entity.Tool{"series.get": testTool()}}
	audit := &fakeAudit{}
	store := &fakeStore{err: entity.ErrNotFound}
	service := NewService(fakeAuth{agent: entity.Agent{ID: "agent-1"}}, registry, store, audit)
	_, err := service.CallTool(context.Background(), "key", "series.get", map[string]any{
		"user_id": testUser, "series_id": testSeries,
	})
	if code := entity.FromError(err).Code; code != "not_found" {
		t.Fatalf("expected not_found, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].Outcome != "not_found" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}

func TestCallToolAuthFailureAuditedWithoutAgent(t *testing.T) {
	audit := &fakeAudit{}
	service := NewService(fakeAuth{err: entity.ErrUnauthorized}, fakeRegistry{}, &fakeStore{}, audit)
	_, err := service.CallTool(context.Background(), "", "series.get", map[string]any{})
	if code := entity.FromError(err).Code; code != "unauthorized" {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if len(audit.records) != 1 || audit.records[0].AgentID != "" || audit.records[0].Outcome != "error" {
		t.Fatalf("unexpected audit records: %+v", audit.records)
	}
}
