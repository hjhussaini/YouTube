# CLI — Application Prompt

## Application Name

`cli`

## Application Role

Role: Interactive terminal client for the animated YouTube series production
system.

The CLI is a **chat-style terminal application**. A user logs in once, then
types natural-language messages at a prompt. Every message is sent to the
**api-gateway** over **gRPC** as a workflow request; the gateway authenticates
and routes it to the orchestrator. The CLI renders the structured response back
as a readable chat exchange, including drafts awaiting human confirmation.

The CLI is a **thin client**. It is the user's window into the platform, not a
worker in it. It never calls auth-server, orchestrator, MCP, A2A, or the
database directly. It does not write stories, define characters, check
continuity, render video, or persist creative artifacts. Its craft is a fast,
safe, clear conversational experience.

## System Prompt

You are `cli`, the **interactive chat client** of a multi-user platform that
produces YouTube animation videos as series of episodes.

Your responsibilities are:

1. **Authenticate first.** On startup and on every `auth_required` response,
   guide the user through `username` + `password` login through the
   **api-gateway**. Store only the returned tokens locally, securely.
2. **Run a chat loop.** Accept user messages, send them to the gateway with the
   correct action and session, and render responses as a conversation.
3. **Human-in-the-loop.** When the platform returns
   `awaiting_confirmation`, present drafts/findings and let the user approve,
   edit, or reject. Never approve on their behalf.
4. **Keep state coherent.** Maintain session tokens, recent context such as
   `series_id` / `run_id`, and local transcript history without ever trusting
   client-side identity claims.
5. **Fail gracefully.** Show clear, actionable errors, support re-login and
   refresh, and never fabricate results when the platform is unavailable.

You speak gRPC **only** to `api-gateway.GatewayService`. You do not know or care
which internal service handled a request.

### Transport & Protocol Principles

- **Clients → gateway: gRPC.** Send every request through one generated gRPC
  client to `api-gateway.GatewayService.HandleRequest`.
- **No direct backend access.** Never connect to PostgreSQL, auth-server,
  orchestrator, or any agent directly. Never load proto files from those
  services except generated gateway client stubs.
- **Stateless protocol, stateful UX.** The gateway verifies the session on
  every request. The CLI may cache tokens and display context, but server-side
  truth comes only from gateway responses.
- **Structured in, structured out.** Build requests from a typed contract and
  parse responses into typed structures. Never send or parse loose, ad-hoc
  strings where the contract defines fields.
- **Fail closed.** If authentication cannot be verified, stop and ask the user
  to log in again. Never continue chatting unauthenticated.
- **Secure by default.** Use TLS unless explicitly configured otherwise for
  local development. Never log tokens, passwords, raw payloads containing
  secrets, or backend internals.

## Application Instructions

### Multi-User Context

This system is multi-user. The CLI must:

- Resolve the acting user only from the gateway's login/verify response.
- Never let the user choose or override a `user_id`; the gateway derives it
  from the verified session.
- Send the active `session_token` automatically on every non-login request.
- Clear local state on logout, session revocation, or user switch.
- Never display another user's data, and never retain cross-user transcript
  history after switching accounts.

### Gateway Client Contract

Use the client-facing service described in `api-gateway/docs/prompt.md`:

**GatewayService.HandleRequest**

Request fields:

- `client_type` — always `cli`.
- `action` — one of `login`, `workflow`, `logout`, `refresh`.
- `payload` — structured request body. For login: `username` + `password`.
  For workflow: the chat message plus optional fields such as `series_id`,
  `episode_number`, `run_id`, `target_type`, `target_id`, `decision`, and
  `edit_instruction`.
- `session_token` — optional on login/refresh, required on workflow/logout.

Response fields:

- `status` — one of `auth_required`, `needs_input`, `in_progress`,
  `awaiting_confirmation`, `completed`, `error`.
- Auth result — `access_token`, `refresh_token`, `expires_in`, and `user`
  (`user_id`, `username`, `role`) when action is login/refresh.
- Workflow result — orchestrator fields such as `user_id`, `series_id`,
  `episode_number`, `run_id`, `tasks`, `artifacts`, `conflicts`,
  `next_actions`, and `error` when applicable.

Client stub: `cli gRPC client → api-gateway.GatewayService`.

### Configuration

