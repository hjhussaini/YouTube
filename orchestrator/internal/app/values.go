package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
)

const (
	maxAdvanceSteps     = 48
	maxTaskAttempts     = 3
	maxValidationRounds = 4
)

func stringField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case string:
			if text := strings.TrimSpace(typed); text != "" {
				return text
			}
		case float64:
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", typed), "0"), ".")
		case int:
			return fmt.Sprint(typed)
		}
	}
	return ""
}

func intField(fields map[string]any, keys ...string) int {
	for _, key := range keys {
		value, ok := fields[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case int64:
			return int(typed)
		case string:
			var parsed int
			if _, err := fmt.Sscan(typed, &parsed); err == nil {
				return parsed
			}
		}
	}
	return 0
}

func boolField(fields map[string]any, keys ...string) bool {
	for _, key := range keys {
		if value, ok := fields[key].(bool); ok {
			return value
		}
	}
	return false
}

func objectField(fields map[string]any, keys ...string) map[string]any {
	for _, key := range keys {
		if object, ok := fields[key].(map[string]any); ok {
			return object
		}
	}
	return nil
}

func objectsField(fields map[string]any, keys ...string) []map[string]any {
	for _, key := range keys {
		values, ok := fields[key].([]any)
		if !ok {
			continue
		}
		objects := make([]map[string]any, 0, len(values))
		for _, value := range values {
			if object, ok := value.(map[string]any); ok {
				objects = append(objects, object)
			}
		}
		return objects
	}
	return nil
}

func stringList(fields map[string]any, keys ...string) []string {
	var values []string
	for _, key := range keys {
		switch typed := fields[key].(type) {
		case []any:
			for _, value := range typed {
				if text := stringField(map[string]any{"value": value}, "value"); text != "" {
					values = append(values, text)
				}
			}
		case []string:
			values = append(values, typed...)
		}
	}
	return values
}

func encodeContext(payload map[string]any) (string, error) {
	if len(payload) == 0 {
		return "", nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode workflow context: %w", err)
	}
	return string(data), nil
}

func decodeContext(value string) map[string]any {
	if strings.TrimSpace(value) == "" {
		return map[string]any{}
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(value), &fields); err != nil {
		return map[string]any{}
	}
	return fields
}

func cloneFields(fields map[string]any) map[string]any {
	clone := make(map[string]any, len(fields))
	for key, value := range fields {
		clone[key] = value
	}
	return clone
}

var protectedFields = map[string]bool{
	"user_id":       true,
	"username":      true,
	"role":          true,
	"permissions":   true,
	"password":      true,
	"password_hash": true,
	"access_token":  true,
	"session_token": true,
	"refresh_token": true,
	"id_token":      true,
}

func sanitizedFields(fields map[string]any) map[string]any {
	clean := make(map[string]any, len(fields))
	for key, value := range fields {
		if protectedFields[strings.ToLower(key)] {
			continue
		}
		clean[key] = value
	}
	return clean
}

func sessionSignal(payload map[string]any) bool {
	if boolField(payload, "session_revoked", "logout") {
		return true
	}
	switch strings.ToLower(stringField(payload, "session_signal")) {
	case "logout", "revoked", "session_revoked":
		return true
	default:
		return false
	}
}

func normalizeArtifactStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case entity.StatusApproved, "confirmed":
		return entity.StatusApproved
	case entity.StatusRejected:
		return entity.StatusRejected
	default:
		return entity.StatusPendingConfirmation
	}
}

