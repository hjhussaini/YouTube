package entity

import "time"

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	StatusActive   = "active"
	StatusDisabled = "disabled"
	StatusDeleted  = "deleted"

	Issuer   = "auth-server"
	Audience = "youtube-platform"

	ResourceAdmin = "auth-admin"
	ResourceUser  = "user-management"

	ActionLoginSuccess   = "login_success"
	ActionLoginFailure   = "login_failure"
	ActionRefresh        = "refresh"
	ActionRefreshReuse   = "refresh_reuse"
	ActionLogout         = "logout"
	ActionUserCreated    = "user_created"
	ActionUserUpdated    = "user_updated"
	ActionUserDeleted    = "user_deleted"
	ActionRoleChanged    = "role_changed"
	ActionPermissionsSet = "permissions_changed"
)

type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

type Credential struct {
	User         User
	PasswordHash string
}

type Permission struct {
	Resource string `json:"resource"`
	Allowed  bool   `json:"allowed"`
}

type Session struct {
	ID            string
	UserID        string
	JTI           string
	RefreshHash   string
	FamilyID      string
	RefreshHashAt time.Time
	ExpiresAt     time.Time
	RevokedAt     time.Time
	CreatedAt     time.Time
}

type RefreshHistory struct {
	Hash       string
	SessionID  string
	FamilyID   string
	ConsumedAt time.Time
}

type Claims struct {
	Subject   string
	Username  string
	Role      string
	JTI       string
	Issuer    string
	Audience  string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type Audit struct {
	ActorID  string
	TargetID string
	Action   string
	Detail   string
}

type AuthResult struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	User         User   `json:"user"`
}

type Identity struct {
	UserID      string   `json:"user_id"`
	Username    string   `json:"username"`
	Role        string   `json:"role"`
	SessionID   string   `json:"session_id"`
	Allowed     bool     `json:"allowed"`
	Permissions []string `json:"permissions"`
}

type UserInput struct {
	Username    string
	Password    string
	Email       string
	DisplayName string
	Role        string
	Permissions []Permission
}

type UserUpdate struct {
	Email       string
	DisplayName string
	Password    string
	Status      string
}