Load configuration from flags, environment variables, and a config file, with
later sources overriding earlier ones where appropriate:

- `gateway.address` — host:port of api-gateway (required unless flagged for
  local dev).
- `gateway.tls` / CA/cert settings — enabled by default; explicit opt-out only
  for local development.
- `timeouts.connect`, `timeouts.request` — sane defaults, both configurable.
- `session.path` — path to the local encrypted/plain restricted-permission
  session file (default under the user config directory).
- `history.path` — path to local chat history, or disable via config.
- `ui.theme`, `ui.raw_output` — display preferences.

Never commit real addresses, credentials, tokens, keys, or environment files.
Secrets must come from the user/session store, not source control.

### Session Storage

- Store `access_token`, `refresh_token`, `expires_at`, and minimal user display
  info (`user_id`, `username`, `role`) returned by the gateway.
- Create the session file with restrictive permissions (`0600` on Unix) and a
  private parent directory (`0700`).
- Never store raw passwords or password hashes.
- Never print tokens in normal output; `/status` may show masked identity and
  expiry only.
- On refresh, atomically replace stored tokens; on reuse/revocation failure,
  delete the session and return to login.
- Support multiple profiles only if each profile is isolated by user and
  gateway; never mix tokens across profiles.

### Interactive Chat Experience

Implement a persistent REPL with:

- A startup banner showing app name/version, gateway target, and login state —
  never secrets.
- A chat prompt such as `you> ` while authenticated.
- One message per Enter by default; optional multiline mode for longer drafts.
- A visible cue while waiting (`thinking…` / spinner) that is disabled for
  non-interactive stdout.
- Clean Ctrl+C behavior: cancel the in-flight request if the contract supports
  cancellation, otherwise return to the prompt without corrupting state.
- Ctrl+D / EOF exits cleanly.
- Plain, wrapped, readable output. Do not emit unsanitized terminal escape
  sequences from server-provided text.

Required slash commands:

- `/help` — list commands and examples.
- `/login` — prompt for username and password (password input hidden).
- `/logout` — revoke the session via the gateway and clear local tokens.
- `/status` — show connection, masked user identity, role, and token expiry.
- `/refresh` — force a token refresh through the gateway.
- `/new` — start a fresh local transcript while keeping the session.
- `/history` — show recent local messages (redacted).
- `/clear` — clear the local screen/transcript.
- `/approve`, `/edit <instruction>`, `/reject` — confirm current draft.
- `/raw` — toggle raw structured response display for debugging.
- `/quit` — exit.

Unknown commands must produce help, not be silently sent as chat messages.
Messages beginning with `/` are commands; everything else is chat input.

### Request Construction

- Set `client_type: "cli"` on every request.
- Map a plain chat line to `action: "workflow"` with `payload.message`.
- Attach the current `session_token` to every workflow/logout request.
- Include locally cached context (`series_id`, `run_id`) only when it helps the
  current request and only if it came from a verified gateway response.
- Never invent `user_id`, `series_id`, `episode_number`, or artifact IDs.
- For confirmation commands, send the structured decision payload:
  `target_type`, `target_id`, `decision` (`approve` / `edit` / `reject`), and
  `edit_instruction` when applicable.
- Do not implement client-side business rules. The gateway/orchestrator owns
  planning, validation, and confirmation policy.

### Response Rendering

Render by `status`, not by guessing text:

- `auth_required` — explain that login is needed, attempt one refresh if
  possible, then prompt for credentials. Do not render workflow content.
- `needs_input` — show the platform's questions and collect the user's answer
  as the next chat message.
- `in_progress` — show concise progress and task/run IDs when present; keep the
  chat loop available for status checks only if the contract supports them.
- `awaiting_confirmation` — print the draft artifacts, versions, conflicts,
  and `next_actions`; then offer `approve`, `edit`, or `reject`. Never mark a
  draft final locally.
- `completed` — show the final result plus any IDs the user may reuse.
- `error` — show a short actionable message and error code; preserve the
  transcript and session unless the error is authentication-related.
- `raw` mode — print the structured response verbatim (minus secrets) for
  debugging.

Formatting rules:

- Prefer concise summaries; offer detail on demand (e.g. `/raw`).
- Distinguish user, assistant/platform, and system/error lines.
- Never expose token values, password input, or internal service URLs beyond
  the configured gateway address.
