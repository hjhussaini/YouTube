// Package history persists the local transcript with restricted permissions.
package history

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

// Store is a file-backed HistoryStore.
type Store struct {
	path string
}

// New creates a Store at path.
func New(path string) *Store {
	return &Store{path: path}
}

// Append writes one transcript message as JSON lines.
func (s *Store) Append(ctx context.Context, message entity.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create history directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("secure history directory: %w", err)
	}
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode history message: %w", err)
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()
	if err := file.Chmod(0o600); err != nil {
		return fmt.Errorf("secure history: %w", err)
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write history message: %w", err)
	}
	return nil
}

// Recent returns the last limit transcript messages.
func (s *Store) Recent(ctx context.Context, limit int) ([]entity.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, nil
	}
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()

	messages := make([]entity.Message, 0, limit)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var message entity.Message
		if err := json.Unmarshal(line, &message); err != nil {
			continue
		}
		messages = append(messages, message)
		if len(messages) > limit {
			copy(messages, messages[len(messages)-limit:])
			messages = messages[:limit]
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read history: %w", err)
	}
	return messages, nil
}

// Clear removes the local transcript file.
func (s *Store) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("remove history: %w", err)
	}
	return nil
}
