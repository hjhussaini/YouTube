// Package mcpdb adapts character data ports to mcp-db MCP tools.
package mcpdb

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
)

// Options configures the mcp-db client.
type Options struct {
	Endpoint  string
	Token     string
	SessionID string
	Timeout   time.Duration
}

// Client calls granted mcp-db tools over MCP JSON-RPC.
type Client struct {
	endpoint  string
	token     string
	sessionID string
	client    *http.Client
	nextID    atomic.Int64
}

// New creates an mcp-db client.
func New(opts Options) *Client {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		endpoint:  opts.Endpoint,
		token:     opts.Token,
		sessionID: opts.SessionID,
		client:    &http.Client{Timeout: timeout},
	}
}

type rpcRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	Params  toolRequest `json:"params"`
}

type toolRequest struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type toolResult struct {
	StructuredContent map[string]any `json:"structuredContent"`
	Content           []toolContent  `json:"content"`
	IsError           bool           `json:"isError"`
}

type toolContent struct {
	Type string         `json:"type"`
	Text string         `json:"text"`
	Data map[string]any `json:"data"`
}

func (c *Client) call(ctx context.Context, userID, tool string, args map[string]any) (map[string]any, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("%w: missing verified user scope", entity.ErrInvalidRequest)
	}
	if c == nil || c.endpoint == "" {
		return nil, fmt.Errorf("%w: mcp-db endpoint is not configured", entity.ErrUnavailable)
	}
	arguments := make(map[string]any, len(args)+1)
	for key, value := range args {
		if value != nil {
			arguments[key] = value
		}
	}
	arguments["user_id"] = userID
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      c.nextID.Add(1),
		Method:  "tools/call",
		Params:  toolRequest{Name: tool, Arguments: arguments},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: encode %s arguments", entity.ErrInvalidRequest, tool)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: create %s request", entity.ErrUnavailable, tool)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: call %s", entity.ErrUnavailable, tool)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: %s rejected the request", entity.ErrUnavailable, tool)
	}

	rpc, err := decodeRPC(resp.Header.Get("Content-Type"), resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: decode %s response", entity.ErrUnavailable, tool)
	}
	if rpc == nil {
		return nil, fmt.Errorf("%w: %s returned an empty response", entity.ErrUnavailable, tool)
	}
	if rpc.Error != nil {
		return nil, toolError(rpcErrorText(rpc.Error))
	}
	result, err := decodeToolResult(rpc.Result)
	if err != nil {
		return nil, fmt.Errorf("%w: decode %s result", entity.ErrUnavailable, tool)
	}
	if result.IsError {
		return nil, toolError(resultErrorCode(result))
	}
	return result.StructuredContent, nil
}

func decodeRPC(contentType string, body io.Reader) (*rpcResponse, error) {
	data, err := io.ReadAll(io.LimitReader(body, 8<<20))
	if err != nil {
		return nil, err
	}
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			message := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if message == "" || message == "[DONE]" {
				continue
			}
			rpc := &rpcResponse{}
			if err := json.Unmarshal([]byte(message), rpc); err != nil {
				continue
			}
			if rpc.JSONRPC != "" || len(rpc.Result) > 0 || rpc.Error != nil {
				return rpc, nil
			}
		}
		return nil, scanner.Err()
	}
	rpc := &rpcResponse{}
	if err := json.Unmarshal(data, rpc); err != nil {
		return nil, err
	}
	return rpc, nil
}

func decodeToolResult(raw json.RawMessage) (toolResult, error) {
	result := toolResult{StructuredContent: map[string]any{}}
	if len(raw) == 0 {
		return result, nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return result, err
	}
	if len(result.StructuredContent) > 0 {
		return result, nil
	}
	for _, content := range result.Content {
		if len(content.Data) > 0 {
			result.StructuredContent = content.Data
			return result, nil
		}
		if strings.TrimSpace(content.Text) == "" {
			continue
		}
		fields := map[string]any{}
		if err := json.Unmarshal([]byte(content.Text), &fields); err == nil {
			result.StructuredContent = fields
			return result, nil
		}
	}
	return result, nil
}

func rpcErrorText(err *rpcError) string {
	if err == nil {
		return ""
	}
	var data struct {
		Code string `json:"code"`
	}
	if len(err.Data) > 0 && json.Unmarshal(err.Data, &data) == nil && data.Code != "" {
		return data.Code
	}
	switch err.Code {
	case -32601:
		return "denied"
	case -32602:
		return "invalid_input"
	default:
		return "error"
	}
}

func resultErrorCode(result toolResult) string {
	if code := textField(result.StructuredContent, "code"); code != "" {
		return code
	}
	if message := textField(result.StructuredContent, "error", "message"); message != "" {
		return "error"
	}
	return "error"
}

func toolError(code string) error {
	switch strings.ToLower(code) {
	case "not_found":
		return fmt.Errorf("%w: %s", entity.ErrNotFound, code)
	case "invalid_input", "invalid_scope", "unauthorized", "denied", "forbidden":
		return fmt.Errorf("%w: %s", entity.ErrInvalidRequest, code)
	default:
		return fmt.Errorf("%w: %s", entity.ErrUnavailable, code)
	}
}

func textField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
