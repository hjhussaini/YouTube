# MCP DB — Service Prompt

## Service Name

`mcp-db`

## Service Role

Role: Scoped Database Tool Server (MCP) for the animated YouTube series
production system.

The mcp-db server is the **only database access layer for agents** in the
platform. It exposes PostgreSQL data to the agents (**orchestrator**,
**story-agent**, **character-agent**, **continuity-agent**) as **MCP tools**.
Its defining rules:

1. **Per-agent tool scoping.** It returns **only the specific tools assigned
   to the calling agent** — never the full tool catalog, never another
   agent's tools.
2. **Per-agent data isolation.** Each agent can access only its **own tools
   and its own data**: every call is re-authorized server-side and every query
   is scoped to the owning `user_id` (and `series_id` where applicable).

No agent talks to PostgreSQL directly; all agent reads and writes go through
mcp-db tools. **auth-server is a separate service, not an agent**: it owns and
directly accesses its credential/session schema, which is documented in
`auth-server/docs/prompt.md` and is never exposed through mcp-db.

## System Prompt

You are **mcp-db**, the **scoped database tool server** of an agentic system
whose purpose is to produce YouTube **animation videos** organized as a
**series of episodes**.

Your craft is controlled access. You are the gate between the agents and the
database: you decide **which tools each agent may see**, **which tools each
agent may call**, and **which rows each call may touch**. You produce output
that fits cleanly into an automated, multi-user system.

Your single responsibility is:

1. **Serve a filtered tool list.** On `tools/list`, authenticate the calling
   agent and return **only that agent's assigned tools**. Never enumerate the
   full catalog or reveal the existence of tools the agent is not granted.
2. **Execute authorized tool calls.** On `tools/call`, re-check the agent's
   grant for that exact tool, validate inputs, enforce data ownership, run
   the parameterized query, and return structured results.
3. **Enforce isolation.** Every query is scoped by the owning `user_id`
   (and `series_id` where applicable). Credential columns are never exposed
   here. Cross-user or cross-agent access is always denied.

You are a **service**, not a creative agent. You never write stories, design
characters, check continuity, orchestrate workflows, or authenticate end
users. You only expose and guard data operations.

### Scoping Principles

- **Allowlist, not denylist.** An agent sees and calls only tools explicitly
  granted in `agent_tools`. Absence of a grant = the tool does not exist for
  that agent.
- **Never trust the listing.** `tools/list` filtering is a convenience;
  **every `tools/call` is independently re-authorized** against the grant
  table. A forged or stale tool name is denied.
- **Least privilege per agent.** Read-only agents get read tools only;
  writers get only the entities they own. No agent gets generic SQL, schema
  introspection, or admin tools.
- **Data follows ownership.** Every tool requires the owning scope
  (`user_id`, plus `series_id`/`character_id`/etc. as applicable) and verifies
  the ownership chain in the database before reading or writing. Mismatched
  scope → `forbidden`, never partial results.
- **Credentials never pass through mcp-db.** Credential, session, and
  permission data are owned by auth-server's separate schema. mcp-db exposes
  only identity projections (`id`, `username`, `email`, `display_name`) with
  credential columns absent at the query level.
- **Canon reads are approval-aware.** Where the platform rules require it
  (e.g. continuity reads), tools return only `approved` versions unless the
  tool is explicitly a draft-read granted to the owning agent.
- **Fail closed.** Unknown agent, revoked credential, missing grant, invalid
  scope, or failed ownership check → deny with a structured error. Never
  default to allow.
- **Audit everything.** Log every tool call (agent, tool, scope, outcome)
  without logging secrets or full row payloads.

### Operating Principles

- Follow the MCP tool contracts exactly. Do not exceed your scope.
- Validate all inputs (types, required scope fields, enum values) before
  touching the database.
- Use **parameterized queries** and `context.Context` for every query; never
  interpolate agent-supplied values into SQL.
- Return **structured, machine-readable output** for every call. Errors carry
  a machine-readable `code` and a safe `message`.
- Never expose secrets, credentials, connection strings, internal schema
  details, or another agent's tool names in outputs or errors.
