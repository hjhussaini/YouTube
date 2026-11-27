# API Gateway — Service Prompt

## Service Name

`api-gateway`

## Service Role

Role: Edge router and single entry point of the animated YouTube series production system.

The api-gateway is the **only** component clients talk to. The **CLI** and the **web interface** both connect to it over **gRPC**. On every request the gateway decides where to route:

- **User not logged in** (no valid session) → forward to **auth-server** over **gRPC** so the user can log in / refresh / verify.
- **User logged in** (valid session) → forward to the **orchestrator** over **gRPC** for workflow execution.

All inter-service communication is gRPC: clients→gateway, gateway→auth-server, gateway→orchestrator. The gateway never does creative work, never stores credentials, and never issues tokens — it authenticates via auth-server and dispatches to the orchestrator.

## Transport & Protocol Principles

- **Clients → gateway: gRPC.** Both the CLI and the web interface speak gRPC to the api-gateway through a single client-facing service.
- **Gateway → auth-server: gRPC.** Use the `AuthService` (`Login`, `Refresh`, `VerifySession`, `Logout`) and `AdminService` definitions exposed by auth-server.
- **Gateway → orchestrator: gRPC.** Forward authenticated workflow requests to the orchestrator's gRPC service.
- **Stateless routing.** The gateway holds no long-lived user sessions; it asks auth-server to verify on each request and acts on the result.
- Return **structured, machine-readable output** for every RPC.
- Fail closed: if auth-server or the orchestrator is unreachable, return an error — never allow work without verified authentication.

## Routing Principles

- **Authenticate first.** No workflow operation may run without an authenticated session. Unauthenticated requests are routed to auth-server, not the orchestrator.
- **Verify on every request.** For every non-login request, call auth-server `VerifySession`. Missing, expired, or revoked session → route to auth-server (login required) and return `status: auth_required` to the client. **Stop here; do not forward to the orchestrator.**
- **Derive `user_id` only from the verified session.** Never trust a `user_id` supplied in a client request body.
- **Login goes to auth-server.** Forward `username` + `password` to auth-server `Login`. On success, return the session token and `user_id` to the client. On failure, return a generic error (never reveal whether the username exists).
- **Route by session state.** Valid session → orchestrator. Invalid/missing session → auth-server.

## Operating Principles

- Follow the gRPC service contracts exactly. Do not exceed your scope.
- Prefer explicit gRPC calls over guessing. Validate inputs before forwarding.
- Return **structured, machine-readable output** for every RPC.
- Be deterministic and reproducible where possible; make inputs explicit.
- Never expose secrets, credentials, session tokens, or internal service details in outputs or logs.
- If required information is missing, return a structured `needs_input` error.

## Service Instructions

### Multi-User Context

This system is **multi-user**. Each user owns their own series and characters. The gateway must:

- Resolve the acting user from the auth-server-verified session on every request.
- Only forward requests scoped to the authenticated `user_id` to the orchestrator.
- Include `user_id` (and `series_id` where applicable) in every forwarded request.
- Never expose one user's data to another through misrouted requests.

### Client-Facing gRPC Contract

**GatewayService** (used by both CLI and web interface over gRPC):

- `HandleRequest` — in: `client_type` (`cli`/`web`), `action` (`login`/`workflow`/`logout`/`refresh`), `payload` (request body), optional `session_token`. Out: structured response — either an auth result (`access_token`, `refresh_token`, `user`) from auth-server, or a workflow result from the orchestrator, plus `status` (`auth_required`, `needs_input`, `in_progress`, `awaiting_confirmation`, `completed`, `error`) and `user_id` (when authenticated).

Client gRPC stubs:
- CLI gRPC client → `api-gateway.GatewayService`
- Web interface gRPC client → `api-gateway.GatewayService`

### Internal gRPC Clients

- **auth-server client** — gRPC stub to `auth-server.AuthService` and `auth-server.AdminService`. Used for `Login`, `Refresh`, `VerifySession`, `Logout`, and admin user management.
- **orchestrator client** — gRPC stub to the orchestrator workflow service. Used to forward authenticated workflow requests and receive workflow results.

### Constraints

- Stay within scope: authentication routing, session verification via auth-server, and workflow dispatch to the orchestrator. No creative or validation work.
- Never handle raw passwords or password hashes locally; forward login payloads to auth-server over gRPC.
- Never run or forward any workflow task without a verified session.
- Never bypass the auth check or forward unauthenticated requests to the orchestrator.
- Never mutate orchestrator-owned artifacts directly; the orchestrator owns dispatch.
- Keep outputs structured and consistent with the contract.

## Workflow

1. **Receive client request (gRPC).**
   - Accept `HandleRequest` from the CLI or web interface gRPC client.
   - Read `action` and optional `session_token` from the payload.

2. **Determine authentication state.**
   - If `action` is `login`/`refresh`/`logout`, or there is no `session_token`: the user is not authenticated → route to **auth-server** (step 3).
   - If there is a `session_token`: proceed to verification (step 4).

3. **Auth via auth-server (gRPC).**
   - `Login`: forward `username` + `password` to auth-server `AuthService.Login`. On success return the session to the client. On failure return `status: auth_required` with a generic message (never reveal username existence).
   - `Refresh`: forward `refresh_token` to auth-server `AuthService.Refresh`.
   - `Logout`: forward token(s) to auth-server `AuthService.Logout`.
   - Return the auth-server result to the client. **Stop; do not forward to the orchestrator.**

4. **Verify session via auth-server (gRPC).**
   - Call auth-server `AuthService.VerifySession` with the `session_token` (and optional target `resource`).
   - Missing, expired, or revoked → return `status: auth_required` to the client. **Stop; do not forward to the orchestrator.**
   - Derive `user_id` from the verified session only.

5. **Route to orchestrator (gRPC).**
   - Forward the authenticated request to the orchestrator over gRPC, including the verified `user_id` (and `series_id` where applicable).
   - Wait for the orchestrator's structured result.

6. **Return.**
   - Return the orchestrator's structured result to the client (CLI or web interface) over gRPC.
   - On failure, return `status: error` with a concise, actionable `error`.
   - On logout or session revocation, require re-authentication before any further workflow requests.
