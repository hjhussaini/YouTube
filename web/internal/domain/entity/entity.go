// Package entity contains web adapter domain data.
package entity

import "time"

const (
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
)

// User is a verified gateway user identity.
type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	DisplayName string `json:"display_name,omitempty"`
}

// Session is a server-side browser session.
type Session struct {
	ID           string    `json:"id"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         User      `json:"user"`
}

// Empty reports whether the session has no usable access token.
func (s Session) Empty() bool { return s.AccessToken == "" }

// Request is a browser-facing request after session resolution.
type Request struct {
	Action       string
	SessionToken string
	Payload      map[string]any
}

// Response is a browser-facing gateway response.
type Response struct {
	Status        string   `json:"status"`
	ErrorCode     string   `json:"error_code,omitempty"`
	Error         string   `json:"error,omitempty"`
	Message       string   `json:"message,omitempty"`
	User          User     `json:"user,omitempty"`
	UserID        string   `json:"user_id,omitempty"`
	SeriesID      string   `json:"series_id,omitempty"`
	EpisodeNumber int      `json:"episode_number,omitempty"`
	RunID         string   `json:"run_id,omitempty"`
	Tasks         []any    `json:"tasks,omitempty"`
	Artifacts     []any    `json:"artifacts,omitempty"`
	Conflicts     []any    `json:"conflicts,omitempty"`
	NextActions   []string `json:"next_actions,omitempty"`

	AccessToken  string `json:"-"`
	RefreshToken string `json:"-"`
	ExpiresIn    int64  `json:"-"`
}

// AuthRequired builds a fail-closed auth response.
func AuthRequired(message string) Response {
	return Response{Status: StatusAuthRequired, ErrorCode: "auth_required", Message: message}
}

// ErrorResponse builds a structured error response.
func ErrorResponse(code, message string) Response {
	return Response{Status: StatusError, ErrorCode: code, Error: message}
}