func decodeArtifacts(task entity.Task, result entity.AgentResult) []entity.Artifact {
	switch task.Name {
	case entity.TaskDefineCharacter, entity.TaskReviseCharacter:
		id := result.String("character_id")
		if id == "" {
			id = stringField(task.Payload, "character_id")
		}
		if id == "" {
			return nil
		}
		data := map[string]any{}
		for _, key := range []string{"name", "profile", "accessories", "images", "summary"} {
			if value, ok := result.Fields[key]; ok {
				data[key] = value
			}
		}
		return []entity.Artifact{{
			ID: id, Type: entity.TargetCharacterVersion,
			Version:   intField(result.Fields, "character_version", "version"),
			Status:    normalizeArtifactStatus(result.String("status")),
			Agent:     entity.AgentCharacter,
			TaskID:    task.ID,
			CreatedAt: task.CreatedAt,
			Data:      data,
		}}
	case entity.TaskGenerateStory, entity.TaskReviseStory:
		id := result.String("story_id")
		if id == "" {
			id = stringField(task.Payload, "story_id")
		}
		if id == "" {
			return nil
		}
		data := map[string]any{}
		for _, key := range []string{"title", "story", "summary", "characters_used"} {
			if value, ok := result.Fields[key]; ok {
				data[key] = value
			}
		}
		return []entity.Artifact{{
			ID: id, Type: entity.TargetStory,
			Version:   intField(result.Fields, "story_version", "version"),
			Status:    normalizeArtifactStatus(result.String("status")),
			Agent:     entity.AgentStory,
			TaskID:    task.ID,
			CreatedAt: task.CreatedAt,
			Data:      data,
		}}
	case entity.TaskRecordCanon, entity.TaskReviseCanon:
		var artifacts []entity.Artifact
		for _, update := range result.Objects("canon_updates") {
			id := stringField(update, "canon_fact_id", "id")
			if id == "" {
				continue
			}
			status := stringField(update, "status")
			if status == "" {
				status = entity.StatusApproved
			}
			artifacts = append(artifacts, entity.Artifact{
				ID: id, Type: entity.TargetCanonFact,
				Version:   intField(update, "version"),
				Status:    normalizeArtifactStatus(status),
				Agent:     entity.AgentContinuity,
				TaskID:    task.ID,
				CreatedAt: task.CreatedAt,
				Data:      cloneFields(update),
			})
		}
		return artifacts
	default:
		return nil
	}
}

func decodeConflicts(result entity.AgentResult) []entity.Conflict {
	var conflicts []entity.Conflict
	for _, object := range result.Objects("conflicts") {
		id := stringField(object, "conflict_id", "id")
		if id == "" {
			continue
		}
		conflicts = append(conflicts, entity.Conflict{
			ID: id,
			TargetID: stringField(object, "target_id", "story_id",
				"character_version_id", "character_id"),
			Description:         stringField(object, "description", "message"),
			Severity:            stringField(object, "severity"),
			OwningAgent:         stringField(object, "owning_agent", "owner"),
			SuggestedResolution: stringField(object, "suggested_resolution", "resolution"),
			Status:              stringField(object, "status"),
		})
	}
	return conflicts
}

func collectArtifacts(tasks []entity.Task, approvals []entity.Approval) []entity.Artifact {
	latest := make(map[string]entity.Artifact)
	for _, task := range tasks {
		if task.Result == nil {
			continue
		}
		for _, artifact := range decodeArtifacts(task, entity.AgentResult{Fields: task.Result}) {
			key := artifact.Type + "|" + artifact.ID
			existing, ok := latest[key]
			if !ok || artifact.Version > existing.Version ||
				(artifact.Version == existing.Version && artifact.CreatedAt.After(existing.CreatedAt)) {
				latest[key] = artifact
			}
		}
	}
	for key, artifact := range latest {
		for _, approval := range approvals {
			if approval.TargetType != artifact.Type || approval.TargetID != artifact.ID {
				continue
			}
			if approval.CreatedAt.Before(artifact.CreatedAt) && !approval.CreatedAt.IsZero() {
				continue
			}
			switch approval.Decision {
			case entity.DecisionApprove:
				artifact.Status = entity.StatusApproved
			case entity.DecisionReject:
				artifact.Status = entity.StatusRejected
			case entity.DecisionEdit:
				artifact.Status = entity.StatusPendingConfirmation
			}
		}
		latest[key] = artifact
	}
	artifacts := make([]entity.Artifact, 0, len(latest))
	for _, artifact := range latest {
		artifacts = append(artifacts, artifact)
	}
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].CreatedAt.Before(artifacts[j].CreatedAt)
	})
	return artifacts
}

