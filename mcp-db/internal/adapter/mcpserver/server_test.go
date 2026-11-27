package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/app"
	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

type fakeService struct {
	initializeResult entity.InitializeResult
	specs            []app.ToolSpec
	result           map[string]any
	err              error
}

func (f *fakeService) Initialize(context.Context, string, entity.InitializeRequest) (entity.InitializeResult, error) {
	if f.err != nil {
		return entity.InitializeResult{}, f.err
	}
	return f.initializeResult, nil
}

func (f *fakeService) ToolSpecs(context.Context, string) ([]app.ToolSpec, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.specs, nil
}

func (f *fakeService) CallTool(context.Context, string, string, map[string]any) (map[string]any, error) {
	return f.result, f.err
}

func post(t *testing.T, handler http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response
}

func TestInitializeReturnsSessionHeader(t *testing.T) {
	handler := New(&fakeService{initializeResult: entity.InitializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities:    map[string]any{"tools": map[string]any{}},
		ServerInfo:      map[string]any{"name": "mcp-db", "version": "1.0.0"},
		SessionID:       "session-1",
	}}, time.Second, nil)
	recorder := post(t, handler, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		map[string]string{"Authorization": "Bearer key"})
	if recorder.Header().Get("Mcp-Session-Id") != "session-1" {
		t.Fatalf("missing session header: %v", recorder.Header())
	}
	response := decode(t, recorder)
	if response["error"] != nil {
		t.Fatalf("unexpected error: %+v", response)
	}
}

func TestToolsListOnlyReturnsProvidedTools(t *testing.T) {
	handler := New(&fakeService{specs: []app.ToolSpec{{Name: "series.get", InputSchema: map[string]any{"type": "object"}}}}, time.Second, nil)
	recorder := post(t, handler, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`,
		map[string]string{"X-Agent-Credential": "key"})
	response := decode(t, recorder)
	result, ok := response["result"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected response: %+v", response)
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("unexpected tools: %+v", result["tools"])
	}
}

func TestToolsCallSuccessAndError(t *testing.T) {
	success := New(&fakeService{result: map[string]any{"ok": true}}, time.Second, nil)
	recorder := post(t, success, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"series.get","arguments":{"user_id":"u"}}}`,
		map[string]string{"Authorization": "Bearer key"})
	response := decode(t, recorder)
	result := response["result"].(map[string]any)
	if result["isError"] != false || result["structuredContent"] == nil {
		t.Fatalf("unexpected success result: %+v", result)
	}

	failure := New(&fakeService{err: entity.ErrForbidden}, time.Second, nil)
	recorder = post(t, failure, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"series.get","arguments":{}}}`,
		map[string]string{"Authorization": "Bearer key"})
	response = decode(t, recorder)
	result = response["result"].(map[string]any)
	if result["isError"] != true {
		t.Fatalf("expected tool error: %+v", result)
	}
	structured := result["structuredContent"].(map[string]any)
	if structured["code"] != "forbidden" {
		t.Fatalf("unexpected error code: %+v", structured)
	}
}

func TestRejectsNonPost(t *testing.T) {
	handler := New(&fakeService{}, time.Second, nil)
	req := httptest.NewRequest(http.MethodGet, "/mcp", bytes.NewReader(nil))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", recorder.Code)
	}
}
