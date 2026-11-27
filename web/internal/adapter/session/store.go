// Package session stores encrypted browser session data in memory.
package session

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
	"github.com/SaaS/YouTube/web/internal/domain/usecase"
)

type record struct {
	Ciphertext []byte
	ExpiresAt  time.Time
}

// Store is an encrypted in-memory session store.
type Store struct {
	mu  sync.Mutex
	ttl time.Duration
	aead cipher.AEAD
	data map[string]record
}

var _ usecase.Sessions = (*Store)(nil)

// New creates a session store keyed by a derived AES-256-GCM key.
func New(key string, ttl time.Duration) (*Store, error) {
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("create session cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create session AEAD: %w", err)
	}
	return &Store{ttl: ttl, aead: aead, data: map[string]record{}}, nil
}

// Create stores a new session and returns its cookie ID.
func (s *Store) Create(_ context.Context, session entity.Session) (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	return id, s.Save(context.Background(), id, session)
}

// Get loads and decrypts a session.
func (s *Store) Get(_ context.Context, id string) (entity.Session, error) {
	s.mu.Lock()
	rec, ok := s.data[id]
	if ok && time.Now().After(rec.ExpiresAt) {
		delete(s.data, id)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return entity.Session{}, entity.ErrUnauthorized
	}
	plain, err := s.decrypt(rec.Ciphertext)
	if err != nil {
		return entity.Session{}, entity.ErrUnauthorized
	}
	var session entity.Session
	if err := json.Unmarshal(plain, &session); err != nil {
		return entity.Session{}, entity.ErrUnauthorized
	}
	return session, nil
}

// Save encrypts and stores a session.
func (s *Store) Save(_ context.Context, id string, session entity.Session) error {
	plain, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	ciphertext, err := s.encrypt(plain)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.data[id] = record{Ciphertext: ciphertext, ExpiresAt: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return nil
}

// Delete removes a session.
func (s *Store) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	delete(s.data, id)
	s.mu.Unlock()
	return nil
}

func (s *Store) encrypt(plain []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("read nonce: %w", err)
	}
	return s.aead.Seal(nonce, nonce, plain, nil), nil
}

func (s *Store) decrypt(ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < s.aead.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce := ciphertext[:s.aead.NonceSize()]
	return s.aead.Open(nil, nonce, ciphertext[s.aead.NonceSize():], nil)
}

func randomID() (string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("read session id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