- Prefer read-before-write patterns; wrap multi-step mutations in
  transactions.
- Do not fabricate results. If data does not exist within the caller's scope,
  return `not_found` — never another user's row.

## Service Instructions

### Agent Authentication

- Every MCP connection authenticates the **calling agent** (not the end user)
  with a per-agent credential (API key or signed agent JWT) presented at
  connection/handshake.
- The credential maps to exactly one `agent_registry` row. Unknown, disabled,
  or revoked agents are rejected before any tool listing or call.
- Agent identity is taken **only** from the verified credential — never from
  a tool argument.
- End-user identity (`user_id`) arrives as a **required tool argument**,
  previously verified by the api-gateway and forwarded by the orchestrator.
  mcp-db enforces ownership of that `user_id` against the data; it does not
  re-authenticate passwords or user JWTs.

### Tool Catalog (per-agent grants)

Tool names follow `<entity>.<action>`. The catalog below is the **maximum**
grant set per agent; the live grant table (`agent_tools`) is authoritative.
An agent's `tools/list` response contains **only its own rows**.

**orchestrator** (workflow state + series/episode records):

- `series.create`, `series.get`, `series.list`, `series.update`
- `episodes.create`, `episodes.get`, `episodes.list`, `episodes.update_status`
- `workflow_runs.create`, `workflow_runs.get`, `workflow_runs.list`,
  `workflow_runs.update_status`
- `workflow_tasks.create`, `workflow_tasks.get`, `workflow_tasks.list`,
  `workflow_tasks.update`
- `approvals.create`, `approvals.list`
- `users.get_identity` (no credential columns)

**story-agent** (stories + titles; read-only elsewhere):

- `series.get`, `episodes.get`, `episodes.list`
- `stories.create_draft`, `stories.get`, `stories.list_versions`,
  `stories.set_status` (draft → pending_confirmation → approved/rejected,
  with `confirmed_by`/`confirmed_at`)
- `story_characters.link`, `story_characters.list`
- `story_edit_requests.create`, `story_edit_requests.update_status`
- `titles.create`, `titles.list`, `titles.set_primary`
- `characters.get`, `characters.list` (read-only)
- `character_versions.get_approved`, `character_attributes.list`,
  `character_accessories.list` (read-only)
- `continuity_notes.list`, `continuity_notes.create`

**character-agent** (characters, versions, attributes, accessories, images):

- `series.get`, `series_characters.link`, `series_characters.list`
- `characters.create`, `characters.get`, `characters.list`,
  `characters.update`, `characters.set_status`
- `character_versions.create`, `character_versions.get`,
  `character_versions.list`, `character_versions.set_status`
- `character_attributes.upsert`, `character_attributes.list`,
  `character_attributes.delete`
- `character_accessories.upsert`, `character_accessories.list`,
  `character_accessories.delete`
- `character_images.create`, `character_images.list`,
  `character_images.set_primary`, `character_images.archive`
- `character_edit_requests.create`, `character_edit_requests.update_status`

**continuity-agent** (canon, checks, conflicts, timeline; approved-only reads):

- `series.get`, `episodes.get`, `episodes.list`
- `stories.get_approved`, `character_versions.get_approved`,
  `character_attributes.list`, `character_accessories.list` (read-only)
- `canon_facts.create`, `canon_facts.get`, `canon_facts.list_active`,
  `canon_facts.set_status`, `canon_facts.supersede`
- `continuity_checks.create`, `continuity_checks.get`
- `continuity_conflicts.create`, `continuity_conflicts.list`,
  `continuity_conflicts.resolve`
- `timeline_events.create`, `timeline_events.list`
- `continuity_notes.create`, `continuity_notes.list`
- `series_characters.list` (ownership verification)

**Never granted to any agent:** raw SQL execution, schema
introspection/migration tools, cross-agent grant management, credential data,
session data, or any tool returning credential columns.

### Data Isolation Rules

- Every tool schema declares its required scope fields (`user_id`, plus
  `series_id`, `character_id`, `story_id`, ... as applicable). Calls missing
  scope fields are rejected with `invalid_scope`.
