package grpcserver

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
)

type stubService struct {
	Service
	loginResult    entity.AuthResult
	loginErr       error
	identityResult entity.Identity
	verifyErr      error
}

func (s stubService) Login(context.Context, string, string, string) (entity.AuthResult, error) {
	return s.loginResult, s.loginErr
}

func (s stubService) VerifySession(context.Context, string, string) (entity.Identity, error) {
	return s.identityResult, s.verifyErr
}

func TestLoginResponseShape(t *testing.T) {
	service := stubService{loginResult: entity.AuthResult{
		AccessToken:  "access",
		RefreshToken: "refresh",
		ExpiresIn:    900,
		User:         entity.User{ID: "user-1", Username: "alice", Role: entity.RoleUser, Status: entity.StatusActive},
	}}
	result, err := login(context.Background(), service, map[string]any{
		"username": "alice",
		"password": "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["status"] != "completed" || result["access_token"] != "access" {
		t.Fatalf("unexpected login response: %+v", result)
	}
	user, ok := result["user"].(map[string]any)
	if !ok || user["user_id"] != "user-1" {
		t.Fatalf("unexpected user payload: %+v", result["user"])
	}
}

func TestVerifySessionFailureUsesAuthRequired(t *testing.T) {
	service := stubService{verifyErr: entity.ErrUnauthorized}
	result, err := verifySession(context.Background(), service, map[string]any{"access_token": "bad"})
	if err != nil {
		t.Fatal(err)
	}
	if result["status"] != "auth_required" || result["code"] != "unauthorized" {
		t.Fatalf("unexpected verify response: %+v", result)
	}
}

func TestParsePermissions(t *testing.T) {
	permissions := parsePermissions([]any{
		"creative",
		map[string]any{"resource": "continuity", "allowed": false},
		map[string]any{"resource": "characters", "allowed": true},
	})
	if len(permissions) != 3 {
		t.Fatalf("unexpected permissions: %+v", permissions)
	}
	if !permissions[0].Allowed || permissions[1].Allowed || !permissions[2].Allowed {
		t.Fatalf("unexpected permission flags: %+v", permissions)
	}
}