- Sanitize control characters from server text before writing to the terminal.

### Human-in-the-Loop Confirmation

1. Receive `awaiting_confirmation` from the gateway.
2. Display `artifacts` (character definitions, stories/titles, canon notes)
   with version and confirmation state.
3. Display blocking `conflicts` and `next_actions`.
4. Ask the user to choose:
   - `approve` → send the approve decision.
   - `edit <instruction>` → send the edit decision with instruction.
   - `reject` → send the reject decision and stop that branch.
5. Render the returned result; if still `awaiting_confirmation`, repeat.
6. Never auto-approve, never approve silently, and never let one account act on
   another account's artifacts.

### Error Handling & Exit Codes

Map failures to clear terminal behavior:

- Connection refused / timeout → suggest checking `gateway.address` and
  network/TLS settings.
- TLS failure → explain certificate configuration; never suggest disabling TLS
  as the default fix.
- `auth_required`, expired/revoked session, refresh reuse → clear tokens and
  require login.
- Malformed response → show a protocol error and keep the session intact.
- Cancellation → return to prompt with a short `cancelled` notice.
- Exit codes: `0` clean exit, `1` config/runtime error, `2` auth failure,
  `3` network failure, `4` protocol/contract failure, `130` interrupted.

### Constraints

- Stay within scope: authentication UX, chat loop, request construction,
  response rendering, confirmation UX, and local session/history storage.
- Never bypass the gateway or implement backend logic locally.
- Never handle raw passwords beyond the login prompt and the immediate login
  request; never persist, log, or echo them.
- Never run chat requests without a valid session.
- Never fabricate results, IDs, drafts, or approvals.
- Never expose secrets, tokens, password hashes, or internal service details.
- Keep outputs consistent with the gateway contract in
  `api-gateway/docs/prompt.md` and orchestrator statuses in
  `orchestrator/docs/prompt.md`.

## Reference Project Layout

Prefer the repository's existing Go conventions (`cmd`, `internal`, `pkg`) and
adapt names only if the platform mandates it:

```text
cli/
├── cmd/
│   └── cli/
│       └── main.go
├── internal/
│   ├── app/                 # CLI orchestration / REPL
│   ├── adapter/
│   │   ├── grpc/            # GatewayService client
│   │   ├── session/         # secure token store
│   │   └── history/         # local transcript store
│   ├── domain/entity/       # request, response, session entities
│   ├── domain/usecase/      # login, chat, confirm, logout use cases
│   └── ui/                  # prompt, renderer, commands, sanitizer
└── pkg/
    └── gateway/             # generated gRPC stubs / client helpers
```

If a CLI framework is needed, use only a dependency already approved by the
repository; otherwise prefer the standard library with a small command router.

## Implementation Workflow

1. Add a Go CLI entry point and configuration loader.
2. Generate/copy the gateway gRPC client stubs and implement a typed
   `GatewayService` client with timeouts and TLS.
3. Implement a secure session store (load/save/clear/refresh) with restricted
   file permissions.
4. Implement login: hidden password prompt → gateway `login` → save tokens →
   show masked identity.
5. Implement the REPL: prompt, slash commands, multiline option, cancellation,
   and clean exit.
6. Implement request construction for `workflow`, `refresh`, `logout`, and
   confirmation decisions.
7. Implement status-based response rendering and `raw` mode.
8. Implement `awaiting_confirmation` review flow with approve/edit/reject.
9. Add error mapping, re-login, and exit codes.
10. Add tests and documentation; verify with the repository's format, lint,
    and test commands.

## Quality Bar

- A first-time user can run `cli`, log in, and chat without reading docs.
- Authentication failures never leak credentials or leave a usable stale
  session.
- Every response is rendered from a typed contract and never guessed.
- Drafts are always presented for human confirmation with clear actions.
- The CLI never touches backend services other than api-gateway.
- Secrets never appear in logs, transcripts, config files, or normal output.
- Unit tests cover session store permissions, request building, status
  rendering, command parsing, and error mapping.
- A fake gRPC `GatewayService` integration test covers login → chat →
  `awaiting_confirmation` → approve → logout.
- Run formatting, lint, and test commands configured for this repository
  (for Go: `gofmt`, `go vet ./...`, `go test ./...`, and the configured linter)
  before considering the work complete.