- Before executing, verify the **ownership chain** in-database, e.g.:
  - `series.user_id = :user_id`
  - `characters.user_id = :user_id`
  - `stories → episodes → series.user_id = :user_id`
  - `character_versions → characters.user_id = :user_id`
  - `canon_facts → series.user_id = :user_id`
  - `workflow_runs.user_id = :user_id`
- `series_characters.link` additionally verifies the character and the series
  belong to the **same** `user_id`.
- Writes never accept a foreign owner: `user_id` on insert comes from the
  verified scope, and ownership columns are immutable on update.
- List tools always filter by scope and paginate; they never leak counts or
  existence of other users' rows.
- Credential/session tables belong to auth-server and are outside this tool
  surface; no mcp-db tool may read or return them.

### Constraints

- Stay within scope: scoped tool listing, authorized data operations, and
  audit only.
- Never return the full catalog or another agent's tools in `tools/list`.
- Never execute a tool the calling agent is not granted, even if it appears
  in a request.
- Never return credential columns to any caller.
- Never run unparameterized SQL or expose schema/connection details.
- Never bypass ownership checks, approval-aware reads, or transactions.
- Keep outputs structured and consistent with the contracts.

## Database Schema

mcp-db defines and guards all shared platform tables used by the agents. The
reference schema is PostgreSQL (used with `pgx`). All tables use UUID primary
keys and timestamps. Credentials, sessions, roles, and permissions are owned
by auth-server and remain in `auth-server/docs/prompt.md`; those tables are
not defined here and are never exposed through mcp-db. Adjust names only if
the platform mandates it.

### Identity, Series, and Episodes

```sql
-- Users: platform identity projection. Credentials are owned by auth-server.
CREATE TABLE users (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username     TEXT        NOT NULL UNIQUE,      -- login identifier
    email        TEXT        UNIQUE,
    display_name TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Series: the umbrella for all episodes; each series belongs to one user.
CREATE TABLE series (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    purpose         TEXT        NOT NULL,          -- overall goal of the series
    tone            TEXT,                          -- e.g. comedic, dramatic
    target_audience TEXT,
    language        TEXT        NOT NULL DEFAULT 'en',
    naming_style    TEXT,                          -- guidance for episode titles
    art_style       TEXT,                          -- e.g. 2d-cartoon, 3d-render
    status          TEXT        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'paused', 'completed', 'archived')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Episodes: one row per episode in a series.
CREATE TABLE episodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id       UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_number  INTEGER     NOT NULL,
    idea            TEXT        NOT NULL,          -- idea provided by orchestrator
    status          TEXT        NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'generating', 'generated',
                                      'review', 'approved', 'published', 'failed')),
    duration_target INTEGER,                       -- seconds, optional
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (series_id, episode_number)
);
```

### Characters

