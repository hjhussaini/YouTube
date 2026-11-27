package usecase

import (
	"context"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
)

type Store interface {
	UserByUsername(ctx context.Context, username string) (entity.Credential, error)
	UserByID(ctx context.Context, userID string) (entity.User, error)
	CreateUser(ctx context.Context, input entity.UserInput, passwordHash string) (entity.User, error)
	UpdateUser(ctx context.Context, userID string, update entity.UserUpdate, passwordHash string) (entity.User, error)
	DeleteUser(ctx context.Context, userID string) error
	SetRole(ctx context.Context, userID string, role string) (entity.User, error)
	SetPermissions(ctx context.Context, userID string, permissions []entity.Permission) error
	Permissions(ctx context.Context, userID string) ([]entity.Permission, error)
	ActiveAdminCount(ctx context.Context) (int, error)
	ListUsers(ctx context.Context, limit int, offset int) ([]entity.User, error)
	CreateSession(ctx context.Context, session entity.Session) error
	SessionByJTI(ctx context.Context, jti string) (entity.Session, error)
	SessionByRefreshHash(ctx context.Context, hash string) (entity.Session, error)
	RotateSession(ctx context.Context, sessionID string, jti string, oldHash string, newHash string) error
	RevokeSession(ctx context.Context, sessionID string) error
	RevokeFamily(ctx context.Context, familyID string) error
	RevokeUserSessions(ctx context.Context, userID string) error
	RefreshHistory(ctx context.Context, hash string) (entity.RefreshHistory, error)
	Audit(ctx context.Context, audit entity.Audit) error
}

type TokenManager interface {
	IssueAccess(ctx context.Context, user entity.User, jti string) (string, int64, error)
	VerifyAccess(ctx context.Context, token string) (entity.Claims, error)
	NewRefresh(ctx context.Context) (string, error)
	HashRefresh(token string) string
}

type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, hash string, password string) error
}
