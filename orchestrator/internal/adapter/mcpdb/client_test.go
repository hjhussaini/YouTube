package mcpdb

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
)

func TestDecodeRPCFormats(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantResult  string
	}{
		{
			name:        "json",
			contentType: "application/json",
			body:        `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"id":"run-1"}}}`,
			wantResult:  "run-1",
		},
		{
			name:        "server sent events",
			contentType: "text/event-stream",
			body:        "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"structuredContent\":{\"id\":\"run-2\"}}}\n\n",
			wantResult:  "run-2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rpc, err := decodeRPC(tt.contentType, strings.NewReader(tt.body))
			if err != nil {
				t.Fatalf("decodeRPC returned error: %v", err)
			}
			result, err := decodeToolResult(rpc.Result)
			if err != nil {
				t.Fatalf("decodeToolResult returned error: %v", err)
			}
			if got := textField(result.StructuredContent, "id"); got != tt.wantResult {
				t.Fatalf("id = %q, want %q", got, tt.wantResult)
			}
		})
	}
}

func TestDecodeToolResultFromText(t *testing.T) {
	result, err := decodeToolResult([]byte(`{"content":[{"type":"text","text":"{\"id\":\"series-1\"}"}],"isError":false}`))
	if err != nil {
		t.Fatalf("decodeToolResult returned error: %v", err)
	}
	if got := textField(result.StructuredContent, "id"); got != "series-1" {
		t.Fatalf("id = %q, want series-1", got)
	}
}

func TestToolErrorMapping(t *testing.T) {
	tests := []struct {
		code string
		want error
	}{
		{code: "not_found", want: entity.ErrNotFound},
		{code: "invalid_scope", want: entity.ErrInvalidRequest},
		{code: "error", want: entity.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			if err := toolError(tt.code); !errors.Is(err, tt.want) {
				t.Fatalf("toolError(%q) = %v, want %v", tt.code, err, tt.want)
			}
		})
	}
}

func TestCallRequiresVerifiedScope(t *testing.T) {
	client := New(Options{Endpoint: "http://mcp-db/mcp"})
	_, err := client.call(context.Background(), "", "workflow_runs.list", nil)
	if !errors.Is(err, entity.ErrInvalidRequest) {
		t.Fatalf("call error = %v, want invalid request", err)
	}
}
