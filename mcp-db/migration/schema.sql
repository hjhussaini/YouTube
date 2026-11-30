CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username     TEXT        NOT NULL UNIQUE,
    email        TEXT        UNIQUE,
    display_name TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS series (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    purpose         TEXT        NOT NULL,
    tone            TEXT,
    target_audience TEXT,
    language        TEXT        NOT NULL DEFAULT 'en',
    naming_style    TEXT,
    art_style       TEXT,
    status          TEXT        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'paused', 'completed', 'archived')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS episodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id       UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_number  INTEGER     NOT NULL,
    idea            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'generating', 'generated',
                                      'review', 'approved', 'published', 'failed')),
    duration_target INTEGER,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (series_id, episode_number)
);

CREATE TABLE IF NOT EXISTS characters (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    role        TEXT,
    description TEXT,
    status      TEXT        NOT NULL DEFAULT 'draft'
                CHECK (status IN ('draft', 'pending_confirmation', 'approved', 'archived')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, name)
);

CREATE TABLE IF NOT EXISTS character_versions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id  UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    version       INTEGER     NOT NULL DEFAULT 1,
    summary       TEXT,
    status        TEXT        NOT NULL DEFAULT 'draft'
                  CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                    'rejected', 'archived')),
    confirmed_by  UUID        REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_id, version)
);

CREATE TABLE IF NOT EXISTS character_attributes (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_version_id UUID        NOT NULL REFERENCES character_versions (id) ON DELETE CASCADE,
    attribute_key        TEXT        NOT NULL,
    attribute_value      TEXT        NOT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_version_id, attribute_key)
);

CREATE TABLE IF NOT EXISTS character_accessories (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_version_id UUID        NOT NULL REFERENCES character_versions (id) ON DELETE CASCADE,
    name                 TEXT        NOT NULL,
    category             TEXT        NOT NULL DEFAULT 'other'
                         CHECK (category IN ('eyewear', 'wristwear', 'audio', 'headwear',
                                             'jewelry', 'bag', 'weapon', 'other')),
    description          TEXT,
    placement            TEXT,
    is_signature         BOOLEAN     NOT NULL DEFAULT false,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_version_id, name)
);

CREATE TABLE IF NOT EXISTS character_images (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id  UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL CHECK (kind IN ('2d', '3d')),
    source        TEXT        NOT NULL DEFAULT 'user_upload'
                  CHECK (source IN ('user_upload', 'agent_generated')),
    storage_uri   TEXT        NOT NULL,
    mime_type     TEXT,
    description   TEXT,
    is_primary    BOOLEAN     NOT NULL DEFAULT false,
    uploaded_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS series_characters (
    series_id      UUID NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    character_id   UUID NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    role_in_series TEXT,
    PRIMARY KEY (series_id, character_id)
);

CREATE TABLE IF NOT EXISTS character_edit_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    requested_by UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    instruction  TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS stories (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    episode_id     UUID        NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    version        INTEGER     NOT NULL DEFAULT 1,
    content        TEXT        NOT NULL,
    summary        TEXT,
    status         TEXT        NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                     'published', 'rejected')),
    confirmed_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (episode_id, version)
);

CREATE TABLE IF NOT EXISTS story_characters (
    story_id     UUID NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    character_id UUID NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    PRIMARY KEY (story_id, character_id)
);

CREATE TABLE IF NOT EXISTS story_edit_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    story_id     UUID        NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    requested_by UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    instruction  TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS titles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    story_id    UUID        NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    title       TEXT        NOT NULL,
    is_primary  BOOLEAN     NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS continuity_notes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id   UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_id  UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    note        TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS canon_facts (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id                   UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    category                    TEXT        NOT NULL
                                 CHECK (category IN ('world', 'character', 'timeline',
                                                     'relationship', 'item')),
    subject                     TEXT        NOT NULL,
    fact                        TEXT        NOT NULL,
    version                     INTEGER     NOT NULL DEFAULT 1,
    established_in_story        UUID        REFERENCES stories (id) ON DELETE SET NULL,
    established_in_char_version UUID        REFERENCES character_versions (id) ON DELETE SET NULL,
    valid_from_episode          INTEGER,
    valid_to_episode            INTEGER,
    status                      TEXT        NOT NULL DEFAULT 'draft'
                                 CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                                   'superseded', 'rejected')),
    superseded_by               UUID        REFERENCES canon_facts (id) ON DELETE SET NULL,
    confirmed_by                UUID        REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at                TIMESTAMPTZ,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (series_id, category, subject, version)
);