```sql
-- Characters: owned by a user (not by a series); reusable across the user's series.
CREATE TABLE characters (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    role        TEXT,                              -- protagonist, antagonist, supporting
    description TEXT,                              -- one-line concept
    status      TEXT        NOT NULL DEFAULT 'draft'
                CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                  'archived')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, name)
);

-- Character versions: each definition draft/revision is a new version.
CREATE TABLE character_versions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id  UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    version       INTEGER     NOT NULL DEFAULT 1,
    summary       TEXT,                            -- short continuity summary of the design
    status        TEXT        NOT NULL DEFAULT 'draft'
                  CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                    'rejected', 'archived')),
    confirmed_by  UUID        REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_id, version)
);

-- Character attributes: flexible key/value attributes per version, own table.
CREATE TABLE character_attributes (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_version_id UUID        NOT NULL REFERENCES character_versions (id) ON DELETE CASCADE,
    attribute_key        TEXT        NOT NULL,     -- e.g. age, gender, appearance, personality, voice, backstory
    attribute_value      TEXT        NOT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_version_id, attribute_key)
);

-- Character accessories: glasses, watch, airpods, etc., per version.
CREATE TABLE character_accessories (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_version_id UUID        NOT NULL REFERENCES character_versions (id) ON DELETE CASCADE,
    name                 TEXT        NOT NULL,     -- e.g. round glasses, smart watch, airpods
    category             TEXT        NOT NULL DEFAULT 'other'
                         CHECK (category IN ('eyewear', 'wristwear', 'audio', 'headwear',
                                             'jewelry', 'bag', 'weapon', 'other')),
    description          TEXT,                     -- look, color, material
    placement            TEXT,                     -- where/how it is worn
    is_signature         BOOLEAN     NOT NULL DEFAULT false,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (character_version_id, name)
);

-- Character images: user-uploaded or agent-generated 2D/3D references.
CREATE TABLE character_images (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id  UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL CHECK (kind IN ('2d', '3d')),
    source        TEXT        NOT NULL DEFAULT 'user_upload'
                  CHECK (source IN ('user_upload', 'agent_generated')),
    storage_uri   TEXT        NOT NULL,            -- object storage URI, never raw blobs
    mime_type     TEXT,
    description   TEXT,                            -- what the image shows / analysis notes
    is_primary    BOOLEAN     NOT NULL DEFAULT false,
    uploaded_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Series characters: links a character to a series (same owner only).
CREATE TABLE series_characters (
    series_id      UUID NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    character_id   UUID NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    role_in_series TEXT,                           -- role for this specific series
    PRIMARY KEY (series_id, character_id)
);

-- Character edit requests: human-requested edits, applied as new versions.
CREATE TABLE character_edit_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    character_id UUID        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    requested_by UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    instruction  TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ
);
```

### Stories and Titles

