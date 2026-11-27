CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    email         TEXT        UNIQUE,
    display_name  TEXT,
    role          TEXT        NOT NULL DEFAULT 'user'
                  CHECK (role IN ('admin', 'user')),
    status        TEXT        NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'disabled', 'deleted')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    jti                UUID        NOT NULL UNIQUE,
    refresh_token_hash TEXT        NOT NULL UNIQUE,
    family_id          UUID        NOT NULL,
    expires_at         TIMESTAMPTZ NOT NULL,
    revoked_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS refresh_token_history (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID        NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    token_hash TEXT        NOT NULL UNIQUE,
    family_id  UUID        NOT NULL,
    consumed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS user_permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    resource    TEXT        NOT NULL,
    allowed     BOOLEAN     NOT NULL DEFAULT true,
    granted_by  UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, resource)
);

CREATE TABLE IF NOT EXISTS auth_audit_log (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id    UUID        REFERENCES users (id) ON DELETE SET NULL,
    target_id   UUID        REFERENCES users (id) ON DELETE SET NULL,
    action      TEXT        NOT NULL,
    detail      TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_sessions_user        ON sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_active      ON sessions (expires_at) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sessions_family      ON sessions (family_id);
CREATE INDEX IF NOT EXISTS idx_permissions_user     ON user_permissions (user_id);
CREATE INDEX IF NOT EXISTS idx_audit_actor          ON auth_audit_log (actor_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_target         ON auth_audit_log (target_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_refresh_history_hash ON refresh_token_history (token_hash);