CREATE TABLE IF NOT EXISTS continuity_checks (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id    UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    target_type  TEXT        NOT NULL
                 CHECK (target_type IN ('story', 'character_version', 'episode_idea')),
    target_id    UUID        NOT NULL,
    episode_id   UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    result       TEXT        NOT NULL DEFAULT 'pass'
                 CHECK (result IN ('pass', 'conflicts_found', 'error')),
    summary      TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS continuity_conflicts (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    check_id             UUID        NOT NULL REFERENCES continuity_checks (id) ON DELETE CASCADE,
    canon_fact_id        UUID        REFERENCES canon_facts (id) ON DELETE SET NULL,
    description          TEXT        NOT NULL,
    severity             TEXT        NOT NULL DEFAULT 'minor'
                         CHECK (severity IN ('minor', 'major', 'blocking')),
    suggested_resolution TEXT,
    owning_agent         TEXT        NOT NULL DEFAULT 'story-agent'
                         CHECK (owning_agent IN ('story-agent', 'character-agent', 'orchestrator')),
    status               TEXT        NOT NULL DEFAULT 'open'
                         CHECK (status IN ('open', 'resolved', 'waived')),
    resolution           TEXT,
    resolved_by          UUID        REFERENCES users (id) ON DELETE SET NULL,
    resolved_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS timeline_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id     UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_id    UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    event_order   INTEGER     NOT NULL,
    in_world_time TEXT,
    description   TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (series_id, event_order)
);

CREATE TABLE IF NOT EXISTS workflow_runs (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    series_id      UUID        REFERENCES series (id) ON DELETE CASCADE,
    episode_id     UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    goal           TEXT        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'in_progress', 'awaiting_confirmation',
                                     'blocked', 'completed', 'failed', 'cancelled')),
    context        TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS workflow_tasks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id        UUID        NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    agent         TEXT        NOT NULL
                  CHECK (agent IN ('character-agent', 'story-agent', 'continuity-agent')),
    task          TEXT        NOT NULL,
    payload       TEXT        NOT NULL,
    result        TEXT,
    status        TEXT        NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'dispatched', 'in_progress',
                                    'awaiting_confirmation', 'completed',
                                    'blocked', 'failed', 'cancelled')),
    attempts      INTEGER     NOT NULL DEFAULT 0,
    depends_on    UUID        REFERENCES workflow_tasks (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS approvals (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id       UUID        NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    target_type  TEXT        NOT NULL
                 CHECK (target_type IN ('character_version', 'story', 'canon_fact',
                                        'conflict_waiver')),
    target_id    UUID        NOT NULL,
    decision     TEXT        NOT NULL
                 CHECK (decision IN ('approve', 'edit', 'reject')),
    instruction  TEXT,
    decided_by   UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_registry (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_name      TEXT        NOT NULL UNIQUE,
    credential_hash TEXT        NOT NULL UNIQUE,
    status          TEXT        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'disabled', 'revoked')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tool_catalog (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_name      TEXT        NOT NULL UNIQUE,
    entity         TEXT        NOT NULL,
    action         TEXT        NOT NULL,
    access_mode    TEXT        NOT NULL DEFAULT 'read'
                   CHECK (access_mode IN ('read', 'write')),
    required_scope TEXT        NOT NULL,
    approval_aware BOOLEAN     NOT NULL DEFAULT false,
    description    TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_tools (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id    UUID        NOT NULL REFERENCES agent_registry (id) ON DELETE CASCADE,
    tool_name   TEXT        NOT NULL REFERENCES tool_catalog (tool_name) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (agent_id, tool_name)
);

CREATE TABLE IF NOT EXISTS tool_audit_log (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id    UUID        REFERENCES agent_registry (id) ON DELETE SET NULL,
    tool_name   TEXT        NOT NULL,
    user_scope  UUID,
    outcome     TEXT        NOT NULL
                CHECK (outcome IN ('ok', 'denied', 'not_found', 'invalid_scope', 'error')),
    detail      TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_series_user                  ON series (user_id);
CREATE INDEX IF NOT EXISTS idx_episodes_series              ON episodes (series_id, episode_number);
CREATE INDEX IF NOT EXISTS idx_characters_user              ON characters (user_id);
CREATE INDEX IF NOT EXISTS idx_char_versions_character      ON character_versions (character_id, version DESC);
CREATE INDEX IF NOT EXISTS idx_char_attrs_version           ON character_attributes (character_version_id);
CREATE INDEX IF NOT EXISTS idx_char_accessories_version     ON character_accessories (character_version_id);
CREATE INDEX IF NOT EXISTS idx_char_images_character        ON character_images (character_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_char_images_primary   ON character_images (character_id) WHERE is_primary;
CREATE INDEX IF NOT EXISTS idx_series_chars_series          ON series_characters (series_id);
CREATE INDEX IF NOT EXISTS idx_series_chars_character       ON series_characters (character_id);
CREATE INDEX IF NOT EXISTS idx_char_edit_requests_character ON character_edit_requests (character_id, status);
CREATE INDEX IF NOT EXISTS idx_stories_episode              ON stories (episode_id, version DESC);
CREATE INDEX IF NOT EXISTS idx_story_chars_story            ON story_characters (story_id);
CREATE INDEX IF NOT EXISTS idx_edit_requests_story          ON story_edit_requests (story_id, status);
CREATE INDEX IF NOT EXISTS idx_titles_story                 ON titles (story_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_titles_primary        ON titles (story_id) WHERE is_primary;
CREATE INDEX IF NOT EXISTS idx_continuity_series            ON continuity_notes (series_id);
CREATE INDEX IF NOT EXISTS idx_canon_facts_series           ON canon_facts (series_id, category, subject);
CREATE INDEX IF NOT EXISTS idx_canon_facts_active           ON canon_facts (series_id, status) WHERE status = 'approved';
CREATE INDEX IF NOT EXISTS idx_checks_series                ON continuity_checks (series_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_checks_target                ON continuity_checks (target_type, target_id);
CREATE INDEX IF NOT EXISTS idx_conflicts_check              ON continuity_conflicts (check_id);
CREATE INDEX IF NOT EXISTS idx_conflicts_open               ON continuity_conflicts (status) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS idx_timeline_series              ON timeline_events (series_id, event_order);
CREATE INDEX IF NOT EXISTS idx_runs_user                    ON workflow_runs (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_runs_series                  ON workflow_runs (series_id);
CREATE INDEX IF NOT EXISTS idx_tasks_run                    ON workflow_tasks (run_id, status);
CREATE INDEX IF NOT EXISTS idx_tasks_agent                  ON workflow_tasks (agent, status);
CREATE INDEX IF NOT EXISTS idx_approvals_run                ON approvals (run_id);
CREATE INDEX IF NOT EXISTS idx_approvals_target             ON approvals (target_type, target_id);
CREATE INDEX IF NOT EXISTS idx_agent_tools_agent            ON agent_tools (agent_id);
CREATE INDEX IF NOT EXISTS idx_tool_catalog_entity          ON tool_catalog (entity);
CREATE INDEX IF NOT EXISTS idx_tool_audit_agent             ON tool_audit_log (agent_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tool_audit_user              ON tool_audit_log (user_scope, created_at DESC);
