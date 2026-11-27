// Package session persists CLI authentication state with restricted permissions.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

// Store is a file-backed SessionStore.
type Store struct {
	path string
}

// New creates a Store at path.
func New(path string) *Store {
	return &Store{path: path}
}

// Load returns the stored session, or an empty session when no file exists.
func (s *Store) Load(ctx context.Context) (entity.Session, error) {
	if err := ctx.Err(); err != nil {
		return entity.Session{}, err
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return entity.Session{}, nil
	}
	if err != nil {
		return entity.Session{}, fmt.Errorf("read session: %w", err)
	}
	info, err := os.Stat(s.path)
	if err != nil {
		return entity.Session{}, fmt.Errorf("stat session: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return entity.Session{}, fmt.Errorf("%w: session file must be readable only by the current user", entity.ErrProtocol)
	}
	var session entity.Session
	if err := json.Unmarshal(data, &session); err != nil {
		return entity.Session{}, fmt.Errorf("%w: decode session: %w", entity.ErrProtocol, err)
	}
	return session, nil
}

// Save writes the session atomically with 0600 permissions and a 0700 directory.
func (s *Store) Save(ctx context.Context, session entity.Session) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("secure session directory: %w", err)
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".session-*")
	if err != nil {
		return fmt.Errorf("create temporary session: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		removeErr := os.Remove(tmpName)
		if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) && err == nil {
			err = fmt.Errorf("clean up temporary session: %w", removeErr)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("secure temporary session: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary session: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary session: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary session: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace session: %w", err)
	}
	return nil
}

// Clear removes the local session file.
func (s *Store) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("remove session: %w", err)
	}
	return nil
}
