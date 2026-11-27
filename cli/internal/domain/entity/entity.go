// Package entity contains the CLI domain data shared by usecases and adapters.
package entity

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ClientTypeCLI = "cli"

	ActionLogin    = "login"
	ActionWorkflow = "workflow"
	ActionLogout   = "logout"
	ActionRefresh  = "refresh"

	StatusAuthRequired         = "auth_required"
	StatusNeedsInput           = "needs_input"
	StatusInProgress           = "in_progress"
	StatusAwaitingConfirmation = "awaiting_confirmation"
	StatusCompleted            = "completed"
	StatusError                = "error"
)

// User is the authenticated user identity returned by the gateway.
type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	DisplayName string `json:"display_name"`
}

// Session is a local, persisted authentication session.
type Session struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         User      `json:"user"`
}

// Empty reports whether the session has no usable access token.
func (s Session) Empty() bool {
	return strings.TrimSpace(s.AccessToken) == ""
}

// Expired reports whether the access token is expired.
func (s Session) Expired() bool {
	return !s.ExpiresAt.IsZero() && time.Now().After(s.ExpiresAt)
}

// Label returns a non-secret label for display.
func (s Session) Label() string {
	if s.User.DisplayName != "" {
		return s.User.DisplayName
	}
	if s.User.Username != "" {
		return s.User.Username
	}
	if s.User.ID != "" {
		return MaskID(s.User.ID)
	}
	return "unknown user"
}

// MaskID returns a shortened, non-secret identifier.
func MaskID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8] + "..."
}

// Context is the current workflow context cached by the CLI.
type Context struct {
	SeriesID      string
	EpisodeNumber int
	RunID         string
	TargetType    string
	TargetID      string
}

// Task is one orchestrator task reported by the gateway.
type Task struct {
	ID       string
	Agent    string
	Task     string
	Status   string
	Attempts int
}

// Artifact is one generated or edited production artifact.
type Artifact struct {
	ID      string
	Type    string
	Version string
	Status  string
	Title   string
	Content string
	Summary string
}

// Conflict is a canon or consistency conflict reported by the gateway.
type Conflict struct {
	ID                  string
	CanonFactID         string
	Description         string
	Severity            string
	OwningAgent         string
	SuggestedResolution string
}

// Confirmation is the pending approval target for the current workflow.
type Confirmation struct {
	TargetType  string
	TargetID    string
	Artifacts   []Artifact
	Conflicts   []Conflict
	NextActions []string
}

// GatewayRequest is the client-to-gateway request payload.
type GatewayRequest struct {
	ClientType   string
	Action       string
	SessionToken string
	Payload      map[string]any
}

// GatewayResponse is the gateway-to-client response payload.
type GatewayResponse struct {
	Status         string
	ErrorCode      string
	Error          string
	Message        string
	AccessToken    string
	RefreshToken   string
	ExpiresIn      int64
	User           User
	UserID         string
	SeriesID       string
	RunID          string
	TargetType     string
	TargetID       string
	EpisodeNumber  int
	ExpiresAt      time.Time
	Malformed      bool
	Tasks          []Task
	Artifacts      []Artifact
	Conflicts      []Conflict
	NextActions    []string
	NeedsInputType string
	Raw            map[string]any
}

// AuthResult converts an authentication response into a session.
func (r GatewayResponse) AuthResult() Session {
	session := Session{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		User:         r.User,
	}
	if session.User.ID == "" {
		session.User.ID = r.UserID
	}
	switch {
	case !r.ExpiresAt.IsZero():
		session.ExpiresAt = r.ExpiresAt
	case r.ExpiresIn > 0:
		session.ExpiresAt = time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	return session
}

// Message is one local transcript entry.
type Message struct {
	Role    string    `json:"role"`
	Content string    `json:"content"`
	Time    time.Time `json:"time"`
}

// ExitError carries a process exit code and its underlying cause.
type ExitError struct {
	Code int
	Err  error
}

// Error implements error.
func (e *ExitError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return fmt.Sprintf("exit status %d", e.Code)
	}
	return e.Err.Error()
}

// Unwrap returns the underlying cause.
func (e *ExitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewExitError wraps err with an explicit process exit code.
func NewExitError(code int, err error) *ExitError {
	return &ExitError{Code: code, Err: err}
}

// ExitCode maps an error to a process exit status.
func ExitCode(err error) int {
	if err == nil || errors.Is(err, ErrQuit) {
		return 0
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	switch {
	case errors.Is(err, ErrInterrupted), errors.Is(err, ErrCancelled):
		return 130
	case errors.Is(err, ErrAuthRequired):
		return 2
	case errors.Is(err, ErrNetwork):
		return 3
	case errors.Is(err, ErrProtocol):
		return 4
	default:
		return 1
	}
}
