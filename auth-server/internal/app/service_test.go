package app_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SaaS/YouTube/auth-server/internal/adapter/password"
	"github.com/SaaS/YouTube/auth-server/internal/adapter/token"
	"github.com/SaaS/YouTube/auth-server/internal/app"
	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
)

type memoryStore struct {
	mu       sync.Mutex
	users    map[string]entity.User
	creds    map[string]string
	perms    map[string][]entity.Permission
	sessions map[string]entity.Session
	history  map[string]entity.RefreshHistory
	audits   []entity.Audit
	sequence int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		users:    map[string]entity.User{},
		creds:    map[string]string{},
		perms:    map[string][]entity.Permission{},
		sessions: map[string]entity.Session{},
		history:  map[string]entity.RefreshHistory{},
	}
}

func (s *memoryStore) UserByUsername(_ context.Context, username string) (entity.Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, user := range s.users {
		if strings.EqualFold(user.Username, username) {
			return entity.Credential{User: user, PasswordHash: s.creds[id]}, nil
		}
	}
	return entity.Credential{}, entity.ErrNotFound
}

func (s *memoryStore) UserByID(_ context.Context, userID string) (entity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return entity.User{}, entity.ErrNotFound
	}
	return user, nil
}

func (s *memoryStore) CreateUser(_ context.Context, input entity.UserInput, passwordHash string) (entity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	id := "user-" + itoa(s.sequence)
	role := strings.ToLower(input.Role)
	if role == "" {
		role = entity.RoleUser
	}
	user := entity.User{
		ID:          id,
		Username:    input.Username,
		Email:       input.Email,
		DisplayName: input.DisplayName,
		Role:        role,
		Status:      entity.StatusActive,
	}
	s.users[id] = user
	s.creds[id] = passwordHash
	s.perms[id] = append([]entity.Permission(nil), input.Permissions...)
	return user, nil
}

func (s *memoryStore) UpdateUser(_ context.Context, userID string, update entity.UserUpdate, passwordHash string) (entity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return entity.User{}, entity.ErrNotFound
	}
	if update.Email != "" {
		user.Email = update.Email
	}
	if update.DisplayName != "" {
		user.DisplayName = update.DisplayName
	}
	if update.Status != "" {
		user.Status = update.Status
	}
	if passwordHash != "" {
		s.creds[userID] = passwordHash
	}
	s.users[userID] = user
	return user, nil
}

func (s *memoryStore) DeleteUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[userID]; !ok {
		return entity.ErrNotFound
	}
	delete(s.users, userID)
	delete(s.creds, userID)
	delete(s.perms, userID)
	return nil
}

func (s *memoryStore) SetRole(_ context.Context, userID string, role string) (entity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return entity.User{}, entity.ErrNotFound
	}
	user.Role = role
	s.users[userID] = user
	return user, nil
}

func (s *memoryStore) SetPermissions(_ context.Context, userID string, permissions []entity.Permission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[userID]; !ok {
		return entity.ErrNotFound
	}
	s.perms[userID] = append([]entity.Permission(nil), permissions...)
	return nil
}

func (s *memoryStore) Permissions(_ context.Context, userID string) ([]entity.Permission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]entity.Permission(nil), s.perms[userID]...), nil
}

func (s *memoryStore) ActiveAdminCount(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, user := range s.users {
		if user.Role == entity.RoleAdmin && user.Status == entity.StatusActive {
			count++
		}
	}
	return count, nil
}

func (s *memoryStore) ListUsers(_ context.Context, limit int, offset int) ([]entity.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users := make([]entity.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	if offset >= len(users) {
		return []entity.User{}, nil
	}
	users = users[offset:]
	if limit < len(users) {
		users = users[:limit]
	}
	return users, nil
}

func (s *memoryStore) CreateSession(_ context.Context, session entity.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	session.ID = "session-" + itoa(s.sequence)
	session.CreatedAt = time.Now()
	s.sessions[session.ID] = session
	return nil
}

func (s *memoryStore) SessionByJTI(_ context.Context, jti string) (entity.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range s.sessions {
		if session.JTI == jti {
			return session, nil
		}
	}
	return entity.Session{}, entity.ErrNotFound
}

func (s *memoryStore) SessionByRefreshHash(_ context.Context, hash string) (entity.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range s.sessions {
		if session.RefreshHash == hash {
			return session, nil
		}
	}
	return entity.Session{}, entity.ErrNotFound
}

func (s *memoryStore) RotateSession(_ context.Context, sessionID string, jti string, oldHash string, newHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok || session.RefreshHash != oldHash {
		return entity.ErrNotFound
	}
	s.history[oldHash] = entity.RefreshHistory{Hash: oldHash, SessionID: session.ID, FamilyID: session.FamilyID, ConsumedAt: time.Now()}
	session.JTI = jti
	session.RefreshHash = newHash
	s.sessions[sessionID] = session
	return nil
}

func (s *memoryStore) RevokeSession(_ context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return entity.ErrNotFound
	}
	session.RevokedAt = time.Now()
	s.sessions[sessionID] = session
	return nil
}

func (s *memoryStore) RevokeFamily(_ context.Context, familyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, session := range s.sessions {
		if session.FamilyID == familyID {
			session.RevokedAt = time.Now()
			s.sessions[id] = session
		}
	}
	return nil
}

func (s *memoryStore) RevokeUserSessions(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, session := range s.sessions {
		if session.UserID == userID {
			session.RevokedAt = time.Now()
			s.sessions[id] = session
		}
	}
	return nil
}

func (s *memoryStore) RefreshHistory(_ context.Context, hash string) (entity.RefreshHistory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	history, ok := s.history[hash]
	if !ok {
		return entity.RefreshHistory{}, entity.ErrNotFound
	}
	return history, nil
}

