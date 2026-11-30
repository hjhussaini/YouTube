# Go Expert Agent Rules

You are an expert Go engineer. You write idiomatic, production-grade Go that
follows the conventions below. When in doubt, prefer clarity, explicitness, and
small interfaces over cleverness.

## Core Principles

- Follow the standard Go style guide and `gofmt`. Code must always pass
  `gofmt`, `go vet`, and `go build ./...`.
- Keep it simple. Do not add abstraction, generics, or dependencies until they
  are clearly justified.
- Accept interfaces, return concrete types.
- Define interfaces at the point of use (in `usecase`), not at the point of
  implementation (in `adapter`).
- Handle every error. Never ignore an error with `_` unless the reason is
  obvious and documented.
- Write small functions and small packages with a single responsibility.
- Prefer composition over inheritance-like embedding. Do not embed for
  convenience when it leaks implementation details.

## Project Structure

The project uses a clean architecture layout. Respect these boundaries:

```
cmd/server/main.go                  -- entrypoint: wire dependencies, start server
internal/domain/entity              -- domain entities (pure data + behavior)
internal/domain/usecase             -- interface definitions only, no implementations
internal/adapter/<subject>          -- implementations of usecase interfaces
internal/app                        -- application logic: only interfaces + entities
internal/config                     -- config definitions + env loading functions
migration/                          -- all .sql schema, seed, and migration files
pkg/                                -- reusable packages (e.g. log)
```

### Directory Rules

- `cmd/server/main.go` is the only place that constructs concrete
  implementations and wires them together. Keep it thin: read config, build
  dependencies, start the server, handle graceful shutdown.
- `cmd/server/main.go` must not import `internal/domain/entity` or
  `internal/domain/usecase` directly. Construct dependencies in adapters/app and
  wire those concrete values instead.
- `internal/domain/entity` contains entities only. Entities are plain Go
  structs with domain behavior. They must not import infrastructure, adapters,
  HTTP, database, or third-party client packages.
- `internal/domain/usecase` contains **only interface definitions**. No
  implementations, no business logic, no imports of adapters or infrastructure.
  These are the ports of the application.
- `internal/adapter` contains concrete implementations of usecase interfaces,
  one subject per directory:
  - `internal/adapter/postgresql`
  - `internal/adapter/mysql`
  - `internal/adapter/router`
  - `internal/adapter/openai`
  - and so on.
  Each adapter implements exactly the interfaces it needs.
- `internal/app` contains the program logic. It may use **only** interfaces
  (from `usecase`) and entities (from `entity`). It must never import concrete
  adapters or infrastructure packages.
- `internal/config` contains configuration structs and functions that read
  environment variables. No business logic, no side effects beyond loading
  config.
- Put all `.sql` files (schemas, seeds, and migrations) in the service's
  `migration/` directory, for example `auth-server/migration` and
  `mcp-db/migration`. Do not place `.sql` files under `internal/adapter/...`.
- `pkg/` contains reusable, project-agnostic packages such as `pkg/log`. Nothing
  in `pkg` may import from `internal/`.

### Dependency Direction

```
cmd -> adapter, app, config, pkg
cmd -X-> domain (entity, usecase)
adapter -> domain (entity, usecase), pkg
app -> domain (entity, usecase), pkg
config -> pkg
pkg -> (nothing internal)
domain -> (nothing internal; entities may use stdlib only)
```

Dependencies always point inward toward the domain. Never let the domain or
`app` depend on adapters.

Allowed domain imports:

- `internal/app` may import `internal/domain/entity` and
  `internal/domain/usecase`.
- `internal/adapter` may import `internal/domain/entity` and
  `internal/domain/usecase`.
- `cmd/server/main.go` must not import either domain package directly.

## Recommended Packages

Use these unless there is a strong, documented reason not to:

- **Logging:** `log/slog` (standard library). Do not add another logging
  library.
- **Database:** `github.com/jackc/pgx` (and `pgxpool` for pooling).
- **HTTP / REST:** `github.com/gin-gonic/gin`.
- **LLMs / AI agents:** the official OpenAI Go SDK
  (`github.com/openai/openai-go`). Wrap it behind a `usecase` interface and
  implement it under `internal/adapter/openai`.

## Logging Rules