func collectConflicts(tasks []entity.Task, approvals []entity.Approval) []entity.Conflict {
	latest := make(map[string]entity.Conflict)
	for _, task := range tasks {
		if task.Result == nil {
			continue
		}
		for _, conflict := range decodeConflicts(entity.AgentResult{Fields: task.Result}) {
			latest[conflict.ID] = conflict
		}
		if task.Name == entity.TaskResolveConflict {
			resolved := map[string]bool{}
			for _, value := range stringList(task.Result, "resolved_ids", "conflict_ids") {
				resolved[value] = true
			}
			for id := range resolved {
				if conflict, ok := latest[id]; ok {
					conflict.Status = "resolved"
					latest[id] = conflict
				}
			}
		}
	}
	for _, approval := range approvals {
		if approval.TargetType != entity.TargetConflictWaiver || approval.Decision != entity.DecisionApprove {
			continue
		}
		if conflict, ok := latest[approval.TargetID]; ok {
			conflict.Status = "waived"
			latest[conflict.ID] = conflict
		}
	}
	conflicts := make([]entity.Conflict, 0, len(latest))
	for _, conflict := range latest {
		conflicts = append(conflicts, conflict)
	}
	sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].ID < conflicts[j].ID })
	return conflicts
}

func pendingArtifact(artifacts []entity.Artifact) *entity.Artifact {
	for i := range artifacts {
		if artifacts[i].Status == entity.StatusPendingConfirmation {
			return &artifacts[i]
		}
	}
	return nil
}

func blockingConflict(conflicts []entity.Conflict, artifactID string) bool {
	for _, conflict := range conflicts {
		if !conflict.Open() || conflict.Severity != entity.SeverityBlocking {
			continue
		}
		if conflict.TargetID == "" || conflict.TargetID == artifactID {
			return true
		}
	}
	return false
}

func hasPendingFix(tasks []entity.Task, conflicts []entity.Conflict) bool {
	open := make(map[string]bool)
	for _, conflict := range conflicts {
		if conflict.Open() {
			open[conflict.ID] = true
		}
	}
	for _, task := range tasks {
		if task.Status != entity.TaskPending && task.Status != entity.TaskDispatched {
			continue
		}
		if task.Name == entity.TaskResolveConflict && open[stringField(task.Payload, "conflict_id")] {
			return true
		}
		if strings.HasPrefix(task.Name, "revise_") &&
			open[stringField(task.Payload, "conflict_id")] {
			return true
		}
	}
	return false
}

func findArtifact(artifacts []entity.Artifact, targetType string, targetID string) *entity.Artifact {
	for i := range artifacts {
		if targetType != "" && artifacts[i].Type != targetType {
			continue
		}
		if targetID != "" && artifacts[i].ID != targetID {
			continue
		}
		return &artifacts[i]
	}
	return nil
}

func findConflict(conflicts []entity.Conflict, id string) *entity.Conflict {
	for i := range conflicts {
		if conflicts[i].ID == id {
			return &conflicts[i]
		}
	}
	return nil
}

func revisionTask(agent string) string {
	switch agent {
	case entity.AgentCharacter:
		return entity.TaskReviseCharacter
	case entity.AgentStory:
		return entity.TaskReviseStory
	case entity.AgentContinuity:
		return entity.TaskReviseCanon
	default:
		return ""
	}
}

func agentForTarget(targetType string) string {
	switch targetType {
	case entity.TargetCharacterVersion:
		return entity.AgentCharacter
	case entity.TargetStory:
		return entity.AgentStory
	case entity.TargetCanonFact, entity.TargetConflictWaiver:
		return entity.AgentContinuity
	default:
		return ""
	}
}
