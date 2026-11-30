package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
)

// Sanitize removes control characters and embedded terminal escapes from text.
func Sanitize(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 32 || r == 127:
			return -1
		default:
			return r
		}
	}, text)
}

// FormatResponse renders a gateway response for terminal display.
func FormatResponse(resp entity.GatewayResponse, raw bool) string {
	if raw {
		data, err := json.MarshalIndent(cleanRaw(resp.Raw), "", "  ")
		if err != nil {
			return "protocol error: unable to render raw response"
		}
		return "gateway (raw):\n" + Sanitize(string(data))
	}
	if resp.Malformed {
		return "protocol error: gateway response did not match the contract"
	}

	switch resp.Status {
	case entity.StatusAuthRequired:
		return "auth required: sign in again to continue"
	case entity.StatusError:
		return formatErrorResponse(resp)
	case entity.StatusNeedsInput:
		resp.NextActions = nil
		return formatStatusResponse("assistant", resp, false)
	case entity.StatusInProgress:
		return formatStatusResponse("working", resp, true)
	case entity.StatusAwaitingConfirmation:
		return formatConfirmationResponse(resp)
	case entity.StatusCompleted:
		return formatStatusResponse("assistant", resp, true)
	default:
		return fmt.Sprintf("protocol error: unknown gateway status %q", Sanitize(resp.Status))
	}
}

func formatErrorResponse(resp entity.GatewayResponse) string {
	message := firstNotEmpty(resp.Error, resp.Message, "The gateway could not complete the request.")
	var out strings.Builder
	fmt.Fprintf(&out, "error: %s\n", Sanitize(message))
	if resp.ErrorCode != "" {
		fmt.Fprintf(&out, "code: %s\n", Sanitize(resp.ErrorCode))
	}
	fmt.Fprintf(&out, "context: %s\n", formatIDs(resp))
	return strings.TrimRight(out.String(), "\n")
}

func formatStatusResponse(label string, resp entity.GatewayResponse, showIDs bool) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s: %s\n", label, Sanitize(firstNotEmpty(resp.Message, "I'm here — could you tell me a little more about what you need?")))
	if showIDs && hasResponseDetails(resp) {
		if ids := formatIDs(resp); ids != "" {
			fmt.Fprintf(&out, "ids: %s\n", ids)
		}
	}
	writeSection(&out, "tasks", formatTasks(resp.Tasks))
	writeSection(&out, "artifacts", formatArtifacts(resp.Artifacts))
	writeSection(&out, "conflicts", formatConflicts(resp.Conflicts))
	writeSection(&out, "next", formatLines(resp.NextActions))
	return strings.TrimRight(out.String(), "\n")
}

func hasResponseDetails(resp entity.GatewayResponse) bool {
	return len(resp.Tasks) > 0 || len(resp.Artifacts) > 0 || len(resp.Conflicts) > 0 ||
		resp.RunID != "" || resp.SeriesID != "" || resp.TargetID != ""
}

func formatConfirmationResponse(resp entity.GatewayResponse) string {
	var out strings.Builder
	fmt.Fprintf(&out, "awaiting confirmation: %s\n", Sanitize(firstNotEmpty(resp.Message, "Review the draft before approval.")))
	if ids := formatIDs(resp); ids != "" {
		fmt.Fprintf(&out, "ids: %s\n", ids)
	}
	writeSection(&out, "artifacts", formatArtifacts(resp.Artifacts))
	writeSection(&out, "conflicts", formatConflicts(resp.Conflicts))
	writeSection(&out, "next", formatLines(resp.NextActions))
	out.WriteString("reply: /approve [target_id], /edit <instruction>, or /reject [target_id]\n")
	return strings.TrimRight(out.String(), "\n")
}

func formatIDs(resp entity.GatewayResponse) string {
	parts := make([]string, 0, 5)
	if resp.UserID != "" {
		parts = append(parts, "user_id="+Sanitize(entity.MaskID(resp.UserID)))
	}
	if resp.SeriesID != "" {
		parts = append(parts, "series_id="+Sanitize(resp.SeriesID))
	}
	if resp.EpisodeNumber > 0 {
		parts = append(parts, fmt.Sprintf("episode=%d", resp.EpisodeNumber))
	}
	if resp.RunID != "" {
		parts = append(parts, "run_id="+Sanitize(resp.RunID))
	}
	if resp.TargetID != "" {
		parts = append(parts, "target_id="+Sanitize(resp.TargetID))
	}
	return strings.Join(parts, ", ")
}

// FormatHistory renders recent transcript entries.
func FormatHistory(messages []entity.Message) string {
	if len(messages) == 0 {
		return "No local history."
	}
	var out strings.Builder
	for _, message := range messages {
		label := message.Role
		if label == "" {
			label = "message"
		}
		timestamp := ""
		if !message.Time.IsZero() {
			timestamp = message.Time.Local().Format("15:04")
		}
		fmt.Fprintf(&out, "[%s] %s:\n%s\n\n", timestamp, Sanitize(label), indent(Sanitize(message.Content), "  "))
	}
	return strings.TrimRight(out.String(), "\n")
}

