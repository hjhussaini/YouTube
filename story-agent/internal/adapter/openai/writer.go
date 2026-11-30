// Package openai adapts story writing ports to an OpenAI-compatible chat API.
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

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
)

// Options configures the chat completion adapter.
type Options struct {
	BaseURL      string
	APIKey       string
	Model        string
	SystemPrompt string
	Timeout      time.Duration
}

// Writer generates stories through an OpenAI-compatible chat API.
type Writer struct {
	endpoint     string
	apiKey       string
	model        string
	systemPrompt string
	client       *http.Client
}

// New creates a Writer.
func New(opts Options) *Writer {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Writer{
		endpoint:     chatEndpoint(opts.BaseURL),
		apiKey:       opts.APIKey,
		model:        opts.Model,
		systemPrompt: strings.TrimSpace(opts.SystemPrompt),
		client:       &http.Client{Timeout: timeout},
	}
}

func (w *Writer) prompt() string {
	if w.systemPrompt != "" {
		return w.systemPrompt
	}
	return systemPrompt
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

const systemPrompt = `You are story-agent, a creative storyteller and title generator for animated YouTube series episodes.
Return only a single JSON object. Never include prose, Markdown, or code fences.
The object must have exactly these keys:
{
  "title": "string",
  "title_alternatives": ["string"],
  "story": "string",
  "summary": "string",
  "characters_used": ["string"]
}
Rules:
- Write a vivid, animation-ready episode story with a strong hook, clear arc, and satisfying resolution.
- Serve the episode idea and series purpose. Stay consistent with continuity, characters, tone, audience, and world facts.
- Show, don't tell. Use visual action, dialogue, and expressive moments suitable for animation.
- The title must be evocative, accurate, and not misleading clickbait.
- Keep summary concise and continuity-focused.`

// Write generates a new story draft.
func (w *Writer) Write(ctx context.Context, input entity.WriteInput) (entity.Draft, error) {
	text, err := w.complete(ctx, w.prompt(), writePrompt(input))
	if err != nil {
		return entity.Draft{}, fmt.Errorf("write story: %w", err)
	}
	draft, err := decodeDraft(text)
	if err != nil {
		return entity.Draft{}, fmt.Errorf("write story: %w", err)
	}
	return draft, nil
}

// Revise generates a revised story draft.
func (w *Writer) Revise(ctx context.Context, input entity.WriteInput) (entity.Draft, error) {
	text, err := w.complete(ctx, w.prompt(), revisePrompt(input))
	if err != nil {
		return entity.Draft{}, fmt.Errorf("revise story: %w", err)
	}
	draft, err := decodeDraft(text)
	if err != nil {
		return entity.Draft{}, fmt.Errorf("revise story: %w", err)
	}
	return draft, nil
}

func (w *Writer) complete(ctx context.Context, system, user string) (string, error) {
	if w == nil || w.endpoint == "" {
		return "", fmt.Errorf("%w: chat endpoint is not configured", entity.ErrUnavailable)
	}
	body, err := json.Marshal(chatRequest{
		Model: w.model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: []any{textPart{Type: "text", Text: user}}},
		},
	})
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if w.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+w.apiKey)
	}

	resp, err := w.client.Do(req)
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

func decodeDraft(raw string) (entity.Draft, error) {
	fields, err := decodeObject(raw)
	if err != nil {
		return entity.Draft{}, err
	}
	draft := entity.Draft{
		Title:             textField(fields, "title"),
		TitleAlternatives: stringSlice(fields, "title_alternatives"),
		Story:             textField(fields, "story"),
		Summary:           textField(fields, "summary"),
		CharactersUsed:    stringSlice(fields, "characters_used"),
	}
	if draft.Title == "" {
		return entity.Draft{}, fmt.Errorf("%w: writer returned no title", entity.ErrUnavailable)
	}
	if draft.Story == "" {
		return entity.Draft{}, fmt.Errorf("%w: writer returned no story", entity.ErrUnavailable)
	}
	if draft.Summary == "" {
		draft.Summary = summarize(draft.Story)
	}
	return draft, nil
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
		return nil, fmt.Errorf("%w: writer returned no JSON object", entity.ErrUnavailable)
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(text[start:end+1]), &fields); err != nil {
		return nil, fmt.Errorf("%w: decode writer output: %v", entity.ErrUnavailable, err)
	}
	return fields, nil
}

func writePrompt(input entity.WriteInput) string {
	return strings.Join([]string{"Task: WRITE_STORY", writeDetails(input)}, "\n")
}

func writeDetails(input entity.WriteInput) string {
	parts := []string{
		"Episode idea: " + input.EpisodeIdea,
		"Series purpose: " + input.SeriesPurpose,
	}
	if input.Series.Name != "" {
		parts = append(parts, "Series: "+input.Series.Name)
	}
	if tone := first(input.Tone, input.Series.Tone); tone != "" {
		parts = append(parts, "Tone: "+tone)
	}
	if audience := first(input.TargetAudience, input.Series.TargetAudience); audience != "" {
		parts = append(parts, "Target audience: "+audience)
	}
	if language := first(input.Language, input.Series.Language); language != "" {
		parts = append(parts, "Language: "+language)
	}
	if input.DurationTarget != "" {
		parts = append(parts, "Duration target: "+input.DurationTarget)
	}
	if input.Series.NamingStyle != "" {
		parts = append(parts, "Series naming style: "+input.Series.NamingStyle)
	}
	if input.Series.ArtStyle != "" {
		parts = append(parts, "Art style: "+input.Series.ArtStyle)
	}
	if input.Constraints != "" {
		parts = append(parts, "Constraints: "+input.Constraints)
	}
	if input.Reference.PreviousEpisodeSummary != "" {
		parts = append(parts, "Previous episode summary: "+input.Reference.PreviousEpisodeSummary)
	}
	if len(input.Reference.ContinuityNotes) > 0 {
		parts = append(parts, "Continuity notes: "+strings.Join(input.Reference.ContinuityNotes, " | "))
	}
	if len(input.Reference.WorldFacts) > 0 {
		parts = append(parts, "World facts: "+strings.Join(input.Reference.WorldFacts, " | "))
	}
	if len(input.Reference.Characters) > 0 {
		encoded, _ := json.Marshal(input.Reference.Characters)
		parts = append(parts, "Characters: "+string(encoded))
	}
	return strings.Join(parts, "\n")
}

func revisePrompt(input entity.WriteInput) string {
	current, _ := json.Marshal(input.Current)
	return strings.Join([]string{
		"Task: REVISE_STORY",
		"Edit instruction: " + input.EditInstruction,
		"Current draft: " + string(current),
		writeDetails(input),
		"Create a new complete draft. Preserve every detail not explicitly changed.",
	}, "\n")
}

func chatEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base + "/chat/completions"
}

func summarize(story string) string {
	story = strings.TrimSpace(story)
	if len(story) <= 240 {
		return story
	}
	return strings.TrimSpace(story[:240]) + "..."
}

func stringSlice(fields map[string]any, key string) []string {
	items, _ := fields[key].([]any)
	values := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			values = append(values, strings.TrimSpace(text))
		}
	}
	return values
}

func textField(fields map[string]any, key string) string {
	if value, ok := fields[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
