package postgresql

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"strings"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schemaFiles embed.FS

const userFields = `id::text, username, email, display_name, role, status, created_at::text, updated_at::text`
const sessionFields = `id::text, user_id::text, jti::text, refresh_token_hash,
                       family_id::text, expires_at, revoked_at, created_at`

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	schema, err := schemaFiles.ReadFile("schema.sql")
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, string(schema), pgx.QueryExecModeSimpleProtocol)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (entity.User, error) {
	var user entity.User
	var email sql.NullString
	var displayName sql.NullString
	var createdAt sql.NullString
	var updatedAt sql.NullString
	if err := row.Scan(&user.ID, &user.Username, &email, &displayName,
		&user.Role, &user.Status, &createdAt, &updatedAt); err != nil {
		return entity.User{}, mapError(err)
	}
	user.Email = email.String
	user.DisplayName = displayName.String
	user.CreatedAt = createdAt.String
	user.UpdatedAt = updatedAt.String
	return user, nil
}

func scanCredential(row scanner) (entity.Credential, error) {
	var credential entity.Credential
	var email sql.NullString
	var displayName sql.NullString
	var createdAt sql.NullString
	var updatedAt sql.NullString
	if err := row.Scan(&credential.User.ID, &credential.User.Username, &email, &displayName,
		&credential.User.Role, &credential.User.Status, &createdAt, &updatedAt,
		&credential.PasswordHash); err != nil {
		return entity.Credential{}, mapError(err)
	}
	credential.User.Email = email.String
	credential.User.DisplayName = displayName.String
	credential.User.CreatedAt = createdAt.String
	credential.User.UpdatedAt = updatedAt.String
	return credential, nil
}

func scanSession(row scanner) (entity.Session, error) {
	var session entity.Session
	var revokedAt sql.NullTime
	if err := row.Scan(&session.ID, &session.UserID, &session.JTI, &session.RefreshHash,
		&session.FamilyID, &session.ExpiresAt, &revokedAt, &session.CreatedAt); err != nil {
		return entity.Session{}, mapError(err)
	}
	if revokedAt.Valid {
		session.RevokedAt = revokedAt.Time
	}
	return session, nil
}

func (s *Store) UserByUsername(ctx context.Context, username string) (entity.Credential, error) {
	return scanCredential(s.pool.QueryRow(ctx, `
		SELECT `+userFields+`, password_hash
		FROM users WHERE username = $1`, username))
}

func (s *Store) UserByID(ctx context.Context, userID string) (entity.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userFields+` FROM users WHERE id = $1`, userID))
}

func (s *Store) CreateUser(ctx context.Context, input entity.UserInput, passwordHash string) (entity.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.User{}, entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	user, err := scanUser(tx.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, email, display_name, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+userFields,
		input.Username, passwordHash, nullable(input.Email), nullable(input.DisplayName), input.Role))
	if err != nil {
		return entity.User{}, err
	}
	for _, permission := range input.Permissions {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_permissions (user_id, resource, allowed, granted_by)
			VALUES ($1, $2, $3, NULL)
			ON CONFLICT (user_id, resource) DO UPDATE SET allowed = EXCLUDED.allowed`,
			user.ID, permission.Resource, permission.Allowed); err != nil {
			return entity.User{}, entity.ErrUnavailable
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.User{}, entity.ErrUnavailable
	}
	return user, nil
}

func (s *Store) UpdateUser(ctx context.Context, userID string, update entity.UserUpdate, passwordHash string) (entity.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.User{}, entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	user, err := scanUser(tx.QueryRow(ctx, `
		UPDATE users SET
			email = COALESCE($2, email),
			display_name = COALESCE($3, display_name),
			password_hash = COALESCE($4, password_hash),
			status = COALESCE($5, status),
			updated_at = now()
		WHERE id = $1
		RETURNING `+userFields,
		userID, nullable(update.Email), nullable(update.DisplayName), nullable(passwordHash), nullable(update.Status)))
	if err != nil {
		return entity.User{}, err
	}
	if update.Status == entity.StatusDisabled || update.Status == entity.StatusDeleted {
		if _, err := tx.Exec(ctx, `
			UPDATE sessions SET revoked_at = now()
			WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return entity.User{}, entity.ErrUnavailable
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.User{}, entity.ErrUnavailable
	}
	return user, nil
}

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE users SET status = $2, updated_at = now() WHERE id = $1`, userID, entity.StatusDeleted); err != nil {
		return entity.ErrUnavailable
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return entity.ErrUnavailable
	}
	return tx.Commit(ctx)
}

func (s *Store) SetRole(ctx context.Context, userID string, role string) (entity.User, error) {
	return scanUser(s.pool.QueryRow(ctx, `
		UPDATE users SET role = $2, updated_at = now() WHERE id = $1
		RETURNING `+userFields, userID, role))
}

func (s *Store) SetPermissions(ctx context.Context, userID string, permissions []entity.Permission) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM user_permissions WHERE user_id = $1`, userID); err != nil {
		return entity.ErrUnavailable
	}
	for _, permission := range permissions {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_permissions (user_id, resource, allowed, granted_by)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, resource) DO UPDATE SET
				allowed = EXCLUDED.allowed, granted_by = EXCLUDED.granted_by, updated_at = now()`,
			userID, permission.Resource, permission.Allowed, nil); err != nil {
			return entity.ErrUnavailable
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Permissions(ctx context.Context, userID string) ([]entity.Permission, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT resource, allowed FROM user_permissions WHERE user_id = $1 ORDER BY resource`, userID)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer rows.Close()
	permissions := []entity.Permission{}
	for rows.Next() {
		var permission entity.Permission
		if err := rows.Scan(&permission.Resource, &permission.Allowed); err != nil {
			return nil, entity.ErrUnavailable
		}
		permissions = append(permissions, permission)
	}
	if err := rows.Err(); err != nil {
		return nil, entity.ErrUnavailable
	}
	return permissions, nil
}