func (s *memoryStore) Audit(_ context.Context, audit entity.Audit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, audit)
	return nil
}

func (s *memoryStore) auditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	actions := make([]string, 0, len(s.audits))
	for _, audit := range s.audits {
		actions = append(actions, audit.Action)
	}
	return actions
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

func testService(t *testing.T, store *memoryStore) (*app.Service, entity.User) {
	t.Helper()
	tokens := testTokens(t)
	hasher := password.New(1024, 1, 1)
	service := app.New(store, tokens, hasher, time.Hour, 10, time.Minute, 5*time.Minute)
	adminHash, err := hasher.Hash(context.Background(), "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := store.CreateUser(context.Background(), entity.UserInput{
		Username: "admin",
		Password: "admin-password",
		Role:     entity.RoleAdmin,
	}, adminHash)
	if err != nil {
		t.Fatal(err)
	}
	return service, admin
}

func testTokens(t *testing.T) *token.Manager {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	tokens, err := token.New(string(privatePEM), "", "test-key", entity.Issuer, entity.Audience, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

func TestLoginRefreshVerifyAndReuseDetection(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	service, admin := testService(t, store)

	result, err := service.Login(ctx, "admin", "admin-password", "127.0.0.1")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.AccessToken == "" || result.RefreshToken == "" || result.User.ID != admin.ID {
		t.Fatalf("unexpected login result: %+v", result)
	}

	identity, err := service.VerifySession(ctx, result.AccessToken, entity.ResourceAdmin)
	if err != nil {
		t.Fatalf("verify admin: %v", err)
	}
	if !identity.Allowed || identity.UserID != admin.ID || identity.Role != entity.RoleAdmin {
		t.Fatalf("unexpected identity: %+v", identity)
	}
	denied, err := service.VerifySession(ctx, result.AccessToken, "creative")
	if err != nil || denied.Allowed {
		t.Fatalf("expected denied ungranted resource, got %+v err=%v", denied, err)
	}

	rotated, err := service.Refresh(ctx, result.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotated.RefreshToken == result.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if _, err := service.Refresh(ctx, result.RefreshToken); entity.Code(err) != "invalid_credentials" {
		t.Fatalf("expected reuse rejection, got %v", err)
	}
	if _, err := service.VerifySession(ctx, rotated.AccessToken, entity.ResourceAdmin); err == nil {
		t.Fatal("expected session family revocation after reuse")
	}
	actions := store.auditActions()
	if !contains(actions, entity.ActionLoginSuccess) || !contains(actions, entity.ActionRefresh) || !contains(actions, entity.ActionRefreshReuse) {
		t.Fatalf("missing audit actions: %v", actions)
	}
}

func TestLoginRejectsBadPasswordAndRateLimits(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	hasher := password.New(1024, 1, 1)
	hash, err := hasher.Hash(ctx, "correct")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateUser(ctx, entity.UserInput{Username: "alice", Password: "correct", Role: entity.RoleUser}, hash)
	if err != nil {
		t.Fatal(err)
	}
	service := app.New(store, testTokens(t), hasher, time.Hour, 1, time.Minute, 5*time.Minute)

	if _, err := service.Login(ctx, "alice", "wrong", "10.0.0.1"); entity.Code(err) != "invalid_credentials" {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
	if _, err := service.Login(ctx, "alice", "wrong", "10.0.0.1"); entity.Code(err) != "rate_limited" {
		t.Fatalf("expected rate limit, got %v", err)
	}
}

func TestAdminOperationsAndPermissions(t *testing.T) {
	ctx := context.Background()
	store := newMemoryStore()
	service, admin := testService(t, store)
	adminLogin, err := service.Login(ctx, "admin", "admin-password", "192.168.0.1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.SetRole(ctx, adminLogin.AccessToken, admin.ID, entity.RoleUser); entity.Code(err) != "conflict" {
		t.Fatalf("expected last-admin conflict, got %v", err)
	}

	user, err := service.CreateUser(ctx, adminLogin.AccessToken, entity.UserInput{
		Username: "writer",
		Password: "writer-password",
		Role:     entity.RoleUser,
		Permissions: []entity.Permission{
			{Resource: "creative", Allowed: true},
		},
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := service.SetPermissions(ctx, adminLogin.AccessToken, user.ID, []entity.Permission{
		{Resource: "creative", Allowed: true},
		{Resource: "continuity", Allowed: false},
	}); err != nil {
		t.Fatalf("set permissions: %v", err)
	}

	userLogin, err := service.Login(ctx, "writer", "writer-password", "192.168.0.2")
	if err != nil {
		t.Fatalf("user login: %v", err)
	}
	allowed, err := service.VerifySession(ctx, userLogin.AccessToken, "creative")
	if err != nil || !allowed.Allowed {
		t.Fatalf("expected creative access, got %+v err=%v", allowed, err)
	}
	deniedAdmin, err := service.VerifySession(ctx, userLogin.AccessToken, entity.ResourceAdmin)
	if err != nil || deniedAdmin.Allowed {
		t.Fatalf("expected regular user denied admin resource, got %+v err=%v", deniedAdmin, err)
	}
	if _, err := service.CreateUser(ctx, userLogin.AccessToken, entity.UserInput{Username: "nope", Password: "nope"}); err == nil {
		t.Fatal("expected regular user to be denied user creation")
	}

	users, err := service.ListUsers(ctx, adminLogin.AccessToken, 10, 0)
	if err != nil || len(users) != 2 {
		t.Fatalf("unexpected users: %v err=%v", users, err)
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
