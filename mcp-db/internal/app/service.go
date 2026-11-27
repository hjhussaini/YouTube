package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
	"github.com/SaaS/YouTube/mcp-db/internal/domain/usecase"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type Service struct {
	auth     usecase.AgentAuthenticator
	registry usecase.ToolRegistry
	store    usecase.DataStore
	audit    usecase.AuditStore
}

func NewService(auth usecase.AgentAuthenticator, registry usecase.ToolRegistry, store usecase.DataStore, audit usecase.AuditStore) *Service {
	return &Service{auth: auth, registry: registry, store: store, audit: audit}
}

func (s *Service) Initialize(ctx context.Context, credential string, req entity.InitializeRequest) (entity.InitializeResult, error) {
	if _, err := s.auth.Authenticate(ctx, credential); err != nil {
		return entity.InitializeResult{}, err
	}
	session, err := randomSessionID()
	if err != nil {
		return entity.InitializeResult{}, err
	}
	return entity.InitializeResult{
		ProtocolVersion: protocolVersion(req.ProtocolVersion),
		Capabilities:    map[string]any{"tools": map[string]any{"listChanged": false}},
		ServerInfo:      map[string]any{"name": "mcp-db", "version": "1.0.0"},
		SessionID:       session,
	}, nil
}

func (s *Service) ListTools(ctx context.Context, credential string) ([]entity.Tool, error) {
	agent, err := s.auth.Authenticate(ctx, credential)
	if err != nil {
		return nil, err
	}
	tools, err := s.registry.ListGrantedTools(ctx, agent.ID)
	if err != nil {
		return nil, err
	}
	return tools, nil
}

type ToolSpec struct {
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	InputSchema   map[string]any `json:"inputSchema"`
	AccessMode    string         `json:"-"`
	ApprovalAware bool           `json:"-"`
}

func (s *Service) ToolSpecs(ctx context.Context, credential string) ([]ToolSpec, error) {
	tools, err := s.ListTools(ctx, credential)
	if err != nil {
		return nil, err
	}
	specs := make([]ToolSpec, 0, len(tools))
	for _, item := range tools {
		properties := map[string]any{}
		required := make([]string, 0, len(item.RequiredScope))
		for _, field := range item.RequiredScope {
			field = strings.TrimSpace(field)
			if field == "" {
				continue
			}
			properties[field] = map[string]any{
				"type":        "string",
				"description": "Owning scope field verified by mcp-db.",
			}
			required = append(required, field)
		}
		properties["limit"] = map[string]any{"type": "integer", "description": "Maximum rows returned by list tools."}
		properties["cursor"] = map[string]any{"type": "string", "description": "Opaque pagination cursor from a previous response."}
		specs = append(specs, ToolSpec{
			Name:          item.Name,
			Description:   item.Description,
			InputSchema:   map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": true},
			AccessMode:    item.AccessMode,
			ApprovalAware: item.ApprovalAware,
		})
	}
	return specs, nil
}

func (s *Service) CallTool(ctx context.Context, credential string, name string, args map[string]any) (result map[string]any, err error) {
	agent, authErr := s.auth.Authenticate(ctx, credential)
	if authErr != nil {
		s.record(ctx, "", name, "", authErr)
		return nil, authErr
	}
	tool, grantErr := s.registry.GetGrantedTool(ctx, agent.ID, name)
	if grantErr != nil {
		denied := entity.ErrDenied
		s.record(ctx, agent.ID, name, "", denied)
		return nil, denied
	}
	userID, scopeErr := validateScope(tool, args)
	if scopeErr != nil {
		s.record(ctx, agent.ID, name, userID, scopeErr)
		return nil, scopeErr
	}
	call := entity.ToolCall{Name: name, UserID: userID, Args: args}
	result, err = s.store.Execute(ctx, call, tool)
	outcome, detail := entity.Outcome(err)
	s.record(ctx, agent.ID, name, userID, errorWithDetail(err, outcome, detail))
	return result, err
}

func (s *Service) record(ctx context.Context, agentID, toolName, userID string, err error) {
	if s.audit == nil {
		return
	}
	outcome, detail := entity.Outcome(err)
	_ = s.audit.Record(ctx, entity.Audit{
		AgentID:  agentID,
		ToolName: toolName,
		UserID:   userID,
		Outcome:  outcome,
		Detail:   detail,
	})
}

func errorWithDetail(err error, outcome, detail string) error {
	if err == nil {
		return nil
	}
	if detail != "" {
		return entity.Error(outcome, detail)
	}
	return err
}

func validateScope(tool entity.Tool, args map[string]any) (string, error) {
	fields := make([]string, 0, len(tool.RequiredScope))
	for _, field := range tool.RequiredScope {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		fields = append(fields, field)
		value := argString(args, field)
		if value == "" || !uuidPattern.MatchString(value) {
			return "", entity.Error("invalid_scope", "The "+field+" scope field is missing or invalid.")
		}
	}
	return argString(args, "user_id"), nil
}

func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	value, ok := args[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case []byte:
		return strings.TrimSpace(string(typed))
	default:
		return ""
	}
}

func protocolVersion(requested string) string {
	if requested == "" {
		return "2024-11-05"
	}
	return requested
}

func randomSessionID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}
