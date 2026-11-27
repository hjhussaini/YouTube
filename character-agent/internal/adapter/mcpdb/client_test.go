package mcpdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

func TestCallInjectsScopeAndDecodesResult(t *testing.T) {
	t.Parallel()

	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		var request struct {
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		received = request.Params.Arguments
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"id":"character-1","name":"Nova","status":"draft"},"isError":false}}`))
	}))
	defer server.Close()

	client := New(Options{Endpoint: server.URL, Token: "test-key"})
	row, err := client.call(context.Background(), "user-1", "characters.create", map[string]any{"name": "Nova"})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if row["id"] != "character-1" {
		t.Fatalf("id = %v", row["id"])
	}
	if received["user_id"] != "user-1" {
		t.Fatalf("user_id = %v", received["user_id"])
	}
}

func TestCallMapsToolErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want error
	}{
		{
			name: "not found",
			body: `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"structuredContent":{"code":"not_found"}}}`,
			want: entity.ErrNotFound,
		},
		{
			name: "forbidden",
			body: `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"structuredContent":{"code":"forbidden"}}}`,
			want: entity.ErrInvalidRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			client := New(Options{Endpoint: server.URL})
			_, err := client.call(context.Background(), "user-1", "characters.get", nil)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}
