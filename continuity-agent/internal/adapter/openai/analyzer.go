// Package openai adapts continuity analysis to an OpenAI-compatible chat API.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
)

type Options struct {
	BaseURL      string
	APIKey       string
	Model        string
	SystemPrompt string
	Timeout      time.Duration
}

type Analyzer struct {
	endpoint     string
	apiKey       string
	model        string
	systemPrompt string
	client       *http.Client
}

func New(opts Options) *Analyzer {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Analyzer{
		endpoint:     chatEndpoint(opts.BaseURL),
		apiKey:       opts.APIKey,
		model:        opts.Model,
		systemPrompt: strings.TrimSpace(opts.SystemPrompt),
		client:       &http.Client{Timeout: timeout},
	}
}

func (a *Analyzer) prompt(fallback string) string {
	if a.systemPrompt != "" {
		return a.systemPrompt
	}
	return fallback
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}
type textPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

const validatePrompt = `You are continuity-agent, a continuity guardian and canon keeper for animated YouTube series.
Return only a single JSON object. Never include prose, Markdown, or code fences.
The object must have exactly these keys:
{
  "result": "pass" | "conflicts_found",
  "summary": "string",
  "conflicts": [
	{
	  "description": "string",
	  "severity": "minor" | "major" | "blocking",
	  "suggested_resolution": "string",
	  "owning_agent": "story-agent" | "character-agent",
	  "canon_fact_id": "string or empty"
	}
  ]
}
Rules:
- Validate only against provided approved canon/context. Do not invent facts.
- Hard contradictions are blocking; visible inconsistencies major; cosmetic details minor.
- Cite the canon being contradicted in the description.
- If no conflicts, return result "pass" and an empty conflicts array.
- Do not rewrite the artifact.`

const extractPrompt = `You are continuity-agent. Extract canon proposals from an approved artifact.
Return only a single JSON object. Never include prose, Markdown, or code fences.
The object must have exactly this key:
{
  "canon_updates": [
	{
	  "category": "world" | "character" | "timeline" | "relationship" | "item",
	  "subject": "string",
	  "fact": "string",
	  "source": "string"
	}
  ]
}
Rules:
- Extract only facts supported by the approved artifact and supplied context.
- Capture character states, accessories, relationships, world rules, and timeline events.
- Do not propose canon from drafts; the caller only invokes this for approved artifacts.`

func (a *Analyzer) Validate(ctx context.Context, input entity.ValidationInput) (entity.ValidationReport, error) {
	text, err := a.complete(ctx, a.prompt(validatePrompt), "Task: VALIDATE\n"+validationUserPrompt(input))
	if err != nil {
		return entity.ValidationReport{}, fmt.Errorf("validate continuity: %w", err)
	}
	fields, err := decodeObject(text)
	if err != nil {
		return entity.ValidationReport{}, fmt.Errorf("validate continuity: %w", err)
	}
	report := entity.ValidationReport{Result: textField(fields, "result"), Summary: textField(fields, "summary")}
	items, _ := fields["conflicts"].([]any)
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		conflict := entity.Conflict{
			CanonFactID:         textField(row, "canon_fact_id"),
			Description:         textField(row, "description"),
			Severity:            normalizeSeverity(textField(row, "severity")),
			SuggestedResolution: textField(row, "suggested_resolution"),
			OwningAgent:         normalizeOwner(textField(row, "owning_agent")),
		}
		if conflict.Description == "" {
			continue
		}
		report.Conflicts = append(report.Conflicts, conflict)
	}
	if report.Result != entity.ResultPass && report.Result != entity.ResultConflictsFound {
		if len(report.Conflicts) > 0 {
			report.Result = entity.ResultConflictsFound
		} else {
			report.Result = entity.ResultPass
		}
	}
	if report.Result == entity.ResultPass {
		report.Conflicts = nil
	}
	return report, nil
}

