// Package grpcclient adapts downstream gRPC services to gateway ports.
package grpcclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/api-gateway/internal/domain/entity"
	"github.com/SaaS/YouTube/api-gateway/internal/domain/usecase"
	"github.com/SaaS/YouTube/api-gateway/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

// Options configures downstream gRPC clients.
type Options struct {
	Address        string
	TLS            bool
	CAFile         string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
}

// Client is a generic gRPC client for auth-server and the orchestrator.
type Client struct {
	conn           *grpc.ClientConn
	requestTimeout time.Duration
}

var (
	_ usecase.AuthClient         = (*Client)(nil)
	_ usecase.OrchestratorClient = (*Client)(nil)
)

// New dials a downstream gRPC service.
func New(ctx context.Context, opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Address) == "" {
		return nil, fmt.Errorf("downstream address is required")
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
		return nil, fmt.Errorf("%w: %s", entity.ErrDownstream, redactError(err, opts.Address))
	}
	return &Client{conn: conn, requestTimeout: opts.RequestTimeout}, nil
}

// Close releases the downstream connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("close downstream connection: %w", err)
	}
	return nil
}

// Login forwards credentials to auth-server.
func (c *Client) Login(ctx context.Context, username string, password string) (entity.AuthResult, error) {
	fields, err := c.call(ctx, contract.AuthLoginMethod, map[string]any{
		"username": username,
		"password": password,
	}, entity.ErrAuthUnavailable)
	if err != nil {
		return entity.AuthResult{}, err
	}
	if authCallFailed(fields) {
		return entity.AuthResult{}, entity.ErrAuthRequired
	}
	return decodeAuthResult(fields), nil
}

// Refresh forwards a refresh token to auth-server.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (entity.AuthResult, error) {
	fields, err := c.call(ctx, contract.AuthRefreshMethod, map[string]any{
		"refresh_token": refreshToken,
	}, entity.ErrAuthUnavailable)
	if err != nil {
		return entity.AuthResult{}, err
	}
	if authCallFailed(fields) {
		return entity.AuthResult{}, entity.ErrAuthRequired
	}
	return decodeAuthResult(fields), nil
}

// VerifySession asks auth-server to verify a session token.
func (c *Client) VerifySession(ctx context.Context, accessToken string, resource string) (entity.Identity, error) {
	fields, err := c.call(ctx, contract.AuthVerifyMethod, map[string]any{
		"access_token": accessToken,
		"resource":     resource,
	}, entity.ErrAuthUnavailable)
	if err != nil {
		return entity.Identity{}, err
	}
	if authCallFailed(fields) {
		return entity.Identity{}, entity.ErrAuthRequired
	}
	return decodeIdentity(fields), nil
}

// Logout revokes a session in auth-server.
func (c *Client) Logout(ctx context.Context, accessToken string, refreshToken string) error {
	fields, err := c.call(ctx, contract.AuthLogoutMethod, map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	}, entity.ErrAuthUnavailable)
	if err != nil {
		return err
	}
	if authCallFailed(fields) {
		return entity.ErrAuthRequired
	}
	return nil
}

// HandleWorkflow forwards an authenticated workflow request to the orchestrator.
func (c *Client) HandleWorkflow(ctx context.Context, req entity.WorkflowRequest) (entity.Response, error) {
	fields, err := c.call(ctx, contract.OrchestratorHandleMethod, map[string]any{
		"user_id": req.UserID,
		"payload": req.Payload,
	}, entity.ErrWorkflowUnavailable)
	if err != nil {
		return entity.Response{}, err
	}
	return decodeWorkflowResponse(fields), nil
}

func (c *Client) call(ctx context.Context, method string, fields map[string]any, unavailable error) (map[string]any, error) {
	if c == nil || c.conn == nil {
		return nil, fmt.Errorf("%w: downstream client is not connected", entity.ErrDownstream)
	}
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	req, err := structpb.NewStruct(fields)
	if err != nil {
		return nil, fmt.Errorf("%w: encode downstream request: %w", entity.ErrInvalidRequest, err)
	}
	resp := &structpb.Struct{}
	if err := c.conn.Invoke(ctx, method, req, resp); err != nil {
		return nil, mapGRPCError(err, unavailable)
	}
	return resp.AsMap(), nil
}

