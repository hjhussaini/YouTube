package app

import (
	"strings"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

const maxConversationMessages = 40

// AuthRequest builds a login, logout, or refresh request.
func AuthRequest(action string, session entity.Session, payload map[string]any) entity.GatewayRequest {
	fields := make(map[string]any, len(payload)+1)
	for key, value := range payload {
		if value != nil && value != "" {
			fields[key] = value
		}
	}
	return entity.GatewayRequest{
		ClientType:   entity.ClientTypeCLI,
		Action:       action,
		SessionToken: session.AccessToken,
		Payload:      fields,
	}
}

// Decision is a confirmation decision sent with a workflow request.
type Decision struct {
	Action      string
	TargetType  string
	TargetID    string
	Instruction string
}

// WorkflowRequest builds a workflow request, including the prior conversation so
// the assistant can remember earlier turns.
func WorkflowRequest(session entity.Session, workflow entity.Context, message string, decision Decision, conversation []entity.Message) entity.GatewayRequest {
	fields := map[string]any{}
	if message != "" {
		fields["message"] = message
	}
	if messages := conversationPayload(conversation); len(messages) > 0 {
		fields["messages"] = messages
	}
	if workflow.SeriesID != "" {
		fields["series_id"] = workflow.SeriesID
	}
	if workflow.EpisodeNumber > 0 {
		fields["episode_number"] = workflow.EpisodeNumber
	}
	if workflow.RunID != "" {
		fields["run_id"] = workflow.RunID
	}
	if decision.Action != "" {
		fields["decision"] = decision.Action
	}
	if decision.TargetType != "" {
		fields["target_type"] = decision.TargetType
	}
	if decision.TargetID != "" {
		fields["target_id"] = decision.TargetID
	}
	if decision.Instruction != "" {
		fields["edit_instruction"] = decision.Instruction
	}
	return AuthRequest(entity.ActionWorkflow, session, fields)
}

// conversationPayload converts prior transcript messages into the role/content
// shape the gateway and orchestrator expect. Only the most recent messages are
// sent to keep requests bounded.
func conversationPayload(conversation []entity.Message) []any {
	start := 0
	if len(conversation) > maxConversationMessages {
		start = len(conversation) - maxConversationMessages
	}
	messages := make([]any, 0, len(conversation)-start)
	for _, message := range conversation[start:] {
		content := strings.TrimSpace(message.Content)
		if content == "" {
			continue
		}
		role := "user"
		switch message.Role {
		case "assistant", "system":
			role = message.Role
		}
		messages = append(messages, map[string]any{
			"role":    role,
			"content": content,
		})
	}
	return messages
}
