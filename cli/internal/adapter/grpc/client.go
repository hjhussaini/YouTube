// Package grpc adapts the CLI domain to the API gateway gRPC service.
package grpc

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SaaS/YouTube/cli/internal/domain/entity"
	"github.com/SaaS/YouTube/cli/internal/domain/usecase"
	gatewaycontract "github.com/SaaS/YouTube/cli/pkg/gateway"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

// Options configures the gateway client.
type Options struct {
	Address        string
	TLS            bool
	CAFile         string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
}

// Client is a gRPC-backed Gateway implementation.
type Client struct {
	conn           *grpc.ClientConn
	requestTimeout time.Duration
}

var _ usecase.Gateway = (*Client)(nil)

// New dials the gateway and returns a Client.
func New(ctx context.Context, opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Address) == "" {
		return nil, fmt.Errorf("%w: gateway address is empty", entity.ErrConfig)
	}
	if opts.ConnectTimeout <= 0 {
		opts.ConnectTimeout = 5 * time.Second
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = 30 * time.Second
	}

	creds, err := transportCredentials(opts)
	if err != nil {
		return nil, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, opts.ConnectTimeout)
	defer cancel()
	conn, err := grpc.DialContext(
		dialCtx,
		opts.Address,
		grpc.WithTransportCredentials(creds),
		grpc.WithBlock(),
		grpc.WithReturnConnectionError(),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: connect to gateway failed; check gateway.address and network/TLS settings: %s", entity.ErrNetwork, redactError(err, opts.Address))
	}
	return &Client{conn: conn, requestTimeout: opts.RequestTimeout}, nil
}

// Close releases the gateway connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("close gateway connection: %w", err)
	}
	return nil
}

// HandleRequest sends one request and decodes the gateway response.
func (c *Client) HandleRequest(ctx context.Context, req entity.GatewayRequest) (entity.GatewayResponse, error) {
	if c == nil || c.conn == nil {
		return entity.GatewayResponse{}, fmt.Errorf("%w: gateway client is not connected", entity.ErrConfig)
	}
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	wireReq, err := encodeRequest(req)
	if err != nil {
		return entity.GatewayResponse{}, err
	}
	wireResp := &structpb.Struct{}
	if err := c.conn.Invoke(ctx, gatewaycontract.HandleRequestMethod, wireReq, wireResp); err != nil {
		return entity.GatewayResponse{}, mapGRPCError(err)
	}
	return decodeResponse(wireResp.AsMap()), nil
}

func transportCredentials(opts Options) (credentials.TransportCredentials, error) {
	if !opts.TLS {
		return insecure.NewCredentials(), nil
	}
	if opts.CAFile != "" {
		creds, err := credentials.NewClientTLSFromFile(opts.CAFile, "")
		if err != nil {
			return nil, fmt.Errorf("%w: load gateway TLS CA; check gateway.ca_file and certificate permissions: %v", entity.ErrConfig, err)
		}
		return creds, nil
	}
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}), nil
}

func encodeRequest(req entity.GatewayRequest) (*structpb.Struct, error) {
	payload := make(map[string]any, len(req.Payload))
	for key, value := range req.Payload {
		switch key {
		case "client_type", "action", "session_token":
			continue
		}
		if value != nil {
			payload[key] = value
		}
	}
	fields := map[string]any{
		"client_type":   req.ClientType,
		"action":        req.Action,
		"session_token": req.SessionToken,
		"payload":       payload,
	}
	wire, err := structpb.NewStruct(fields)
	if err != nil {
		return nil, fmt.Errorf("%w: encode gateway request: %v", entity.ErrProtocol, err)
	}
	return wire, nil
}

func decodeResponse(fields map[string]any) entity.GatewayResponse {
	resp := entity.GatewayResponse{
		Status:         firstString(fields, "status"),
		ErrorCode:      firstString(fields, "error_code", "code"),
		Error:          firstString(fields, "error", "error_message"),
		Message:        firstString(fields, "message", "assistant_message", "text"),
		AccessToken:    firstString(fields, "access_token", "session_token"),
		RefreshToken:   firstString(fields, "refresh_token"),
		ExpiresIn:      firstInt(fields, "expires_in", "expiresIn"),
		UserID:         firstString(fields, "user_id", "userId"),
		SeriesID:       firstString(fields, "series_id", "seriesId"),
		RunID:          firstString(fields, "run_id", "runId"),
		TargetType:     firstString(fields, "target_type", "targetType"),
		TargetID:       firstString(fields, "target_id", "targetId"),
		EpisodeNumber:  int(firstInt(fields, "episode_number", "episodeNumber")),
		NeedsInputType: firstString(fields, "needs_input_type", "input_type"),
		Tasks:          decodeTasks(asSlice(fields["tasks"])),
		Artifacts:      decodeArtifacts(asSlice(fields["artifacts"])),
		Conflicts:      decodeConflicts(asSlice(fields["conflicts"])),
		NextActions:    decodeNextActions(asSlice(fields["next_actions"])),
		Raw:            fields,
	}
	resp.User = decodeUser(asMap(fields["user"]))
	if resp.User.ID == "" {
		resp.User.ID = resp.UserID
	}
	if expiresAt := firstString(fields, "expires_at", "expiresAt"); expiresAt != "" {
		if parsed, err := time.Parse(time.RFC3339, expiresAt); err == nil {
			resp.ExpiresAt = parsed
		}
	}
	resp.SeriesID = firstNonEmpty(resp.SeriesID, firstString(asMap(fields["context"]), "series_id"))
	resp.Malformed = len(fields) == 0 || !hasRecognizedField(fields)
	return resp
}

