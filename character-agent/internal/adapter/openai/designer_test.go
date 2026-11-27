package openai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

func TestDefineDecodesChatCompletion(t *testing.T) {
	t.Parallel()

	var request chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"name\":\"Nova\",\"role\":\"hero\",\"description\":\"A map maker\",\"summary\":\"Cartographer\",\"profile\":{\"age\":\"12\"},\"accessories\":[{\"name\":\"Compass\",\"category\":\"other\",\"is_signature\":true}]}"}}]}`))
	}))
	defer server.Close()

	designer := New(Options{BaseURL: server.URL, Model: "test-model"})
	design, err := designer.Define(context.Background(), entity.DesignInput{Brief: "a young map maker"})
	if err != nil {
		t.Fatalf("define: %v", err)
	}
	if design.Name != "Nova" || design.Role != "hero" {
		t.Fatalf("design = %+v", design)
	}
	if len(design.Accessories) != 1 || !design.Accessories[0].IsSignature {
		t.Fatalf("accessories = %+v", design.Accessories)
	}
	if request.Model != "test-model" || len(request.Messages) != 2 {
		t.Fatalf("request = %+v", request)
	}
}

func TestChatEndpointNormalizesBaseURL(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://ollama.com/v1":  "https://ollama.com/v1/chat/completions",
		"https://ollama.com/v1/": "https://ollama.com/v1/chat/completions",
		"https://example.test":   "https://example.test/v1/chat/completions",
	}
	for input, want := range tests {
		if got := chatEndpoint(input); got != want {
			t.Fatalf("chatEndpoint(%q) = %q, want %q", input, got, want)
		}
	}
}
