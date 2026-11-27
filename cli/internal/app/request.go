package app

import (
	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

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

// WorkflowRequest builds a workflow request.
func WorkflowRequest(session entity.Session, workflow entity.Context, message string, decision Decision) entity.GatewayRequest {
	fields := map[string]any{}
	if message != "" {
		fields["message"] = message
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
