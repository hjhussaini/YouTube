package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
	"github.com/SaaS/YouTube/auth-server/internal/domain/usecase"
)

type Service struct {
	store      usecase.Store
	tokens     usecase.TokenManager
	passwords  usecase.PasswordHasher
	refreshTTL time.Duration
	limiter    *loginLimiter
	now        func() time.Time
}

func New(store usecase.Store, tokens usecase.TokenManager, passwords usecase.PasswordHasher, refreshTTL time.Duration, maxAttempts int, window time.Duration, lockout time.Duration) *Service {
	return &Service{
		store:      store,
		tokens:     tokens,
		passwords:  passwords,
		refreshTTL: refreshTTL,
		limiter:    newLoginLimiter(maxAttempts, window, lockout),
		now:        time.Now,
	}
}

func (s *Service) Login(ctx context.Context, username string, password string, clientIP string) (entity.AuthResult, error) {
	username = strings.TrimSpace(username)
	clientIP = strings.TrimSpace(clientIP)
	if username == "" || password == "" {
		return entity.AuthResult{}, entity.ErrInvalidInput
	}
	key := username + "|" + clientIP
	if !s.limiter.Allow(key) {
		s.audit(ctx, "", "", entity.ActionLoginFailure, "rate_limited")
		return entity.AuthResult{}, entity.ErrRateLimited
	}
	credential, err := s.store.UserByUsername(ctx, username)
	if err != nil {
		s.failedLogin(ctx, "", "")
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	if err := s.passwords.Verify(ctx, credential.PasswordHash, password); err != nil {
		s.failedLogin(ctx, "", credential.User.ID)
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	if credential.User.Status != entity.StatusActive {
		s.audit(ctx, "", credential.User.ID, entity.ActionLoginFailure, "account_unavailable")
		return entity.AuthResult{}, entity.ErrAccountDisabled
	}

	session, refreshToken, err := s.newSession(ctx, credential.User)
	if err != nil {
		return entity.AuthResult{}, err
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return entity.AuthResult{}, err
	}
	accessToken, expiresIn, err := s.tokens.IssueAccess(ctx, credential.User, session.JTI)
	if err != nil {
		return entity.AuthResult{}, err
	}
	s.limiter.Clear(key)
	s.audit(ctx, credential.User.ID, credential.User.ID, entity.ActionLoginSuccess, "")
	return entity.AuthResult{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    expiresIn,
		User:         credential.User,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (entity.AuthResult, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return entity.AuthResult{}, entity.ErrInvalidInput
	}
	oldHash := s.tokens.HashRefresh(refreshToken)
	if history, err := s.store.RefreshHistory(ctx, oldHash); err == nil {
		if err := s.store.RevokeFamily(ctx, history.FamilyID); err != nil {
			return entity.AuthResult{}, err
		}
		s.audit(ctx, "", history.SessionID, entity.ActionRefreshReuse, "family_revoked")
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	session, err := s.store.SessionByRefreshHash(ctx, oldHash)
	if err != nil {
		s.audit(ctx, "", "", entity.ActionLoginFailure, "refresh_rejected")
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	if !session.RevokedAt.IsZero() || session.ExpiresAt.Before(s.now()) {
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	user, err := s.store.UserByID(ctx, session.UserID)
	if err != nil {
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	if user.Status != entity.StatusActive {
		return entity.AuthResult{}, entity.ErrAccountDisabled
	}
	newJTI, err := newID()
	if err != nil {
		return entity.AuthResult{}, err
	}
	newRefresh, err := s.tokens.NewRefresh(ctx)
	if err != nil {
		return entity.AuthResult{}, err
	}
	newHash := s.tokens.HashRefresh(newRefresh)
	if err := s.store.RotateSession(ctx, session.ID, newJTI, oldHash, newHash); err != nil {
		return entity.AuthResult{}, entity.ErrInvalidCredentials
	}
	accessToken, expiresIn, err := s.tokens.IssueAccess(ctx, user, newJTI)
	if err != nil {
		return entity.AuthResult{}, err
	}
	s.audit(ctx, user.ID, user.ID, entity.ActionRefresh, "")
	return entity.AuthResult{
		AccessToken:  accessToken,
		RefreshToken: newRefresh,
		ExpiresIn:    expiresIn,
		User:         user,
	}, nil
}

type verified struct {
	Claims      entity.Claims
	User        entity.User
	Allowed     bool
	Permissions []entity.Permission
}

func (s *Service) VerifySession(ctx context.Context, accessToken string, resource string) (entity.Identity, error) {
	verified, err := s.authorize(ctx, accessToken, resource)
	if err != nil {
		return entity.Identity{}, err
	}
	permissions := make([]string, 0, len(verified.Permissions))
	for _, permission := range verified.Permissions {
		if permission.Allowed {
			permissions = append(permissions, permission.Resource)
		}
	}
	return entity.Identity{
		UserID:      verified.User.ID,
		Username:    verified.User.Username,
		Role:        verified.User.Role,
		SessionID:   verified.Claims.JTI,
		Allowed:     verified.Allowed,
		Permissions: permissions,
	}, nil
}

func (s *Service) Logout(ctx context.Context, accessToken string, refreshToken string) (bool, error) {
	var actorID string
	if strings.TrimSpace(accessToken) != "" {
		if claims, err := s.tokens.VerifyAccess(ctx, accessToken); err == nil {
			actorID = claims.Subject
			if session, err := s.store.SessionByJTI(ctx, claims.JTI); err == nil {
				_ = s.store.RevokeSession(ctx, session.ID)
			}
		}
	}
	if strings.TrimSpace(refreshToken) != "" {
		if session, err := s.store.SessionByRefreshHash(ctx, s.tokens.HashRefresh(refreshToken)); err == nil {
			_ = s.store.RevokeFamily(ctx, session.FamilyID)
			if actorID == "" {
				actorID = session.UserID
			}
		}
	}
	s.audit(ctx, actorID, actorID, entity.ActionLogout, "")
	return true, nil
}

func (s *Service) EnsureBootstrapAdmin(ctx context.Context, username string, password string) error {
	if username == "" || password == "" {
		return nil
	}
	if _, err := s.store.UserByUsername(ctx, username); err == nil {
		return nil
	}
	hash, err := s.passwords.Hash(ctx, password)
	if err != nil {
		return err
	}
	_, err = s.store.CreateUser(ctx, entity.UserInput{
		Username: username,
		Password: password,
		Role:     entity.RoleAdmin,
	}, hash)
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) CreateUser(ctx context.Context, accessToken string, input entity.UserInput) (entity.User, error) {
	actor, err := s.requireAdmin(ctx, accessToken)
	if err != nil {
		return entity.User{}, err
	}
	if strings.TrimSpace(input.Username) == "" || strings.TrimSpace(input.Password) == "" {
		return entity.User{}, entity.ErrInvalidInput
	}
	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" {
		role = entity.RoleUser
	}
	if role != entity.RoleUser && role != entity.RoleAdmin {
		return entity.User{}, entity.ErrInvalidInput
	}
	input.Role = role
	hash, err := s.passwords.Hash(ctx, input.Password)
	if err != nil {
		return entity.User{}, err
	}
	user, err := s.store.CreateUser(ctx, input, hash)
	if err != nil {
		return entity.User{}, err
	}
	s.audit(ctx, actor.User.ID, user.ID, entity.ActionUserCreated, "")
	return user, nil
}

func (s *Service) UpdateUser(ctx context.Context, accessToken string, userID string, update entity.UserUpdate) (entity.User, error) {
	actor, err := s.requireAdmin(ctx, accessToken)
	if err != nil {
		return entity.User{}, err
	}
	if strings.TrimSpace(userID) == "" {
		return entity.User{}, entity.ErrInvalidInput
	}
	if status := strings.ToLower(strings.TrimSpace(update.Status)); status != "" {
		if status != entity.StatusActive && status != entity.StatusDisabled {
			return entity.User{}, entity.ErrInvalidInput
		}
		update.Status = status
		if status == entity.StatusDisabled {
			if err := s.protectLastAdmin(ctx, userID, ""); err != nil {
				return entity.User{}, err
			}
		}
	}
	var hash string
	if update.Password != "" {
		hash, err = s.passwords.Hash(ctx, update.Password)
		if err != nil {
			return entity.User{}, err
		}
	}
	user, err := s.store.UpdateUser(ctx, userID, update, hash)
	if err != nil {
		return entity.User{}, err
	}
	s.audit(ctx, actor.User.ID, user.ID, entity.ActionUserUpdated, "")
	return user, nil
}

func (s *Service) DeleteUser(ctx context.Context, accessToken string, userID string) error {
	actor, err := s.requireAdmin(ctx, accessToken)
	if err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return entity.ErrInvalidInput
	}
	if err := s.protectLastAdmin(ctx, userID, ""); err != nil {
		return err
	}
	if err := s.store.DeleteUser(ctx, userID); err != nil {
		return err
	}
	s.audit(ctx, actor.User.ID, userID, entity.ActionUserDeleted, "")
	return nil
}

func (s *Service) SetRole(ctx context.Context, accessToken string, userID string, role string) (entity.User, error) {
	actor, err := s.requireAdmin(ctx, accessToken)
	if err != nil {
		return entity.User{}, err
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role != entity.RoleUser && role != entity.RoleAdmin {
		return entity.User{}, entity.ErrInvalidInput
	}
	if err := s.protectLastAdmin(ctx, userID, role); err != nil {
		return entity.User{}, err
	}
	user, err := s.store.SetRole(ctx, userID, role)
	if err != nil {
		return entity.User{}, err
	}
	s.audit(ctx, actor.User.ID, userID, entity.ActionRoleChanged, role)
	return user, nil
}

func (s *Service) SetPermissions(ctx context.Context, accessToken string, userID string, permissions []entity.Permission) error {
	actor, err := s.requireAdmin(ctx, accessToken)
	if err != nil {
		return err
	}
	if strings.TrimSpace(userID) == "" {
		return entity.ErrInvalidInput
	}
	if _, err := s.store.UserByID(ctx, userID); err != nil {
		return err
	}
	clean := make([]entity.Permission, 0, len(permissions))
	seen := map[string]bool{}
	for _, permission := range permissions {
		resource := strings.ToLower(strings.TrimSpace(permission.Resource))
		if resource == "" || seen[resource] {
			continue
		}
		seen[resource] = true
		clean = append(clean, entity.Permission{Resource: resource, Allowed: permission.Allowed})
	}
	if err := s.store.SetPermissions(ctx, userID, clean); err != nil {
		return err
	}
	s.audit(ctx, actor.User.ID, userID, entity.ActionPermissionsSet, "")
	return nil
}

func (s *Service) ListUsers(ctx context.Context, accessToken string, limit int, offset int) ([]entity.User, error) {
	if _, err := s.requireAdmin(ctx, accessToken); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return s.store.ListUsers(ctx, limit, offset)
}

func (s *Service) GetUser(ctx context.Context, accessToken string, userID string) (entity.User, error) {
	if _, err := s.requireAdmin(ctx, accessToken); err != nil {
		return entity.User{}, err
	}
	if strings.TrimSpace(userID) == "" {
		return entity.User{}, entity.ErrInvalidInput
	}
	return s.store.UserByID(ctx, userID)
}

func (s *Service) requireAdmin(ctx context.Context, accessToken string) (verified, error) {
	result, err := s.authorize(ctx, accessToken, entity.ResourceAdmin)
	if err != nil {
		return verified{}, err
	}
	if !result.Allowed {
		return verified{}, entity.ErrForbidden
	}
	return result, nil
}

func (s *Service) authorize(ctx context.Context, accessToken string, resource string) (verified, error) {
	if strings.TrimSpace(accessToken) == "" {
		return verified{}, entity.ErrUnauthorized
	}
	claims, err := s.tokens.VerifyAccess(ctx, accessToken)
	if err != nil {
		return verified{}, entity.ErrUnauthorized
	}
	session, err := s.store.SessionByJTI(ctx, claims.JTI)
	if err != nil {
		return verified{}, entity.ErrUnauthorized
	}
	if !session.RevokedAt.IsZero() || session.ExpiresAt.Before(s.now()) {
		return verified{}, entity.ErrUnauthorized
	}
	user, err := s.store.UserByID(ctx, claims.Subject)
	if err != nil || user.Status != entity.StatusActive {
		return verified{}, entity.ErrUnauthorized
	}
	permissions, err := s.store.Permissions(ctx, user.ID)
	if err != nil {
		return verified{}, err
	}
	allowed := false
	switch {
	case resource == "":
		allowed = true
	case (resource == entity.ResourceAdmin || resource == entity.ResourceUser) && user.Role == entity.RoleAdmin:
		allowed = true
	default:
		for _, permission := range permissions {
			if strings.EqualFold(permission.Resource, resource) && permission.Allowed {
				allowed = true
				break
			}
		}
	}
	return verified{Claims: claims, User: user, Allowed: allowed, Permissions: permissions}, nil
}

func (s *Service) protectLastAdmin(ctx context.Context, userID string, nextRole string) error {
	user, err := s.store.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Role != entity.RoleAdmin || user.Status != entity.StatusActive {
		return nil
	}
	if nextRole == entity.RoleAdmin {
		return nil
	}
	count, err := s.store.ActiveAdminCount(ctx)
	if err != nil {
		return err
	}
	if count <= 1 {
		return entity.Error("conflict", "The last active admin cannot be removed or demoted.")
	}
	return nil
}

func (s *Service) newSession(ctx context.Context, user entity.User) (entity.Session, string, error) {
	jti, err := newID()
	if err != nil {
		return entity.Session{}, "", err
	}
	familyID, err := newID()
	if err != nil {
		return entity.Session{}, "", err
	}
	refreshToken, err := s.tokens.NewRefresh(ctx)
	if err != nil {
		return entity.Session{}, "", err
	}
	session := entity.Session{
		UserID:      user.ID,
		JTI:         jti,
		RefreshHash: s.tokens.HashRefresh(refreshToken),
		FamilyID:    familyID,
		ExpiresAt:   s.now().Add(s.refreshTTL),
	}
	return session, refreshToken, nil
}

func (s *Service) failedLogin(ctx context.Context, actorID string, targetID string) {
	s.audit(ctx, actorID, targetID, entity.ActionLoginFailure, "")
}

func (s *Service) audit(ctx context.Context, actorID string, targetID string, action string, detail string) {
	if err := s.store.Audit(ctx, entity.Audit{
		ActorID:  actorID,
		TargetID: targetID,
		Action:   action,
		Detail:   detail,
	}); err != nil {
		return
	}
}

func newID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buffer[:4], buffer[4:6], buffer[6:8], buffer[8:10], buffer[10:]), nil
}