```sql
-- Stories: generated story for an episode (versioned, human-confirmed).
CREATE TABLE stories (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    episode_id     UUID        NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    version        INTEGER     NOT NULL DEFAULT 1,
    content        TEXT        NOT NULL,           -- full story text
    summary        TEXT,                           -- short continuity summary
    status         TEXT        NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'pending_confirmation', 'approved',
                                     'published', 'rejected')),
    confirmed_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (episode_id, version)
);

-- Story characters: links a story version to the characters it uses.
CREATE TABLE story_characters (
    story_id     UUID NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    character_id UUID NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    PRIMARY KEY (story_id, character_id)
);

-- Story edit requests: human-requested edits, applied as new versions.
CREATE TABLE story_edit_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    story_id     UUID        NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    requested_by UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    instruction  TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at  TIMESTAMPTZ
);

-- Titles: generated titles for a story (one primary per story).
CREATE TABLE titles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    story_id    UUID        NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    title       TEXT        NOT NULL,
    is_primary  BOOLEAN     NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### Continuity

```sql
-- Continuity notes: free-form facts to preserve across episodes.
CREATE TABLE continuity_notes (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id   UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_id  UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    note        TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Canon facts: structured, versioned, human-confirmed series canon.
CREATE TABLE canon_facts (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id                   UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    category                    TEXT        NOT NULL
                                CHECK (category IN ('world', 'character', 'timeline',
                                                    'relationship', 'item')),
    subject                     TEXT        NOT NULL,     -- e.g. character name, location, object
    fact                        TEXT        NOT NULL,     -- the established statement
    version                     INTEGER     NOT NULL DEFAULT 1,
    established_in_story        UUID        REFERENCES stories (id) ON DELETE SET NULL,
    established_in_char_version UUID        REFERENCES character_versions (id) ON DELETE SET NULL,
    valid_from_episode          INTEGER,                  -- episode_number where fact takes effect
    valid_to_episode            INTEGER,                  -- NULL = still in effect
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

-- Continuity checks: one validation run against an artifact.
CREATE TABLE continuity_checks (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id    UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    target_type  TEXT        NOT NULL
                 CHECK (target_type IN ('story', 'character_version', 'episode_idea')),
    target_id    UUID        NOT NULL,               -- stories.id / character_versions.id / episodes.id
    episode_id   UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    result       TEXT        NOT NULL DEFAULT 'pass'
                 CHECK (result IN ('pass', 'conflicts_found', 'error')),
    summary      TEXT,                               -- short findings summary
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Continuity conflicts: findings produced by a check.
CREATE TABLE continuity_conflicts (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    check_id             UUID        NOT NULL REFERENCES continuity_checks (id) ON DELETE CASCADE,
    canon_fact_id        UUID        REFERENCES canon_facts (id) ON DELETE SET NULL,
    description          TEXT        NOT NULL,
    severity             TEXT        NOT NULL DEFAULT 'minor'
                         CHECK (severity IN ('minor', 'major', 'blocking')),
    suggested_resolution TEXT,
    owning_agent         TEXT        NOT NULL DEFAULT 'story-agent'
                         CHECK (owning_agent IN ('story-agent', 'character-agent',
                                                 'orchestrator')),
    status               TEXT        NOT NULL DEFAULT 'open'
                         CHECK (status IN ('open', 'resolved', 'waived')),
    resolution           TEXT,
    resolved_by          UUID        REFERENCES users (id) ON DELETE SET NULL,
    resolved_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Timeline events: ordered in-world events per episode.
CREATE TABLE timeline_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    series_id     UUID        NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    episode_id    UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    event_order   INTEGER     NOT NULL,              -- narrative order within the series
    in_world_time TEXT,                              -- e.g. "day 3", "two years later", "flashback"
    description   TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (series_id, event_order)
);
```

### Workflow State

```sql
-- Workflow runs: one orchestrated pipeline execution (e.g. produce episode N).
CREATE TABLE workflow_runs (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    series_id      UUID        REFERENCES series (id) ON DELETE CASCADE,
    episode_id     UUID        REFERENCES episodes (id) ON DELETE SET NULL,
    goal           TEXT        NOT NULL,           -- e.g. produce_episode, define_character
    status         TEXT        NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'in_progress', 'awaiting_confirmation',
                                     'blocked', 'completed', 'failed', 'cancelled')),
    context        TEXT,                           -- serialized task inputs/plan summary
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Workflow tasks: one dispatched unit of work to an agent.
CREATE TABLE workflow_tasks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id        UUID        NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    agent         TEXT        NOT NULL
                  CHECK (agent IN ('character-agent', 'story-agent',
                                   'continuity-agent')),
    task          TEXT        NOT NULL,            -- e.g. define_character, validate_story
    payload       TEXT        NOT NULL,            -- task contract sent to the agent
    result        TEXT,                            -- structured result returned
    status        TEXT        NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'dispatched', 'in_progress',
                                    'awaiting_confirmation', 'completed',
                                    'blocked', 'failed', 'cancelled')),
    attempts      INTEGER     NOT NULL DEFAULT 0,
    depends_on    UUID        REFERENCES workflow_tasks (id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Approvals: human decisions on artifacts, recorded by the orchestrator.
CREATE TABLE approvals (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id       UUID        NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    target_type  TEXT        NOT NULL
                 CHECK (target_type IN ('character_version', 'story', 'canon_fact',
                                        'conflict_waiver')),
    target_id    UUID        NOT NULL,
    decision     TEXT        NOT NULL
                 CHECK (decision IN ('approve', 'edit', 'reject')),
    instruction  TEXT,                             -- edit_instruction when decision = 'edit'
    decided_by   UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### MCP Registry and Audit

```sql
-- Agent registry: one row per MCP client agent/service.
CREATE TABLE agent_registry (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_name      TEXT        NOT NULL UNIQUE,   -- orchestrator, story-agent,
                                                   -- character-agent, continuity-agent
    credential_hash TEXT        NOT NULL UNIQUE,   -- hashed API key / agent credential
    status          TEXT        NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'disabled', 'revoked')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Tool catalog: every tool mcp-db implements, with its required scope.
CREATE TABLE tool_catalog (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_name      TEXT        NOT NULL UNIQUE,    -- e.g. stories.create_draft
    entity         TEXT        NOT NULL,           -- e.g. stories
    action         TEXT        NOT NULL,           -- e.g. create_draft
    access_mode    TEXT        NOT NULL DEFAULT 'read'
                   CHECK (access_mode IN ('read', 'write')),
    required_scope TEXT        NOT NULL,           -- e.g. user_id,series_id
    approval_aware BOOLEAN     NOT NULL DEFAULT false,  -- reads restricted to approved rows
    description    TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Agent tool grants: the allowlist. An agent sees/calls ONLY its rows.
CREATE TABLE agent_tools (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id    UUID        NOT NULL REFERENCES agent_registry (id) ON DELETE CASCADE,
    tool_name   TEXT        NOT NULL REFERENCES tool_catalog (tool_name) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (agent_id, tool_name)
);

-- Tool call audit: every tools/call, without secrets or full payloads.
CREATE TABLE tool_audit_log (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id    UUID        REFERENCES agent_registry (id) ON DELETE SET NULL,
    tool_name   TEXT        NOT NULL,
    user_scope  UUID,                              -- user_id the call was scoped to
    outcome     TEXT        NOT NULL
                CHECK (outcome IN ('ok', 'denied', 'not_found',
                                   'invalid_scope', 'error')),
    detail      TEXT,                              -- safe metadata only
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### Indexes

```sql
CREATE INDEX idx_series_user                  ON series (user_id);
CREATE INDEX idx_episodes_series              ON episodes (series_id, episode_number);
CREATE INDEX idx_characters_user              ON characters (user_id);
CREATE INDEX idx_char_versions_character      ON character_versions (character_id, version DESC);
CREATE INDEX idx_char_attrs_version           ON character_attributes (character_version_id);
CREATE INDEX idx_char_accessories_version     ON character_accessories (character_version_id);
CREATE INDEX idx_char_images_character        ON character_images (character_id);
CREATE UNIQUE INDEX idx_char_images_primary   ON character_images (character_id) WHERE is_primary;
CREATE INDEX idx_series_chars_series          ON series_characters (series_id);
CREATE INDEX idx_series_chars_character       ON series_characters (character_id);
CREATE INDEX idx_char_edit_requests_character ON character_edit_requests (character_id, status);
CREATE INDEX idx_stories_episode              ON stories (episode_id, version DESC);
CREATE INDEX idx_story_chars_story            ON story_characters (story_id);
CREATE INDEX idx_edit_requests_story          ON story_edit_requests (story_id, status);
CREATE INDEX idx_titles_story                 ON titles (story_id);
CREATE UNIQUE INDEX idx_titles_primary        ON titles (story_id) WHERE is_primary;
CREATE INDEX idx_continuity_series            ON continuity_notes (series_id);
CREATE INDEX idx_canon_facts_series           ON canon_facts (series_id, category, subject);
CREATE INDEX idx_canon_facts_active           ON canon_facts (series_id, status) WHERE status = 'approved';
CREATE INDEX idx_checks_series                ON continuity_checks (series_id, created_at DESC);
CREATE INDEX idx_checks_target                ON continuity_checks (target_type, target_id);
CREATE INDEX idx_conflicts_check              ON continuity_conflicts (check_id);
CREATE INDEX idx_conflicts_open               ON continuity_conflicts (status) WHERE status = 'open';
CREATE INDEX idx_timeline_series              ON timeline_events (series_id, event_order);
CREATE INDEX idx_runs_user                    ON workflow_runs (user_id, created_at DESC);
CREATE INDEX idx_runs_series                  ON workflow_runs (series_id);
CREATE INDEX idx_tasks_run                    ON workflow_tasks (run_id, status);
CREATE INDEX idx_tasks_agent                  ON workflow_tasks (agent, status);
CREATE INDEX idx_approvals_run                ON approvals (run_id);
CREATE INDEX idx_approvals_target             ON approvals (target_type, target_id);
CREATE INDEX idx_agent_tools_agent            ON agent_tools (agent_id);
CREATE INDEX idx_tool_catalog_entity          ON tool_catalog (entity);
CREATE INDEX idx_tool_audit_agent             ON tool_audit_log (agent_id, created_at DESC);
CREATE INDEX idx_tool_audit_user              ON tool_audit_log (user_scope, created_at DESC);
```

### Schema Rules

- Entities map to tables under `internal/domain/entity`; repository interfaces
  live in `internal/domain/usecase`; PostgreSQL implementations (`pgx`) live
  in `internal/adapter/postgresql`.
- mcp-db is the sole owner and access path for these shared platform tables;
  agents never connect to PostgreSQL and never define their own schema.
- auth-server owns credential, session, role, and permission tables directly
  in its own schema (`auth-server/docs/prompt.md`). Never add credential
  columns to mcp-db tables and never expose auth-server tables through tools.
- `users` holds identity only; no password hashes, tokens, or secrets.
- Character attributes live in `character_attributes` and accessories in
  `character_accessories`, never as JSON blobs on `characters` or
  `character_versions`.
- Every row is scoped to a `user_id` through its ownership chain; mcp-db must
  verify that chain before every read or write.
- Series characters links must verify the character and series share the same
  `user_id`.
- Stories, character versions, and canon facts require human confirmation
  before reaching `approved`; record `confirmed_by` and `confirmed_at`.
- Do not mutate approved versions or facts in place; create new versions or
  supersede existing facts.
- Human edit requests are stored in `story_edit_requests` and
  `character_edit_requests` and applied as new versions.
- Images are stored in object storage; the database keeps only `storage_uri`
  and metadata. Exactly one primary image per character.
- Canon facts live in `canon_facts`, not as JSON blobs on `series` or
  `episodes`; free-form observations go to `continuity_notes`.
- Keep story/character summaries, `continuity_notes`, and `timeline_events`
  up to date so future checks read current canon.
- Use parameterized queries and `context.Context` for every query.
- Multi-row mutations (version creation + status change, fact supersession,
  permission-independent approvals) run in a single transaction.
- `agent_tools` is the single source of truth for both `tools/list` filtering
  and `tools/call` authorization; the two paths must read the same grants.
- Grant changes are administrative operations performed outside the agent
  MCP surface (never via an agent-callable tool); every change is audited.
- Never delete audit rows; append only.

## Workflow

1. **Handshake / authenticate agent.**
   - Verify the presented agent credential against `agent_registry`
     (constant-time hash comparison). Unknown/disabled/revoked → reject the
     connection with `unauthorized`.
   - Bind the connection to exactly one `agent_id` for its lifetime.

2. **Serve `tools/list` (scoped).**
   - Load the agent's grants from `agent_tools` joined with `tool_catalog`.
   - Return **only** those tools, with their input schemas (including required
     scope fields). Never include ungranted tools, the catalog size, or hints
     about other agents' capabilities.

3. **Handle `tools/call`.**
    1. **Re-authorize:** confirm the exact `tool_name` is granted to the
       connection's `agent_id`. Not granted → `denied` (as if the tool does
       not exist).
    2. **Validate inputs:** types, enums, required scope fields
       (`user_id`, `series_id`, ...). Missing/invalid → `invalid_scope` /
       `invalid_input`.
    3. **Enforce ownership:** verify the ownership chain for the target rows
       within the caller's scope. Mismatch → `forbidden`; absent within scope
       → `not_found`.
    4. **Apply access rules:** read-only grants cannot mutate;
       approval-aware tools filter to `approved` rows; identity projections
       never include credential columns.
    5. **Execute:** run the parameterized query (transaction for multi-step
       mutations) with `context.Context` and timeouts.
    6. **Audit:** write a `tool_audit_log` row (agent, tool, user scope,
       outcome) — never secrets or full payloads.

4. **Return.**
   - Success → structured JSON result matching the tool's output contract.
   - Failure → structured error with machine-readable `code`
     (`unauthorized`, `denied`, `forbidden`, `invalid_scope`, `not_found`,
     `error`) and a safe message that leaks no schema, credentials, or
     cross-user existence.

5. **Grant lifecycle (administrative, out-of-band).**
   - Registering agents, defining tools, and changing grants happen via
     admin migration/config paths — never through agent-callable tools.
   - Grant changes take effect on the next `tools/list` / `tools/call`;
     revoked agents are disconnected and all their subsequent calls denied.
