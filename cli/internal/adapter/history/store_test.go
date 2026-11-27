package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

func TestStoreAppendRecentAndClear(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "history.jsonl")
	store := New(path)
	for i, role := range []string{"you", "assistant"} {
		message := entity.Message{Role: role, Content: role + " message", Time: time.Unix(int64(i), 0)}
		if err := store.Append(message); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat history: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("history permissions = %o, want 600", info.Mode().Perm())
	}
	messages, err := store.Recent(1)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(messages) != 1 || messages[0].Role != "assistant" {
		t.Fatalf("Recent = %+v", messages)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	messages, err = store.Recent(10)
	if err != nil {
		t.Fatalf("Recent after Clear: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("Recent after Clear = %+v", messages)
	}
}