// FormatStatus renders non-secret session state.
func FormatStatus(session entity.Session, gatewayTarget string) string {
	target := "unknown"
	if gatewayTarget != "" {
		target = Sanitize(gatewayTarget)
	}
	if session.Empty() {
		return fmt.Sprintf("Session: not signed in | gateway %s", target)
	}
	identity := entity.MaskID(firstNotEmpty(session.User.Username, session.User.DisplayName, session.User.ID, "user"))
	role := firstNotEmpty(session.User.Role, "unknown")
	expires := "unknown"
	if !session.ExpiresAt.IsZero() {
		expires = session.ExpiresAt.Local().Format(time.RFC3339)
	}
	refresh := "not present"
	if session.RefreshToken != "" {
		refresh = "present"
	}
	return fmt.Sprintf("Session: %s (role %s) | access expires %s | refresh token %s | gateway %s", identity, role, expires, refresh, target)
}

// FormatHelp renders the slash-command help text.
func FormatHelp() string {
	return strings.TrimSpace(`
Commands:
  /help                 show this help
  /login                sign in as a user
  /logout               revoke the session and clear local state
  /status               show connection, masked identity, role, and expiry
  /refresh              force a token refresh
  /new                  start a fresh local transcript
  /history              show recent local messages (redacted)
  /clear                clear the local screen/transcript
  /approve [target_id]  approve the pending artifact
  /edit <instruction>   request an edit to the pending artifact
  /reject [target_id]   reject the pending artifact
  /raw                  toggle raw gateway responses
  /quit                 exit the CLI

Examples:
  write a pilot episode outline
  /edit make the opening darker
  /approve artifact-7

Enter a normal line to send a workflow message. End a line with \ to continue it.
`)
}

func formatTasks(tasks []entity.Task) []string {
	lines := make([]string, 0, len(tasks))
	for _, task := range tasks {
		line := fmt.Sprintf("- [%s] %s: %s", firstNotEmpty(task.Status, "unknown"), firstNotEmpty(task.Agent, "agent"), firstNotEmpty(task.Task, task.ID))
		meta := make([]string, 0, 2)
		if task.ID != "" {
			meta = append(meta, "id="+task.ID)
		}
		if task.Attempts > 0 {
			meta = append(meta, fmt.Sprintf("attempts=%d", task.Attempts))
		}
		if len(meta) > 0 {
			line += " (" + strings.Join(meta, ", ") + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

func formatArtifacts(artifacts []entity.Artifact) []string {
	lines := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		line := fmt.Sprintf("- %s", firstNotEmpty(artifact.Title, artifact.Type, "artifact"))
		meta := make([]string, 0, 4)
		if artifact.ID != "" {
			meta = append(meta, "id="+artifact.ID)
		}
		if artifact.Type != "" {
			meta = append(meta, "type="+artifact.Type)
		}
		if artifact.Version != "" {
			meta = append(meta, "version="+artifact.Version)
		}
		if artifact.Status != "" {
			meta = append(meta, "status="+artifact.Status)
		}
		if len(meta) > 0 {
			line += " (" + strings.Join(meta, ", ") + ")"
		}
		lines = append(lines, line)
		if artifact.Summary != "" {
			lines = append(lines, indent(artifact.Summary, "  "))
		}
		if artifact.Content != "" {
			lines = append(lines, indent(artifact.Content, "  "))
		}
	}
	return lines
}

func formatConflicts(conflicts []entity.Conflict) []string {
	lines := make([]string, 0, len(conflicts))
	for _, conflict := range conflicts {
		line := fmt.Sprintf("- [%s] %s", firstNotEmpty(conflict.Severity, "conflict"), firstNotEmpty(conflict.Description, conflict.ID))
		if conflict.CanonFactID != "" {
			line += " (canon: " + conflict.CanonFactID + ")"
		}
		lines = append(lines, line)
		if conflict.SuggestedResolution != "" {
			lines = append(lines, indent(conflict.SuggestedResolution, "  "))
		}
	}
	return lines
}

func formatLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if text := Sanitize(strings.TrimSpace(line)); text != "" {
			out = append(out, "- "+text)
		}
	}
	return out
}

func writeSection(out *strings.Builder, label string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(out, "%s:\n%s\n", label, strings.Join(lines, "\n"))
}

func indent(text string, prefix string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func firstNotEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func cleanRaw(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		clean := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSecretKey(key) {
				clean[key] = "[redacted]"
				continue
			}
			clean[key] = cleanRaw(item)
		}
		return clean
	case []any:
		clean := make([]any, len(typed))
		for i, item := range typed {
			clean[i] = cleanRaw(item)
		}
		return clean
	case string:
		return Sanitize(typed)
	default:
		return typed
	}
}

func isSecretKey(key string) bool {
	normalized := strings.ToLower(key)
	for _, fragment := range []string{"token", "password", "secret", "credential"} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}
