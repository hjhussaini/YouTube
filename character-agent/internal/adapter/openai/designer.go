// Package openai adapts character design ports to an OpenAI-compatible chat API.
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

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

// Options configures the chat completion adapter.
type Options struct {
	BaseURL      string
	APIKey       string
	Model        string
	SystemPrompt string
	Timeout      time.Duration
}

// Designer generates definitions through an OpenAI-compatible chat API.
type Designer struct {
	endpoint     string
	apiKey       string
	model        string
	systemPrompt string
	client       *http.Client
}

// New creates a Designer.
func New(opts Options) *Designer {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Designer{
		endpoint:     chatEndpoint(opts.BaseURL),
		apiKey:       opts.APIKey,
		model:        opts.Model,
		systemPrompt: strings.TrimSpace(opts.SystemPrompt),
		client:       &http.Client{Timeout: timeout},
	}
}

func (d *Designer) prompt(fallback string) string {
	if d.systemPrompt != "" {
		return d.systemPrompt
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

type imagePart struct {
	Type     string   `json:"type"`
	ImageURL imageURL `json:"image_url"`
}

type imageURL struct {
	URL string `json:"url"`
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

const systemPrompt = `You are character-agent, a character design specialist for animated YouTube series.
Return only a single JSON object. Never include prose, Markdown, or code fences.
The object must have exactly these keys:
{
  "name": "string",
  "role": "string",
  "description": "one paragraph",
  "summary": "one short paragraph",
  "profile": {
    "age": "string",
    "gender": "string",
    "appearance": {"face":"","hair":"","body":"","palette":"","silhouette":"","clothing":""},
    "personality": {"traits":[],"flaws":[],"motivations":[],"fears":[],"speech_patterns":[]},
    "voice": "string",
    "backstory": "string",
    "relationships": []
  },
  "accessories": [
    {"name":"","category":"eyewear|wristwear|audio|headwear|jewelry|bag|weapon|other","description":"","placement":"","is_signature":false}
  ]
}
Every trait must be visible or audible on screen. Do not write stories or scripts.
Do not copy a protected character likeness. Use only facts supplied by the caller and the reference images.`

const referencePrompt = `You are character-agent. Analyze the supplied character reference images.
Return only a single JSON object with keys: appearance (object with face, hair, body, palette, silhouette, clothing),
visible_accessories (array of objects with name, category, description, placement, is_signature),
proportions (string), and notes (array of strings).
Describe only what is visibly present. Do not invent facts.`

// Define generates a new character definition.
func (d *Designer) Define(ctx context.Context, input entity.DesignInput) (entity.Design, error) {
	user := definePrompt(input)
	text, err := d.complete(ctx, d.prompt(systemPrompt), user, nil)
	if err != nil {
		return entity.Design{}, fmt.Errorf("define character: %w", err)
	}
	design, err := decodeDesign(text)
	if err != nil {
		return entity.Design{}, fmt.Errorf("define character: %w", err)
	}
	return design, nil
}

// Revise generates a new version from an existing definition.
func (d *Designer) Revise(ctx context.Context, input entity.DesignInput) (entity.Design, error) {
	user := revisePrompt(input)
	text, err := d.complete(ctx, d.prompt(systemPrompt), user, nil)
	if err != nil {
		return entity.Design{}, fmt.Errorf("revise character: %w", err)
	}
	design, err := decodeDesign(text)
	if err != nil {
		return entity.Design{}, fmt.Errorf("revise character: %w", err)
	}
	return design, nil
}

// AnalyzeReferences extracts visual observations from uploaded images.
func (d *Designer) AnalyzeReferences(ctx context.Context, images []entity.ReferenceImage) (map[string]any, error) {
	if len(images) == 0 {
		return map[string]any{}, nil
	}
	urls := make([]string, 0, len(images))
	notes := make([]string, 0, len(images))
	for _, image := range images {
		if strings.TrimSpace(image.StorageURI) != "" {
			urls = append(urls, image.StorageURI)
		}
		if strings.TrimSpace(image.Description) != "" {
			notes = append(notes, fmt.Sprintf("%s reference: %s", image.Kind, image.Description))
		}
	}
	user := "Task: ANALYZE_REFERENCE\nAnalyze these reference images. " + strings.Join(notes, " ")
	text, err := d.complete(ctx, d.prompt(referencePrompt), user, urls)
	if err != nil {
		return nil, fmt.Errorf("analyze references: %w", err)
	}
	fields, err := decodeObject(text)
	if err != nil {
		return nil, fmt.Errorf("analyze references: %w", err)
	}
	return fields, nil
}

func (d *Designer) complete(ctx context.Context, system, user string, images []string) (string, error) {
	if d == nil || d.endpoint == "" {
		return "", fmt.Errorf("%w: chat endpoint is not configured", entity.ErrUnavailable)
	}
	content := []any{textPart{Type: "text", Text: user}}
	for _, url := range images {
		content = append(content, imagePart{Type: "image_url", ImageURL: imageURL{URL: url}})
	}
	body, err := json.Marshal(chatRequest{
		Model: d.model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: content},
		},
	})
	if err != nil {
		return "", fmt.Errorf("encode chat request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if d.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+d.apiKey)
	}

	resp, err := d.client.Do(req)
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

func decodeDesign(raw string) (entity.Design, error) {
	fields, err := decodeObject(raw)
	if err != nil {
		return entity.Design{}, err
	}
	design := entity.Design{
		Name:        textField(fields, "name"),
		Role:        textField(fields, "role"),
		Description: textField(fields, "description"),
		Summary:     textField(fields, "summary"),
		Profile:     objectField(fields, "profile"),
	}
	if design.Name == "" {
		return entity.Design{}, fmt.Errorf("%w: designer returned no character name", entity.ErrUnavailable)
	}
	if design.Description == "" {
		design.Description = design.Summary
	}
	if design.Profile == nil {
		design.Profile = map[string]any{}
	}
	items, _ := fields["accessories"].([]any)
	for _, item := range items {
		fields, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := textField(fields, "name")
		if name == "" {
			continue
		}
		design.Accessories = append(design.Accessories, entity.Accessory{
			Name:        name,
			Category:    accessoryCategory(textField(fields, "category")),
			Description: textField(fields, "description"),
			Placement:   textField(fields, "placement"),
			IsSignature: boolField(fields, "is_signature"),
		})
	}
	return design, nil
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
		return nil, fmt.Errorf("%w: designer returned no JSON object", entity.ErrUnavailable)
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(text[start:end+1]), &fields); err != nil {
		return nil, fmt.Errorf("%w: decode designer output: %v", entity.ErrUnavailable, err)
	}
	return fields, nil
}

func definePrompt(input entity.DesignInput) string {
	parts := append([]string{"Task: DEFINE_CHARACTER"}, defineDetails(input)...)
	return strings.Join(parts, "\n")
}

func defineDetails(input entity.DesignInput) []string {
	parts := []string{"Character brief: " + input.Brief}
	if input.Series.Name != "" {
		parts = append(parts, "Series: "+input.Series.Name)
	}
	if input.Series.Purpose != "" {
		parts = append(parts, "Series purpose: "+input.Series.Purpose)
	}
	tone := first(input.Tone, input.Series.Tone)
	if tone != "" {
		parts = append(parts, "Tone: "+tone)
	}
	audience := first(input.TargetAudience, input.Series.TargetAudience)
	if audience != "" {
		parts = append(parts, "Target audience: "+audience)
	}
	language := first(input.Language, input.Series.Language)
	if language != "" {
		parts = append(parts, "Language: "+language)
	}
	style := first(input.ArtStyle, input.Series.ArtStyle)
	if style != "" {
		parts = append(parts, "Art style: "+style)
	}
	if input.Constraints != "" {
		parts = append(parts, "Constraints: "+input.Constraints)
	}
	if len(input.Observations) > 0 {
		encoded, _ := json.Marshal(input.Observations)
		parts = append(parts, "Reference analysis (visual ground truth): "+string(encoded))
	}
	return parts
}

func revisePrompt(input entity.DesignInput) string {
	current, _ := json.Marshal(input.Current)
	parts := []string{
		"Task: REVISE_CHARACTER",
		"Edit instruction: " + input.EditInstruction,
		"Approved current definition: " + string(current),
	}
	parts = append(parts, defineDetails(input)...)
	parts = append(parts, "Create a new complete definition. Preserve every trait not explicitly changed.")
	return strings.Join(parts, "\n")
}

func chatEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base + "/chat/completions"
}

func accessoryCategory(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "eyewear", "wristwear", "audio", "headwear", "jewelry", "bag", "weapon", "other":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "other"
	}
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func textField(fields map[string]any, key string) string {
	if value, ok := fields[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func objectField(fields map[string]any, key string) map[string]any {
	object, _ := fields[key].(map[string]any)
	return object
}

func boolField(fields map[string]any, key string) bool {
	value, _ := fields[key].(bool)
	return value
}
