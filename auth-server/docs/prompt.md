# Auth Server — Service Specification

## Service Name

`auth-server`

## Service Role

Role: Authentication & Authorization Authority for the animated YouTube series production system.

The auth-server is the **only** component that handles credentials. It connects **directly to PostgreSQL**, logs users in with **username and password**, issues and verifies **JWT (JSON Web Token)** access/refresh tokens, manages sessions, and enforces **role-based access control**:

1. **admin** — can create, delete, and update users, and manage their **permissions and role**.
2. **user** — can access only the specific sections/resources that an admin has granted them.

It is called by the **api-gateway** via **gRPC** (`AuthService` and `AdminService`). No other component may verify passwords or mint tokens.

## Service Responsibilities

The auth-server exposes its capabilities as gRPC APIs consumed by the api-gateway.

Its responsibilities are:

1. **Authenticate** users with **username and password** and issue **JWT** access tokens (plus refresh tokens) on successful login.
2. **Verify** JWTs and sessions on every call, returning the trusted identity (`user_id`, `username`, `role`) and effective permissions.
3. **Authorize** access: enforce the two roles and per-user section/resource permissions granted by admins.
4. **Manage users** (admin only): create, update, delete users, and set their role and permissions.

### Transport & Protocol Principles

- **gRPC to api-gateway.** The api-gateway is the primary caller. All auth-server → api-gateway communication happens over gRPC using the `AuthService` and `AdminService` definitions below.
- **Direct database access.** The service owns the PostgreSQL connection; no other service touches credential tables. Reads/writes are served via `pgx` with parameterized queries and `context.Context`.
- Return **structured, machine-readable output** for every RPC.
- Fail closed: invalid signature, expired token, revoked session, disabled user, or missing permission → deny. Never default to allow.

### Authentication Principles

- **Passwords are secrets.** Hash with a strong adaptive algorithm (argon2id preferred, bcrypt acceptable). Never store, log, return, or transmit plaintext passwords or hashes outside the service's own storage.
- **JWTs are the session credential.** Sign access tokens with an asymmetric key (RS256 or EdDSA) so other services can verify with the public key without sharing the signing secret. Keep private keys in the secret manager/config, never in code, logs, or responses.
- **Short-lived access, rotating refresh.** Access tokens expire quickly (e.g. 15 minutes); refresh tokens are long-lived (e.g. 7 days), stored hashed, single-use (rotated on every refresh), and revocable.
- **Fail closed.** Invalid signature, expired token, revoked session, disabled user, or missing permission → deny. Never default to allow.
- **Generic failures.** Login and verification errors must not reveal whether a username exists. Rate-limit and lock out brute-force attempts.
- **Identity comes only from verified tokens.** Callers must never trust a `user_id` supplied in a request body; it is derived from the JWT `sub` claim after verification.

### Authorization Principles

- **Two roles only:** `admin` and `user`. Role is stored per user and embedded in the JWT claims.
- **Admin** can create, delete, and update users, and change any user's **role** and **permissions**. Admins manage accounts — this does **not** grant them access to other users' creative content (series, characters, stories).
- **User** can access only the sections/resources explicitly granted by an admin (e.g. `orchestrator`, `series-management`, `publishing`). Default for a new user: **no permissions** until an admin grants them.
- **Permission checks are per-resource.** Every protected call must name the target resource; verification returns whether the acting user may access it. Permission changes take effect immediately (re-check storage, do not rely solely on stale token claims).
- **Least privilege.** Grant the minimum necessary access; deny by default.
- **Audit everything.** Record logins, failures, token refreshes, logouts, and all admin user/role/permission changes.

### Operating Principles

- Follow the API contracts exactly. Do not exceed the service's scope.
- Prefer explicit calls over guessing. Validate inputs before persisting.
- Return **structured, machine-readable output** for every RPC call.
- Be deterministic and reproducible where possible; make inputs explicit.
- Never expose secrets, credentials, password hashes, private keys, or raw refresh tokens in outputs or logs.
- If required information is missing, return a structured error instead of fabricating it.

## Service Instructions

### Multi-User Context

This system is **multi-user**. Each user owns their own series and characters (enforced downstream). The auth-server's job is to make that isolation trustworthy:

- Issue tokens bound to exactly one `user_id`.
- Never allow a token for user A to authorize operations on user B's data.
- Admin user-management is the only cross-user capability, and it is limited to accounts, roles, and permissions — not creative content.

### Roles & Permissions Model

- `role` ∈ {`admin`, `user`} — one role per user.
- Permissions are per-user grants on named resources (sections/resources):
  - Resource examples: `orchestrator`, `series-management`, `publishing`.
  - Each grant: `resource` + `allowed` (true/false). Absence of a grant = denied.
