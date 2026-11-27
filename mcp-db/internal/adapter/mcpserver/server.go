package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/SaaS/YouTube/mcp-db/internal/app"
	"github.com/SaaS/YouTube/mcp-db/internal/domain/entity"
)

type Service interface {
	Initialize(ctx context.Context, credential string, req entity.InitializeRequest) (entity.InitializeResult, error)
	ToolSpecs(ctx context.Context, credential string) ([]app.ToolSpec, error)
	CallTool(ctx context.Context, credential string, name string, args map[string]any) (map[string]any, error)
}

type Server struct {
	service Service
	timeout time.Duration
	logger  *slog.Logger
}

func New(service Service, timeout time.Duration, logger *slog.Logger) *Server {
	return &Server{service: service, timeout: timeout, logger: logger}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string  `json:"jsonrpc"`
	ID      any     `json:"id"`
	Result  any     `json:"result,omitempty"`
	Error   *rpcErr `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.timeout)
	defer cancel()

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeRPC(w, nil, rpcResponse{Error: &rpcErr{Code: -32700, Message: "parse error"}})
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		s.writeRPC(w, nil, rpcResponse{Error: &rpcErr{Code: -32700, Message: "parse error"}})
		return
	}
	credential := agentCredential(r)
	switch req.Method {
	case "initialize":
		s.initialize(ctx, w, req, credential)
	case "tools/list":
		s.listTools(ctx, w, req, credential)
	case "tools/call":
		s.callTool(ctx, w, req, credential)
	case "ping":
		s.writeRPC(w, req.ID, rpcResponse{Result: map[string]any{}})
	default:
		s.writeRPC(w, req.ID, rpcResponse{Error: &rpcErr{Code: -32601, Message: "method not found"}})
	}
}

func (s *Server) initialize(ctx context.Context, w http.ResponseWriter, req rpcRequest, credential string) {
	var params struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ClientInfo      map[string]any `json:"clientInfo"`
	}
	_ = json.Unmarshal(req.Params, &params)
	result, err := s.service.Initialize(ctx, credential, entity.InitializeRequest{
		ProtocolVersion: params.ProtocolVersion,
		Capabilities:    params.Capabilities,
		ClientInfo:      params.ClientInfo,
	})
	if err != nil {
		s.writeProtocolError(w, req.ID, err)
		return
	}
	if result.SessionID != "" {
		w.Header().Set("Mcp-Session-Id", result.SessionID)
	}
	s.writeRPC(w, req.ID, rpcResponse{Result: result})
}

func (s *Server) listTools(ctx context.Context, w http.ResponseWriter, req rpcRequest, credential string) {
	specs, err := s.service.ToolSpecs(ctx, credential)
	if err != nil {
		s.writeProtocolError(w, req.ID, err)
		return
	}
	s.writeRPC(w, req.ID, rpcResponse{Result: map[string]any{"tools": specs}})
}

func (s *Server) callTool(ctx context.Context, w http.ResponseWriter, req rpcRequest, credential string) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.writeRPC(w, req.ID, rpcResponse{Error: &rpcErr{Code: -32602, Message: "invalid params"}})
		return
	}
	if params.Name == "" {
		s.writeRPC(w, req.ID, rpcResponse{Error: &rpcErr{Code: -32602, Message: "invalid params"}})
		return
	}
	result, err := s.service.CallTool(ctx, credential, params.Name, params.Arguments)
	if err != nil {
		toolErr := entity.FromError(err)
		s.logToolOutcome(params.Name, toolErr.Code)
		errorValue := map[string]any{"code": toolErr.Code, "message": toolErr.Message}
		s.writeRPC(w, req.ID, rpcResponse{Result: toolResult(errorValue, true)})
		return
	}
	s.logToolOutcome(params.Name, "ok")
	s.writeRPC(w, req.ID, rpcResponse{Result: toolResult(result, false)})
}

func toolResult(value any, isError bool) map[string]any {
	encoded, _ := json.Marshal(value)
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(encoded)}},
		"structuredContent": value,
		"isError":           isError,
	}
}

func (s *Server) writeProtocolError(w http.ResponseWriter, id any, err error) {
	toolErr := entity.FromError(err)
	s.writeRPC(w, id, rpcResponse{Error: &rpcErr{
		Code:    -32001,
		Message: toolErr.Message,
		Data:    map[string]any{"code": toolErr.Code},
	}})
}

func (s *Server) writeRPC(w http.ResponseWriter, id any, response rpcResponse) {
	response.JSONRPC = "2.0"
	response.ID = id
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *Server) logToolOutcome(tool, outcome string) {
	if s.logger == nil {
		return
	}
	s.logger.Info("mcp tool call", "tool", tool, "outcome", outcome)
}

func agentCredential(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if fields := strings.Fields(header); len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
		return strings.TrimSpace(fields[1])
	}
	return strings.TrimSpace(r.Header.Get("X-Agent-Credential"))
}
