// Package entity contains API gateway domain data.
package entity

import "time"

const (
	ClientTypeCLI = "cli"
	ClientTypeWeb = "web"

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

	ResourceOrchestrator = "orchestrator"
)

// Request is a client-facing gateway request.
type Request struct {
	ClientType   string
	Action       string
	SessionToken string
	Payload      map[string]any
}

// User is a verified user identity.
type User struct {
	ID          string
	Username    string
	Role        string
	DisplayName string
}

// Identity is the trusted result of AuthService.VerifySession.
type Identity struct {
	UserID      string
	Username    string
	Role        string
	SessionID   string
	Allowed     bool
	Permissions []string
}

// AuthResult is a token result from auth-server.
type AuthResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
	User         User
}

// WorkflowRequest is an authenticated request forwarded to the orchestrator.
type WorkflowRequest struct {
	UserID  string
	Payload map[string]any
}

// Response is a structured client-facing gateway response.
type Response struct {
	Status        string
	ErrorCode     string
	Error         string
	Message       string
	AccessToken   string
	RefreshToken  string
	ExpiresIn     int64
	User          User
	UserID        string
	SeriesID      string
	EpisodeNumber int
	RunID         string
	Tasks         []any
	Artifacts     []any
	Conflicts     []any
	NextActions   []string
	Raw           map[string]any
}

// AuthRequired builds a fail-closed authentication response.
func AuthRequired(message string) Response {
	return Response{Status: StatusAuthRequired, Message: message, ErrorCode: "auth_required"}
}

// NeedsInput builds a response asking the client for missing information.
func NeedsInput(message string) Response {
	return Response{Status: StatusNeedsInput, Message: message}
}

// ErrorResponse builds a structured error response.
func ErrorResponse(code string, message string) Response {
	return Response{Status: StatusError, ErrorCode: code, Error: message}
}

// FromAuthResult converts an auth-server result into a client response.
func FromAuthResult(result AuthResult) Response {
	return Response{
		Status:       StatusCompleted,
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
		User:         result.User,
		UserID:       result.User.ID,
	}
}

// Expiry returns the absolute access-token expiry when ExpiresIn is set.
func (r AuthResult) Expiry() time.Time {
	if r.ExpiresIn <= 0 {
		return time.Time{}
	}
	return time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
}

// Valid reports whether the auth result contains a usable session.
func (r AuthResult) Valid() bool {
	return r.AccessToken != "" && r.User.ID != ""
}