func transportCredentials(opts Options) (credentials.TransportCredentials, error) {
	if !opts.TLS {
		return insecure.NewCredentials(), nil
	}
	if opts.CAFile != "" {
		creds, err := credentials.NewClientTLSFromFile(opts.CAFile, "")
		if err != nil {
			return nil, fmt.Errorf("load downstream TLS CA: %w", err)
		}
		return creds, nil
	}
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}), nil
}

func mapGRPCError(err error, unavailable error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled {
		return fmt.Errorf("%w: request cancelled", entity.ErrDownstream)
	}
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied:
		return fmt.Errorf("%w: downstream rejected the session", entity.ErrAuthRequired)
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%w: downstream is unreachable", unavailable)
	case codes.InvalidArgument, codes.FailedPrecondition:
		return fmt.Errorf("%w: downstream rejected the request", entity.ErrInvalidRequest)
	default:
		return fmt.Errorf("%w: downstream returned an unexpected response", entity.ErrDownstream)
	}
}

func authCallFailed(fields map[string]any) bool {
	statusValue := firstString(fields, "status", "result")
	return statusValue == "error" || statusValue == "auth_required"
}

func decodeAuthResult(fields map[string]any) entity.AuthResult {
	user := decodeUser(asMap(fields["user"]))
	if user.ID == "" {
		user.ID = firstString(fields, "user_id", "userId")
	}
	return entity.AuthResult{
		AccessToken:  firstString(fields, "access_token", "session_token"),
		RefreshToken: firstString(fields, "refresh_token"),
		ExpiresIn:    firstInt(fields, "expires_in", "expiresIn"),
		User:         user,
	}
}

func decodeIdentity(fields map[string]any) entity.Identity {
	return entity.Identity{
		UserID:      firstString(fields, "user_id", "userId", "sub"),
		Username:    firstString(fields, "username"),
		Role:        firstString(fields, "role"),
		SessionID:   firstString(fields, "session_id", "jti"),
		Allowed:     firstBool(fields, "allowed"),
		Permissions: decodeStrings(asSlice(fields["permissions"])),
	}
}

func decodeWorkflowResponse(fields map[string]any) entity.Response {
	user := decodeUser(asMap(fields["user"]))
	resp := entity.Response{
		Status:        firstString(fields, "status"),
		ErrorCode:     firstString(fields, "error_code", "code"),
		Error:         firstString(fields, "error", "error_message"),
		Message:       firstString(fields, "message", "assistant_message"),
		UserID:        firstString(fields, "user_id", "userId"),
		SeriesID:      firstString(fields, "series_id", "seriesId"),
		EpisodeNumber: int(firstInt(fields, "episode_number", "episodeNumber")),
		RunID:         firstString(fields, "run_id", "runId"),
		Tasks:         asSlice(fields["tasks"]),
		Artifacts:     asSlice(fields["artifacts"]),
		Conflicts:     asSlice(fields["conflicts"]),
		NextActions:   decodeStrings(asSlice(fields["next_actions"])),
		Raw:           fields,
	}
	if resp.UserID != "" {
		user.ID = resp.UserID
	}
	resp.User = user
	return resp
}

func decodeUser(fields map[string]any) entity.User {
	return entity.User{
		ID:          firstString(fields, "id", "user_id", "userId"),
		Username:    firstString(fields, "username", "name"),
		Role:        firstString(fields, "role"),
		DisplayName: firstString(fields, "display_name", "displayName"),
	}
}

func asMap(value any) map[string]any {
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	return nil
}

func asSlice(value any) []any {
	if typed, ok := value.([]any); ok {
		return typed
	}
	return nil
}

func decodeStrings(values []any) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if text := strings.TrimSpace(asString(value)); text != "" {
			out = append(out, text)
			continue
		}
		fields := asMap(value)
		if text := firstString(fields, "action", "description", "label", "text"); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func asString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case bool:
		return fmt.Sprint(typed)
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", typed), "0"), ".")
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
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
		value, ok := fields[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return int64(typed)
		case int:
			return int64(typed)
		case int64:
			return typed
		case string:
			var parsed int64
			if _, err := fmt.Sscan(typed, &parsed); err == nil {
				return parsed
			}
		}
	}
	return 0
}

func firstBool(fields map[string]any, keys ...string) bool {
	for _, key := range keys {
		if value, ok := fields[key].(bool); ok {
			return value
		}
	}
	return false
}

func redactError(err error, address string) string {
	return strings.ReplaceAll(err.Error(), address, "<downstream>")
}