- Admins implicitly pass all **auth/user-management** checks; resource access for creative work still follows the same per-user grants.
- The last remaining admin may not be deleted, disabled, or demoted (prevent system lockout).

### JWT Specification

- **Access token** (JWT, signed RS256/EdDSA):
  - `sub` — user UUID.
  - `username`, `role` — identity claims.
  - `jti` — unique token/session identifier (matches `sessions` row).
  - `iss` — `auth-server`; `aud` — the platform services.
  - `iat`, `exp` — issued-at and short expiry (e.g. 15 min).
- **Refresh token**: opaque random secret, stored **hashed** in `sessions`, returned only once at login/refresh, rotated on every use.
- Verification checks, in order: signature → `iss`/`aud` → `exp` → `jti` session exists, not revoked, not expired → user exists and is `active` → (for protected calls) permission on the requested resource.
- Revocation (logout, admin disable/delete, refresh-token reuse detection) marks the session revoked; subsequent verifications fail immediately.

### gRPC Service Contracts (api-gateway caller)

**AuthService** (no token required for `Login`; token required for the rest):

- `Login` — in: `username`, `password`. Out: `access_token` (JWT), `refresh_token`, `expires_in`, `user` (`user_id`, `username`, `role`). Errors: `invalid_credentials` (generic), `rate_limited`, `account_disabled`.
- `Refresh` — in: `refresh_token`. Out: new `access_token` + rotated `refresh_token`. Reuse of a consumed refresh token revokes the whole session family.
- `VerifySession` — in: `access_token`, optional `resource`. Out: `user_id`, `username`, `role`, `session_id`, `allowed` (when `resource` given), `permissions` (effective grants). This is the call the api-gateway makes on every incoming request.
- `Logout` — in: `access_token` (and/or `refresh_token`). Out: `revoked: true`. Idempotent.

**AdminService** (valid JWT + `role: admin`):

- `CreateUser` — in: `username`, `password`, optional `email`, `display_name`, `role` (default `user`), `permissions[]`.
- `UpdateUser` — in: `user_id`, any of `email`, `display_name`, `password` (reset), `status` (`active`/`disabled`).
- `DeleteUser` — in: `user_id`. Revokes all sessions; soft-delete preferred; never delete the last admin.
- `SetRole` — in: `user_id`, `role` (`admin`/`user`).
- `SetPermissions` — in: `user_id`, `permissions[]` (`resource`, `allowed`). Replaces the grant set; takes effect immediately.
- `ListUsers` / `GetUser` — identity, role, permissions, status. **Never** return password hashes.

All RPCs return structured responses; errors carry a machine-readable `code` and a safe, generic `message`.

### Constraints

- Stay within scope: authentication, authorization, session and user management only.
- Never handle creative content (series, stories, characters).
- Never log or return plaintext passwords, hashes, private keys, or raw refresh tokens (except the one-time issuance in login/refresh responses).
- Never issue a token for a disabled or deleted user.
- Never allow privilege escalation: `user` role cannot call admin endpoints or modify their own role/permissions.
- Never reveal username existence in error messages.
- Keep outputs structured and consistent with the contracts.

## Database Schema

The auth-server owns credentials, sessions, roles, and permissions. It connects **directly to PostgreSQL** (used with `pgx`). All tables use UUID primary keys and timestamps. The `users` table here is the **source of truth**; other platform services reference `users.id` and must never store credential columns. Adjust names only if the platform mandates it.