func hasRecognizedField(fields map[string]any) bool {
	for _, key := range []string{
		"status", "message", "error", "error_code", "access_token", "refresh_token",
		"user", "user_id", "tasks", "artifacts", "conflicts", "next_actions",
	} {
		if _, ok := fields[key]; ok {
			return true
		}
	}
	return false
}

func decodeUser(fields map[string]any) entity.User {
	return entity.User{
		ID:          firstString(fields, "id", "user_id", "userId"),
		Username:    firstString(fields, "username", "name"),
		Role:        firstString(fields, "role"),
		DisplayName: firstString(fields, "display_name", "displayName"),
	}
}

func decodeTasks(items []any) []entity.Task {
	if len(items) == 0 {
		return nil
	}
	tasks := make([]entity.Task, 0, len(items))
	for _, item := range items {
		fields := asMap(item)
		if len(fields) == 0 {
			continue
		}
		tasks = append(tasks, entity.Task{
			ID:       firstString(fields, "id", "task_id"),
			Agent:    firstString(fields, "agent", "agent_name"),
			Task:     firstString(fields, "task", "description", "title"),
			Status:   firstString(fields, "status"),
			Attempts: int(firstInt(fields, "attempts", "attempt_count")),
		})
	}
	return tasks
}

func decodeArtifacts(items []any) []entity.Artifact {
	if len(items) == 0 {
		return nil
	}
	artifacts := make([]entity.Artifact, 0, len(items))
	for _, item := range items {
		fields := asMap(item)
		if len(fields) == 0 {
			continue
		}
		artifacts = append(artifacts, entity.Artifact{
			ID:      firstString(fields, "id", "artifact_id", "target_id"),
			Type:    firstString(fields, "type", "target_type", "artifact_type"),
			Version: firstString(fields, "version"),
			Status:  firstString(fields, "status"),
			Title:   firstString(fields, "title", "name"),
			Content: formatValue(firstValue(fields, "content", "story", "body", "text", "profile")),
			Summary: firstString(fields, "summary", "description"),
		})
	}
	return artifacts
}

func decodeConflicts(items []any) []entity.Conflict {
	if len(items) == 0 {
		return nil
	}
	conflicts := make([]entity.Conflict, 0, len(items))
	for _, item := range items {
		fields := asMap(item)
		if len(fields) == 0 {
			continue
		}
		conflicts = append(conflicts, entity.Conflict{
			ID:                  firstString(fields, "id", "conflict_id"),
			CanonFactID:         firstString(fields, "canon_fact_id", "canon_id"),
			Description:         firstString(fields, "description", "message", "detail"),
			Severity:            firstString(fields, "severity"),
			OwningAgent:         firstString(fields, "owning_agent", "agent"),
			SuggestedResolution: firstString(fields, "suggested_resolution", "resolution"),
		})
	}
	return conflicts
}

func decodeNextActions(items []any) []string {
	if len(items) == 0 {
		return nil
	}
	actions := make([]string, 0, len(items))
	for _, item := range items {
		if text := strings.TrimSpace(asString(item)); text != "" {
			actions = append(actions, text)
			continue
		}
		fields := asMap(item)
		text := firstString(fields, "action", "description", "label", "text")
		if text != "" {
			actions = append(actions, text)
		}
	}
	return actions
}

func mapGRPCError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled {
		return fmt.Errorf("%w: request cancelled", entity.ErrInterrupted)
	}
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied:
		return fmt.Errorf("%w: gateway rejected the session", entity.ErrAuthRequired)
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%w: gateway is unreachable; check gateway.address and network/TLS settings", entity.ErrNetwork)
	case codes.InvalidArgument, codes.FailedPrecondition:
		return fmt.Errorf("%w: gateway rejected the request", entity.ErrProtocol)
	case codes.Internal, codes.Unknown, codes.Unimplemented:
		return fmt.Errorf("%w: gateway returned an unexpected response", entity.ErrProtocol)
	default:
		return fmt.Errorf("gateway call failed with code %s", status.Code(err).String())
	}
}

func asMap(value any) map[string]any {
	switch typed := value.(type) {
	case map[string]any:
		return typed
	default:
		return nil
	}
}

func asSlice(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	default:
		return nil
	}
}

func asString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case bool:
		return strconv.FormatBool(typed)
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func asInt(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case float32:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case string:
		parsed, err := strconv.Atoi(typed)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func firstValue(fields map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := fields[key]; ok && value != nil {
			return value
		}
	}
	return nil
}

func firstString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key]; ok {
			if text := strings.TrimSpace(asString(value)); text != "" {
				return text
			}
		}
	}
	return ""
}

func firstInt(fields map[string]any, keys ...string) int64 {
	for _, key := range keys {
		if value, ok := fields[key]; ok {
			if parsed := asInt(value); parsed != 0 {
				return int64(parsed)
			}
		}
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func formatValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	data, err := json.Marshal(value)
	if err != nil {
		return asString(value)
	}
	return string(data)
}

func redactError(err error, address string) string {
	return strings.ReplaceAll(err.Error(), address, "<gateway>")
}
