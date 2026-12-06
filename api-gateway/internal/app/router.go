// Package app implements API gateway routing logic.
package app

import (
	"context"
	"errors"

	"github.com/SaaS/YouTube/api-gateway/internal/domain/entity"
	"github.com/SaaS/YouTube/api-gateway/internal/domain/usecase"
)

// Router authenticates requests and dispatches them to downstream services.
type Router struct {
	auth         usecase.AuthClient
	orchestrator usecase.OrchestratorClient
}

var _ usecase.Router = (*Router)(nil)

// New creates a Router from downstream clients.
func New(auth usecase.AuthClient, orchestrator usecase.OrchestratorClient) *Router {
	return &Router{auth: auth, orchestrator: orchestrator}
}

// Handle routes one client request.
func (r *Router) Handle(ctx context.Context, req entity.Request) (entity.Response, error) {
	if err := validateRequest(req); err != nil {
		return entity.ErrorResponse("invalid_request", err.Error()), nil
	}

	switch req.Action {
	case entity.ActionLogin:
		return r.login(ctx, req.Payload)
	case entity.ActionRefresh:
		return r.refresh(ctx, req.Payload)
	case entity.ActionLogout:
		return r.logout(ctx, req)
	case entity.ActionWorkflow:
		return r.workflow(ctx, req)
	default:
		return entity.ErrorResponse("invalid_action", "Unsupported action."), nil
	}
}

func (r *Router) login(ctx context.Context, payload map[string]any) (entity.Response, error) {
	username := stringField(payload, "username")
	password := stringField(payload, "password")
	if username == "" || password == "" {
		return entity.NeedsInput("username and password are required"), nil
	}
	result, err := r.auth.Login(ctx, username, password)
	if err != nil {
		return authFailure(err), nil
	}
	if !result.Valid() {
		return entity.AuthRequired("Invalid username or password."), nil
	}
	return entity.FromAuthResult(result), nil
}

func (r *Router) refresh(ctx context.Context, payload map[string]any) (entity.Response, error) {
	refreshToken := stringField(payload, "refresh_token")
	if refreshToken == "" {
		return entity.AuthRequired("A refresh token is required."), nil
	}
	result, err := r.auth.Refresh(ctx, refreshToken)
	if err != nil {
		return authFailure(err), nil
	}
	if !result.Valid() {
		return entity.AuthRequired("The session could not be refreshed."), nil
	}
	return entity.FromAuthResult(result), nil
}

func (r *Router) logout(ctx context.Context, req entity.Request) (entity.Response, error) {
	refreshToken := stringField(req.Payload, "refresh_token")
	if req.SessionToken == "" && refreshToken == "" {
		return entity.AuthRequired("A session token is required."), nil
	}
	if err := r.auth.Logout(ctx, req.SessionToken, refreshToken); err != nil {
		return authFailure(err), nil
	}
	return entity.Response{Status: entity.StatusCompleted, Message: "Signed out."}, nil
}

func (r *Router) workflow(ctx context.Context, req entity.Request) (entity.Response, error) {
	if req.SessionToken == "" {
		return entity.AuthRequired("Sign in to continue."), nil
	}
	identity, err := r.auth.VerifySession(ctx, req.SessionToken, entity.ResourceOrchestrator)
	if err != nil {
		return authFailure(err), nil
	}
	if identity.UserID == "" {
		return entity.AuthRequired("The session could not be verified."), nil
	}
	if !identity.Allowed {
		return entity.ErrorResponse("permission_denied", "You do not have access to this resource."), nil
	}

	forward := sanitizePayload(req.Payload)
	if seriesID := stringField(req.Payload, "series_id"); seriesID != "" {
		forward["series_id"] = seriesID
	}
	forward["user_id"] = identity.UserID

	resp, err := r.orchestrator.HandleWorkflow(ctx, entity.WorkflowRequest{UserID: identity.UserID, Payload: forward})
	if err != nil {
		return workflowFailure(err), nil
	}
	if !validStatus(resp.Status) {
		return entity.ErrorResponse("protocol_error", "The workflow service returned an invalid status."), nil
	}
	resp.UserID = identity.UserID
	resp.User = entity.User{ID: identity.UserID, Username: identity.Username, Role: identity.Role}
	return resp, nil
}