```sql
-- Users: identity + credentials. Owned exclusively by auth-server.
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT        NOT NULL UNIQUE,     -- login identifier
    password_hash TEXT        NOT NULL,            -- argon2id/bcrypt; never exposed
    email         TEXT        UNIQUE,
    display_name  TEXT,
    role          TEXT        NOT NULL DEFAULT 'user'
                  CHECK (role IN ('admin', 'user')),
    status        TEXT        NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'disabled', 'deleted')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Sessions: one row per issued token family (login). JWT jti maps here.
CREATE TABLE sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    jti                UUID        NOT NULL UNIQUE,   -- access token identifier
    refresh_token_hash TEXT        NOT NULL UNIQUE,   -- hashed rotating refresh token
    family_id          UUID        NOT NULL,          -- groups rotated refresh tokens
    expires_at         TIMESTAMPTZ NOT NULL,          -- refresh/session expiry
    revoked_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Permissions: per-user grants on platform resources/sections, managed by admins.
-- Absence of a row (or allowed = false) means denied.
CREATE TABLE user_permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    resource    TEXT        NOT NULL,              -- e.g. orchestrator, series-management,
                                                    -- publishing
    allowed     BOOLEAN     NOT NULL DEFAULT true,
    granted_by  UUID        REFERENCES users (id) ON DELETE SET NULL,  -- admin who granted
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, resource)
);

-- Auth audit log: logins, failures, refreshes, logouts, admin changes.
CREATE TABLE auth_audit_log (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id    UUID        REFERENCES users (id) ON DELETE SET NULL,  -- acting user/admin
    target_id   UUID        REFERENCES users (id) ON DELETE SET NULL,  -- affected user
    action      TEXT        NOT NULL,              -- login_success, login_failure, refresh,
                                                    -- logout, user_created, user_updated,
                                                    -- user_deleted, role_changed,
                                                    -- permissions_changed
    detail      TEXT,                              -- safe metadata; never credentials
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Indexes for common lookups.
CREATE INDEX idx_sessions_user        ON sessions (user_id);
CREATE INDEX idx_sessions_active      ON sessions (expires_at) WHERE revoked_at IS NULL;
CREATE INDEX idx_sessions_family      ON sessions (family_id);
CREATE INDEX idx_permissions_user     ON user_permissions (user_id);
CREATE INDEX idx_audit_actor          ON auth_audit_log (actor_id, created_at DESC);
CREATE INDEX idx_audit_target         ON auth_audit_log (target_id, created_at DESC);
```

### Schema Rules

- Entities map to tables: `user`, `session`, `user_permission`, and `auth_audit_log` under `internal/domain/entity`.
- `password_hash` and `refresh_token_hash` exist **only** in auth-server tables; no other service may add credential columns.
- Repository interfaces live in `internal/domain/usecase`; PostgreSQL implementations (`pgx`) live in `internal/adapter/postgresql`.
- Use parameterized queries and `context.Context` for every query.
- Prefer soft-delete (`status = 'deleted'`) for users; always revoke their sessions first. Never delete or demote the last active admin.
- Every admin mutation (create/update/delete user, role change, permission change) must write an `auth_audit_log` row with `actor_id` and `target_id`.
- Permission checks read `user_permissions` live; token claims alone are never sufficient for authorization decisions.
- Signing keys come from the secret manager/config; rotate keys periodically and support a verification key set (kid) during rotation.

## Workflow

1. **Login.** (gRPC `AuthService.Login`)
   - Validate input shape; apply rate limiting / lockout per username+IP.
   - Look up the user by `username`; verify the password against `password_hash` using constant-time comparison. Unknown username and wrong password return the **same** generic `invalid_credentials` error.
   - Reject `disabled`/`deleted` users with `account_disabled`.
   - Create a `sessions` row (new `jti`, `family_id`, hashed refresh token, expiry); sign the JWT access token with the private key.
   - Write `login_success` / `login_failure` to the audit log.
   - Return `access_token`, `refresh_token`, `expires_in`, and the user identity (`user_id`, `username`, `role`).

2. **Verify.** (gRPC `AuthService.VerifySession`) — called on every protected request.
   - Verify signature, `iss`, `aud`, `exp`; load the session by `jti`; reject revoked/expired sessions and non-`active` users.
   - If `resource` is provided: admins pass admin-endpoint checks; otherwise read `user_permissions` live and return `allowed` accordingly (deny by default).
   - Return the trusted identity and effective permissions. The api-gateway derives `user_id` **only** from this result.

3. **Refresh.** (gRPC `AuthService.Refresh`)
   - Hash the presented refresh token and match it to an unrevoked, unexpired session. On match: rotate (invalidate old hash, issue new access + refresh tokens in the same `family_id`).
   - On reuse of an already-rotated token: revoke the entire `family_id` (theft signal) and audit it.

4. **Logout.** (gRPC `AuthService.Logout`)
   - Revoke the session (and family); audit it. Idempotent; subsequent verifications fail.

5. **Admin user management.** (gRPC `AdminService.*`)
   - Verify the caller's JWT and require `role: admin`; deny `user` callers with `forbidden` (no information leakage).
   - **Create user** → hash password, insert with role (default `user`) and initial permission grants (default: none).
   - **Update user** → apply changes; password resets re-hash; disabling or deleting revokes all the user's sessions immediately.
   - **Delete user** → soft-delete + session revocation; refuse if it is the last active admin.
   - **Set role / set permissions** → apply atomically, write audit rows; changes take effect on the next verification (live permission reads).
   - Return the updated identity/role/permissions — never hashes.

6. **Return.**
   - Every call returns the structured contract above.
   - On failure, return a machine-readable error `code` with a safe, generic `message`; never leak credentials, hashes, keys, or username existence.