func (s *Store) ActiveAdminCount(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM users WHERE role = $1 AND status = $2`, entity.RoleAdmin, entity.StatusActive).Scan(&count)
	if err != nil {
		return 0, entity.ErrUnavailable
	}
	return count, nil
}

func (s *Store) ListUsers(ctx context.Context, limit int, offset int) ([]entity.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userFields+`
		FROM users ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, entity.ErrUnavailable
	}
	defer rows.Close()
	users := []entity.User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, entity.ErrUnavailable
	}
	return users, nil
}

func (s *Store) CreateSession(ctx context.Context, session entity.Session) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (user_id, jti, refresh_token_hash, family_id, expires_at)
		VALUES ($1, $2, $3, $4, $5)`,
		session.UserID, session.JTI, session.RefreshHash, session.FamilyID, session.ExpiresAt)
	if err != nil {
		return entity.ErrUnavailable
	}
	return nil
}

func (s *Store) SessionByJTI(ctx context.Context, jti string) (entity.Session, error) {
	return scanSession(s.pool.QueryRow(ctx, `SELECT `+sessionFields+` FROM sessions WHERE jti = $1`, jti))
}

func (s *Store) SessionByRefreshHash(ctx context.Context, hash string) (entity.Session, error) {
	return scanSession(s.pool.QueryRow(ctx, `
		SELECT `+sessionFields+`
		FROM sessions WHERE refresh_token_hash = $1`, hash))
}

func (s *Store) RotateSession(ctx context.Context, sessionID string, jti string, oldHash string, newHash string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.ErrUnavailable
	}
	defer tx.Rollback(ctx)
	var familyID string
	if err := tx.QueryRow(ctx, `SELECT family_id::text FROM sessions WHERE id = $1`, sessionID).Scan(&familyID); err != nil {
		return mapError(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_token_history (session_id, token_hash, family_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (token_hash) DO NOTHING`, sessionID, oldHash, familyID); err != nil {
		return entity.ErrUnavailable
	}
	tag, err := tx.Exec(ctx, `
		UPDATE sessions SET jti = $2, refresh_token_hash = $3
		WHERE id = $1 AND revoked_at IS NULL AND refresh_token_hash = $4`,
		sessionID, jti, newHash, oldHash)
	if err != nil {
		return entity.ErrUnavailable
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrInvalidCredentials
	}
	return tx.Commit(ctx)
}

func (s *Store) RefreshHistory(ctx context.Context, hash string) (entity.RefreshHistory, error) {
	var history entity.RefreshHistory
	err := s.pool.QueryRow(ctx, `
		SELECT token_hash, session_id::text, family_id::text, consumed_at
		FROM refresh_token_history WHERE token_hash = $1`, hash).
		Scan(&history.Hash, &history.SessionID, &history.FamilyID, &history.ConsumedAt)
	if err != nil {
		return entity.RefreshHistory{}, mapError(err)
	}
	return history, nil
}

func (s *Store) RevokeSession(ctx context.Context, sessionID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, sessionID)
	if err != nil {
		return entity.ErrUnavailable
	}
	return nil
}

func (s *Store) RevokeFamily(ctx context.Context, familyID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
	if err != nil {
		return entity.ErrUnavailable
	}
	return nil
}

func (s *Store) RevokeUserSessions(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	if err != nil {
		return entity.ErrUnavailable
	}
	return nil
}

func (s *Store) Audit(ctx context.Context, audit entity.Audit) error {
	var actorID any
	var targetID any
	if audit.ActorID != "" {
		actorID = audit.ActorID
	}
	if audit.TargetID != "" {
		targetID = audit.TargetID
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO auth_audit_log (actor_id, target_id, action, detail)
		VALUES ($1, $2, $3, $4)`, actorID, targetID, audit.Action, audit.Detail)
	return err
}

func nullable(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.ErrNotFound
	}
	return entity.ErrUnavailable
}
