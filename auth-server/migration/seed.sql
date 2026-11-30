-- Seed: create the default admin user and grant every permission.
-- Run after the auth schema has been applied, e.g.:
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f seed.sql
SET search_path TO auth, public;

INSERT INTO users (username, password_hash, role, status)
VALUES (
    'amir',
    '$argon2id$v=19$m=65536,t=3,p=4$gwedBLLrqKsOKyNRXhrlxA$xWUvkPfhyqwpR0RlbONsb8sa8/K2j6bN2b6XNEowxGM',
    'admin',
    'active'
)
ON CONFLICT (username) DO UPDATE SET
    password_hash = EXCLUDED.password_hash,
    role = EXCLUDED.role,
    status = EXCLUDED.status,
    updated_at = now();

INSERT INTO user_permissions (user_id, resource, allowed, granted_by)
SELECT u.id, permissions.resource, true, NULL
FROM users u
CROSS JOIN (
    VALUES
        ('orchestrator'),
        ('story-agent'),
        ('character-agent'),
        ('continuity-agent'),
        ('series-management'),
        ('publishing'),
        ('user-management'),
        ('auth-admin')
) AS permissions (resource)
WHERE u.role = 'admin'
  AND u.status = 'active'
ON CONFLICT (user_id, resource) DO UPDATE SET
    allowed = EXCLUDED.allowed,
    granted_by = EXCLUDED.granted_by,
    updated_at = now();