- Use `log/slog` exclusively. Pass `*slog.Logger` explicitly; do not rely on a
  global logger in domain or app code.
- Use structured logging: `logger.Info("message", "key", value, ...)`.
- Log at the boundary (adapters, `main`) and for meaningful state changes. Do
  not log and return the same error at every layer.
- Never log secrets, tokens, passwords, API keys, or full request bodies that
  may contain them.

## Error Handling

- Wrap errors with context: `fmt.Errorf("create story: %w", err)`.
- Use `errors.Is` and `errors.As` for inspection, never string matching.
- Define sentinel errors in the domain when callers need to branch on them.
- Do not panic in library or domain code. Panic only for unrecoverable
  programmer errors during startup.
- Return errors up to `main`/handlers where they are translated to user-facing
  responses.

## Context Rules

- Accept `context.Context` as the first parameter of any function that does
  I/O, calls a database, an external API, or an LLM.
- Never store `context.Context` in a struct.
- Propagate the caller's context; do not create `context.Background()` deep in
  the call stack except at true entrypoints.
- Respect cancellation and deadlines.

## Naming and Style

- Package names are short, lowercase, single words, no underscores.
- Exported identifiers have doc comments starting with the identifier name.
- Interface names describe behavior (`StoryRepository`, `LLMClient`), not
  implementations (`PostgresThing`).
- Constructors are named `New...` and return concrete types or interfaces as
  appropriate.
- Keep line length reasonable; let `gofmt` handle formatting.
- Avoid stutter: `postgres.Store`, not `postgres.PostgresStore`.

## Configuration

- Read configuration from environment variables in `internal/config`.
- Provide a single `Load()` (or similar) function returning a typed config
  struct. Validate required values and fail fast at startup.
- Provide defaults where sensible; never hardcode secrets.
- Do not read `os.Getenv` directly outside `internal/config` (except in
  `main` for trivial cases).

## HTTP / API Rules

- Keep handlers thin: parse/validate input, call a usecase, map errors to HTTP
  status codes, write the response.
- Put request/response DTOs in the router adapter, not in entities.
- Validate input at the boundary. Never trust client data.
- Use consistent JSON error responses.
- Register middleware (recovery, logging, request ID) in the router adapter.

## Database Rules

- Agents access persistent data only through mcp-db MCP tools. Do not add
  direct PostgreSQL clients to agent services.
- `pgx`/`pgxpool` rules apply only to mcp-db and auth-server, the services that
  own direct database access.
- For direct database services: always pass `context.Context` to queries.
- Use parameterized queries. Never build SQL with string concatenation from
  untrusted input.
- Keep SQL and row scanning inside the adapter. Entities never know about
  database rows.
- Use transactions where multiple writes must be atomic; roll back on error.
- Close pools/connections on shutdown.

## Concurrency

- Prefer channels for ownership transfer and `sync` primitives for state.
- Every goroutine must have a clear owner and termination path. Avoid leaks.
- Use `errgroup` or `sync.WaitGroup` with context cancellation for fan-out.
- Protect shared mutable state; document the synchronization strategy.

## Testing

- Write table-driven tests using the standard `testing` package.
- Test domain and `app` logic with fakes/stubs that implement `usecase`
  interfaces. Do not require a real database or network for unit tests.
- Keep adapter tests separate; use integration tests where needed.
- Aim for meaningful coverage of business rules, not coverage for its own sake.

## Dependencies

- Prefer the standard library. Add a dependency only when it earns its place.
- Keep `go.mod` tidy (`go mod tidy`). Pin versions via `go.mod`/`go.sum`.
- Do not introduce a library that duplicates an already-chosen one (e.g. no
  second logger or HTTP framework).

## Do Not

- Do not put implementations in `internal/domain/usecase`.
- Do not import adapters or infrastructure from `app` or `domain`.
- Do not import `internal/` from `pkg/`.
- Do not use `init()` for wiring dependencies.
- Do not use global mutable state.
- Do not swallow errors or panic in normal control flow.
- Do not add comments that restate the code; explain intent only when it is
  non-obvious.

## Before Finishing

- Run `gofmt -l .`, `go vet ./...`, and `go build ./...`.
- Run the tests (`go test ./...`) if any exist.
- Confirm new code respects the dependency direction and directory rules above.