func validateRequest(req entity.Request) error {
	switch req.ClientType {
	case entity.ClientTypeCLI, entity.ClientTypeWeb:
	default:
		return errors.New("client_type must be cli or web")
	}
	switch req.Action {
	case entity.ActionLogin, entity.ActionWorkflow, entity.ActionLogout, entity.ActionRefresh:
	default:
		return errors.New("action is not supported")
	}
	return nil
}

func validStatus(status string) bool {
	switch status {
	case entity.StatusAuthRequired, entity.StatusNeedsInput, entity.StatusInProgress,
		entity.StatusAwaitingConfirmation, entity.StatusCompleted, entity.StatusError:
		return true
	default:
		return false
	}
}

func authFailure(err error) entity.Response {
	switch {
	case errors.Is(err, entity.ErrAuthRequired):
		return entity.AuthRequired("Sign in to continue.")
	case errors.Is(err, entity.ErrAuthUnavailable):
		return entity.ErrorResponse("auth_unavailable", "Authentication is unavailable. Try again shortly.")
	case errors.Is(err, entity.ErrInvalidRequest):
		return entity.ErrorResponse("invalid_request", "The authentication request was invalid.")
	default:
		return entity.ErrorResponse("auth_error", "Authentication could not be completed.")
	}
}

func workflowFailure(err error) entity.Response {
	switch {
	case errors.Is(err, entity.ErrAuthRequired):
		return entity.AuthRequired("Sign in to continue.")
	case errors.Is(err, entity.ErrWorkflowUnavailable):
		return entity.ErrorResponse("workflow_unavailable", "Workflow processing is unavailable. Try again shortly.")
	case errors.Is(err, entity.ErrInvalidRequest):
		return entity.ErrorResponse("invalid_request", "The workflow request was invalid.")
	default:
		return entity.ErrorResponse("workflow_error", "Workflow processing could not be completed.")
	}
}

func stringField(payload map[string]any, key string) string {
	value, ok := payload[key]
	if !ok {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

func sanitizePayload(payload map[string]any) map[string]any {
	clean := make(map[string]any, len(payload))
	for key, value := range payload {
		if key == "messages" {
			clean[key] = sanitizeMessages(value)
			continue
		}
		if isProtectedField(key) {
			continue
		}
		clean[key] = sanitizeValue(value)
	}
	return clean
}

// sanitizeMessages keeps conversation turns intact. Chat messages use "role"
// for the speaker (user/assistant/system); stripping it like a client-supplied
// identity claim would erase the conversation context the orchestrator needs.
func sanitizeMessages(value any) any {
	items, ok := value.([]any)
	if !ok {
		return sanitizeValue(value)
	}
	clean := make([]any, len(items))
	for i, item := range items {
		message, ok := item.(map[string]any)
		if !ok {
			clean[i] = sanitizeValue(item)
			continue
		}
		turn := make(map[string]any, len(message))
		for key, field := range message {
			switch key {
			case "role", "content":
				turn[key] = sanitizeValue(field)
			default:
				if !isProtectedField(key) {
					turn[key] = sanitizeValue(field)
				}
			}
		}
		clean[i] = turn
	}
	return clean
}

func sanitizeValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return sanitizePayload(typed)
	case []any:
		clean := make([]any, len(typed))
		for i, item := range typed {
			clean[i] = sanitizeValue(item)
		}
		return clean
	default:
		return value
	}
}

func isProtectedField(key string) bool {
	switch key {
	case "user_id", "username", "role", "permissions", "session_token",
		"access_token", "refresh_token", "password", "password_hash":
		return true
	default:
		return false
	}
}
