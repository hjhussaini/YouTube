// Package grpc adapts the web adapter to the API gateway gRPC service.
package grpc

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
	"github.com/SaaS/YouTube/web/internal/domain/usecase"
	webcontract "github.com/SaaS/YouTube/web/pkg/contract"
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

// Client calls GatewayService.HandleRequest.
type Client struct {
	conn           *grpc.ClientConn
	requestTimeout time.Duration
}

var _ usecase.Gateway = (*Client)(nil)

// New dials the gateway.
func New(ctx context.Context, opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Address) == "" {
		return nil, fmt.Errorf("%w: gateway address is required", entity.ErrInvalid)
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
	conn, err := grpc.DialContext(dialCtx, opts.Address, grpc.WithTransportCredentials(creds), grpc.WithBlock(), grpc.WithReturnConnectionError())
	if err != nil {
		return nil, fmt.Errorf("%w: connect gateway: %v", entity.ErrUnavailable, err)
	}
	return &Client{conn: conn, requestTimeout: opts.RequestTimeout}, nil
}

// Close closes the connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// Handle forwards a request to the gateway.
func (c *Client) Handle(ctx context.Context, req entity.Request) (entity.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	wireReq, err := structpb.NewStruct(map[string]any{
		"client_type":   entity.ClientTypeWeb,
		"action":        req.Action,
		"session_token": req.SessionToken,
		"payload":       sanitize(req.Payload),
	})
	if err != nil {
		return entity.Response{}, fmt.Errorf("%w: encode request: %v", entity.ErrInvalid, err)
	}
	wireResp := &structpb.Struct{}
	if err := c.conn.Invoke(ctx, webcontract.HandleRequestMethod, wireReq, wireResp); err != nil {
		return entity.Response{}, mapError(err)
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
			return nil, fmt.Errorf("%w: load gateway CA: %v", entity.ErrInvalid, err)
		}
		return creds, nil
	}
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}), nil
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied:
		return fmt.Errorf("%w: gateway auth required", entity.ErrUnauthorized)
	case codes.InvalidArgument, codes.FailedPrecondition:
		return fmt.Errorf("%w: gateway rejected request", entity.ErrInvalid)
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%w: gateway unavailable", entity.ErrUnavailable)
	default:
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return fmt.Errorf("%w: gateway request timed out", entity.ErrUnavailable)
		}
		return fmt.Errorf("%w: gateway request failed", entity.ErrUnavailable)
	}
}

func decodeResponse(fields map[string]any) entity.Response {
	return entity.Response{
		Status:        firstString(fields, "status"),
		ErrorCode:     firstString(fields, "error_code", "code"),
		Error:         firstString(fields, "error", "error_message"),
		Message:       firstString(fields, "message", "assistant_message"),
		UserID:        firstString(fields, "user_id"),
		SeriesID:      firstString(fields, "series_id"),
		EpisodeNumber: firstInt(fields, "episode_number"),
		RunID:         firstString(fields, "run_id"),
		Tasks:         asSlice(fields["tasks"]),
		Artifacts:     asSlice(fields["artifacts"]),
		Conflicts:     asSlice(fields["conflicts"]),
		NextActions:   decodeStrings(asSlice(fields["next_actions"])),
		User:          decodeUser(asMap(fields["user"])),
		AccessToken:   firstString(fields, "access_token", "session_token"),
		RefreshToken:  firstString(fields, "refresh_token"),
		ExpiresIn:     firstInt64(fields, "expires_in"),
	}
}

func decodeUser(fields map[string]any) entity.User {
	return entity.User{
		ID:          firstString(fields, "id", "user_id"),
		Username:    firstString(fields, "username"),
		Role:        firstString(fields, "role"),
		DisplayName: firstString(fields, "display_name"),
	}
}

func sanitize(payload map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		switch k {
		case "access_token", "refresh_token", "session_token", "password", "user_id":
			continue
		default:
			out[k] = v
		}
	}
	return out
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asSlice(v any) []any         { s, _ := v.([]any); return s }

func decodeStrings(values []any) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func firstString(fields map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := fields[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func firstInt(fields map[string]any, keys ...string) int { return int(firstInt64(fields, keys...)) }

func firstInt64(fields map[string]any, keys ...string) int64 {
	for _, k := range keys {
		switch v := fields[k].(type) {
		case float64:
			return int64(v)
		case int64:
			return v
		case int:
			return int64(v)
		}
	}
	return 0
}
