// Package app implements web adapter request mapping.
package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
	"github.com/SaaS/YouTube/web/internal/domain/usecase"
)

// Service maps browser requests to gateway actions and owns session state.
type Service struct {
	gateway  usecase.Gateway
	sessions usecase.Sessions
}

// New creates a Service.
func New(gateway usecase.Gateway, sessions usecase.Sessions) *Service {
	return &Service{gateway: gateway, sessions: sessions}
}

// Login authenticates via gateway and creates a browser session.
func (s *Service) Login(ctx context.Context, username, password string) (entity.Response, string, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return entity.ErrorResponse("invalid_request", "Username and password are required."), "", nil
	}
	resp, err := s.gateway.Handle(ctx, entity.Request{
		Action:  entity.ActionLogin,
		Payload: map[string]any{"username": username, "password": password},
	})
	if err != nil {
		return mapError(err), "", nil
	}
	if resp.Status != entity.StatusCompleted || resp.AccessToken == "" {
		if resp.Status == entity.StatusAuthRequired || resp.Status == entity.StatusError {
			return entity.AuthRequired("Unable to sign in. Check your credentials and try again."), "", nil
		}
		return sanitizeResponse(resp), "", nil
	}
	user := resp.User
	if user.ID == "" {
		user.ID = resp.UserID
	}
	session := entity.Session{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		ExpiresAt:    expiresAt(resp.ExpiresIn),
		User:         user,
	}
	id, err := s.sessions.Create(ctx, session)
	if err != nil {
		return entity.ErrorResponse("session_error", "Unable to create session."), "", nil
	}
	resp.User = user
	if resp.UserID == "" {
		resp.UserID = user.ID
	}
	return sanitizeResponse(resp), id, nil
}

// Status returns current session status.
func (s *Service) Status(ctx context.Context, sessionID string) (entity.Response, entity.Session, error) {
	session, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return entity.AuthRequired("Sign in to continue."), entity.Session{}, nil
	}
	return entity.Response{Status: entity.StatusCompleted, User: session.User, UserID: session.User.ID, Message: "Authenticated."}, session, nil
}

// Chat forwards a workflow message to the gateway.
func (s *Service) Chat(ctx context.Context, sessionID, message string, contextFields map[string]any) (entity.Response, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return entity.ErrorResponse("invalid_request", "Message is required."), nil
	}
	payload := map[string]any{"message": message}
	for _, k := range []string{"series_id", "episode_number", "run_id"} {
		if v, ok := contextFields[k]; ok && v != nil && v != "" {
			payload[k] = v
		}
	}
	return s.workflow(ctx, sessionID, payload)
}

// Confirm forwards a confirmation decision.
func (s *Service) Confirm(ctx context.Context, sessionID string, decision map[string]any) (entity.Response, error) {
	payload := map[string]any{}
	for _, k := range []string{"series_id", "episode_number", "run_id", "decision", "target_type", "target_id", "edit_instruction"} {
		if v, ok := decision[k]; ok && v != nil && v != "" {
			payload[k] = v
		}
	}
	if payload["decision"] == nil || payload["target_type"] == nil || payload["target_id"] == nil {
		return entity.ErrorResponse("invalid_request", "decision, target_type, and target_id are required."), nil
	}
	return s.workflow(ctx, sessionID, payload)
}

// Logout revokes the session at gateway and deletes local session.
func (s *Service) Logout(ctx context.Context, sessionID string) (entity.Response, error) {
	session, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		_ = s.sessions.Delete(ctx, sessionID)
		return entity.Response{Status: entity.StatusCompleted, Message: "Signed out."}, nil
	}
	resp, callErr := s.gateway.Handle(ctx, entity.Request{
		Action:       entity.ActionLogout,
		SessionToken: session.AccessToken,
		Payload:      map[string]any{"refresh_token": session.RefreshToken},
	})
	_ = s.sessions.Delete(ctx, sessionID)
	if callErr != nil {
		return entity.Response{Status: entity.StatusCompleted, Message: "Signed out."}, nil
	}
	resp = sanitizeResponse(resp)
	if resp.Status == "" {
		resp.Status = entity.StatusCompleted
	}
	resp.Message = "Signed out."
	return resp, nil
}

func (s *Service) workflow(ctx context.Context, sessionID string, payload map[string]any) (entity.Response, error) {
	session, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return entity.AuthRequired("Sign in to continue."), nil
	}
	resp, err := s.gateway.Handle(ctx, entity.Request{Action: entity.ActionWorkflow, SessionToken: session.AccessToken, Payload: payload})
	if err != nil {
		return mapError(err), nil
	}
	if resp.Status != entity.StatusAuthRequired {
		return sanitizeResponse(resp), nil
	}
	refreshed, ok := s.refresh(ctx, sessionID, session)
	if !ok {
		_ = s.sessions.Delete(ctx, sessionID)
		return entity.AuthRequired("Your session expired. Sign in again."), nil
	}
	resp, err = s.gateway.Handle(ctx, entity.Request{Action: entity.ActionWorkflow, SessionToken: refreshed.AccessToken, Payload: payload})
	if err != nil {
		return mapError(err), nil
	}
	if resp.Status == entity.StatusAuthRequired {
		_ = s.sessions.Delete(ctx, sessionID)
		return entity.AuthRequired("Your session expired. Sign in again."), nil
	}
	return sanitizeResponse(resp), nil
}

func (s *Service) refresh(ctx context.Context, sessionID string, session entity.Session) (entity.Session, bool) {
	if session.RefreshToken == "" {
		return entity.Session{}, false
	}
	resp, err := s.gateway.Handle(ctx, entity.Request{
		Action:  entity.ActionRefresh,
		Payload: map[string]any{"refresh_token": session.RefreshToken},
	})
	if err != nil || resp.Status != entity.StatusCompleted || resp.AccessToken == "" {
		return entity.Session{}, false
	}
	user := resp.User
	if user.ID == "" {
		user.ID = resp.UserID
	}
	if user.ID == "" {
		user = session.User
	}
	updated := entity.Session{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		ExpiresAt:    expiresAt(resp.ExpiresIn),
		User:         user,
	}
	if updated.RefreshToken == "" {
		updated.RefreshToken = session.RefreshToken
	}
	if err := s.sessions.Save(ctx, sessionID, updated); err != nil {
		return entity.Session{}, false
	}
	return updated, true
}

func mapError(err error) entity.Response {
	switch {
	case errors.Is(err, entity.ErrUnauthorized):
		return entity.AuthRequired("Sign in to continue.")
	case errors.Is(err, entity.ErrInvalid):
		return entity.ErrorResponse("invalid_request", "The request was invalid.")
	case errors.Is(err, entity.ErrUnavailable):
		return entity.ErrorResponse("gateway_unavailable", "Gateway unavailable. Try again shortly.")
	default:
		return entity.ErrorResponse("internal_error", "The request could not be processed.")
	}
}

func expiresAt(seconds int64) time.Time {
	if seconds <= 0 {
		return time.Now().Add(24 * time.Hour)
	}
	return time.Now().Add(time.Duration(seconds) * time.Second)
}

func sanitizeResponse(resp entity.Response) entity.Response {
	resp.AccessToken = ""
	resp.RefreshToken = ""
	resp.ExpiresIn = 0
	return resp
}