func (a *Analyzer) ExtractCanon(ctx context.Context, input entity.CanonInput) ([]entity.CanonUpdate, error) {
	text, err := a.complete(ctx, a.prompt(extractPrompt), "Task: EXTRACT_CANON\n"+canonUserPrompt(input))
	if err != nil {
		return nil, fmt.Errorf("extract canon: %w", err)
	}
	fields, err := decodeObject(text)
	if err != nil {
		return nil, fmt.Errorf("extract canon: %w", err)
	}
	items, _ := fields["canon_updates"].([]any)
	updates := make([]entity.CanonUpdate, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		update := entity.CanonUpdate{
			Category: normalizeCategory(textField(row, "category")),
			Subject:  textField(row, "subject"),
			Fact:     textField(row, "fact"),
			Source:   textField(row, "source"),
			Status:   entity.StatusPendingConfirmation,
		}
		if update.Subject == "" || update.Fact == "" {
			continue
		}
		updates = append(updates, update)
	}
	return updates, nil
}

func (a *Analyzer) complete(ctx context.Context, system, user string) (string, error) {
	if a == nil || a.endpoint == "" {
		return "", fmt.Errorf("%w: chat endpoint is not configured", entity.ErrUnavailable)
	}
	body, err := json.Marshal(chatRequest{Model: a.model, Messages: []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: []any{textPart{Type: "text", Text: user}}}}})
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if a.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+a.apiKey)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("call chat API: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", fmt.Errorf("read chat response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("%w: chat API returned %d", entity.ErrUnavailable, resp.StatusCode)
	}
	var decoded chatResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("decode chat response: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return "", fmt.Errorf("%w: chat API returned no choices", entity.ErrUnavailable)
	}
	return chatText(decoded.Choices[0].Message.Content)
}

func chatText(raw json.RawMessage) (string, error) {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var builder strings.Builder
		for _, part := range parts {
			builder.WriteString(part.Text)
		}
		return builder.String(), nil
	}
	return "", fmt.Errorf("%w: chat API returned unsupported content", entity.ErrUnavailable)
}

func decodeObject(raw string) (map[string]any, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	if end := strings.LastIndex(text, "```"); end >= 0 {
		text = text[:end]
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("%w: analyzer returned no JSON object", entity.ErrUnavailable)
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(text[start:end+1]), &fields); err != nil {
		return nil, fmt.Errorf("%w: decode analyzer output: %v", entity.ErrUnavailable, err)
	}
	return fields, nil
}

func validationUserPrompt(input entity.ValidationInput) string {
	series, _ := json.Marshal(input.Series)
	content, _ := json.Marshal(input.Content)
	canon, _ := json.Marshal(input.CanonFacts)
	timeline, _ := json.Marshal(input.Timeline)
	characters, _ := json.Marshal(input.CharacterStates)
	return strings.Join([]string{
		"Series: " + string(series),
		"Target type: " + input.TargetType,
		"Target id: " + input.TargetID,
		fmt.Sprintf("Episode number: %d", input.EpisodeNumber),
		"Artifact: " + string(content),
		"Active canon facts: " + string(canon),
		"Timeline: " + string(timeline),
		"Character states: " + string(characters),
		"Continuity notes: " + strings.Join(input.ContinuityNotes, " | "),
		"Previous episode summary: " + input.PreviousSummary,
		"Constraints: " + input.Constraints,
	}, "\n")
}

func canonUserPrompt(input entity.CanonInput) string {
	series, _ := json.Marshal(input.Series)
	content, _ := json.Marshal(input.Content)
	canon, _ := json.Marshal(input.CanonFacts)
	return strings.Join([]string{
		"Series: " + string(series),
		"Target type: " + input.TargetType,
		"Target id: " + input.TargetID,
		fmt.Sprintf("Episode number: %d", input.EpisodeNumber),
		"Approved artifact: " + string(content),
		"Active canon facts: " + string(canon),
	}, "\n")
}

func chatEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base + "/chat/completions"
}

func normalizeSeverity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case entity.SeverityBlocking, entity.SeverityMajor, entity.SeverityMinor:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return entity.SeverityMajor
	}
}

func normalizeOwner(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case entity.AgentCharacter:
		return entity.AgentCharacter
	default:
		return entity.AgentStory
	}
}

func normalizeCategory(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "world", "character", "timeline", "relationship", "item":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "world"
	}
}

func textField(fields map[string]any, key string) string {
	if value, ok := fields[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}
