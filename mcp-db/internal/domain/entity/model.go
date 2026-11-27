package entity

const (
	AgentOrchestrator    = "orchestrator"
	AgentStory           = "story-agent"
	AgentCharacter       = "character-agent"
	AgentContinuity      = "continuity-agent"
	AgentStatusActive    = "active"
	AgentStatusDisabled  = "disabled"
	AgentStatusRevoked   = "revoked"
	AccessRead           = "read"
	AccessWrite          = "write"
	ConfirmationApproved = "approved"
)

type Agent struct {
	ID        string
	Name      string
	Status    string
	CreatedAt string
}

type Tool struct {
	Name          string
	Entity        string
	Action        string
	AccessMode    string
	RequiredScope []string
	ApprovalAware bool
	Description   string
}

type ToolCall struct {
	Name   string
	UserID string
	Args   map[string]any
}

type Audit struct {
	AgentID   string
	ToolName  string
	UserID    string
	Outcome   string
	Detail    string
	CreatedAt string
}

type InitializeRequest struct {
	ProtocolVersion string
	Capabilities    map[string]any
	ClientInfo      map[string]any
}

type InitializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ServerInfo      map[string]any `json:"serverInfo"`
	SessionID       string         `json:"sessionId,omitempty"`
}
