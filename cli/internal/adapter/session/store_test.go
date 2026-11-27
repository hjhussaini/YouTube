package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

func TestStoreSaveLoadAndClear(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "session.json")
	store := New(path)
	want := entity.Session{
		AccessToken:  "token",
		RefreshToken: "refresh",
		ExpiresAt:    time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
		User:         entity.User{ID: "user-1", Username: "alice"},
	}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat session: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session permissions = %o, want 600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("Stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("session dir permissions = %o, want 700", dirInfo.Mode().Perm())
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.AccessToken != want.AccessToken || got.User.ID != want.User.ID || !got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Fatalf("loaded session = %+v, want %+v", got, want)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("session file still exists after Clear: %v", err)
	}
}

func TestStoreRejectsOpenPermissions(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "session.json")
	store := New(path)
	if err := store.Save(entity.Session{AccessToken: "token"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	if _, err := store.Load(); !errors.Is(err, entity.ErrProtocol) {
		t.Fatalf("Load error = %v, want ErrProtocol", err)
	}
}
