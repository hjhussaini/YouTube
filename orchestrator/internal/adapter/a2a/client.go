// Package a2a adapts specialized agent task dispatch to the orchestrator port.
package a2a

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

// Options configures one outbound A2A gRPC connection.
type Options struct {
	Address        string
	Method         string
	TLS            bool
	CAFile         string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
}

// Client dispatches tasks to one specialized agent.
type Client struct {
	conn           *grpc.ClientConn
	method         string
	requestTimeout time.Duration
}

var _ usecase.AgentClient = (*Client)(nil)

// New dials one specialized agent.
func New(ctx context.Context, opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Address) == "" {
		return nil, fmt.Errorf("agent address is required")
	}
	if strings.TrimSpace(opts.Method) == "" {
		return nil, fmt.Errorf("agent A2A method is required")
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
		return nil, fmt.Errorf("%w: agent connection failed", entity.ErrUnavailable)
	}
	return &Client{conn: conn, method: opts.Method, requestTimeout: opts.RequestTimeout}, nil
}

// Close releases the agent connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	if err := c.conn.Close(); err != nil {
		return fmt.Errorf("close agent connection: %w", err)
	}
	return nil
}

// Dispatch sends one task contract and validates the structured response.
func (c *Client) Dispatch(ctx context.Context, task entity.Task) (entity.AgentResult, error) {
	if c == nil || c.conn == nil {
		return entity.AgentResult{}, fmt.Errorf("%w: agent client is not connected", entity.ErrUnavailable)
	}
	fields := wireFields(task.Payload)
	fields["task"] = task.Name
	userID := strings.TrimSpace(asString(fields["user_id"]))
	if userID == "" {
		return entity.AgentResult{}, fmt.Errorf("%w: task has no verified user scope", entity.ErrInvalidRequest)
	}
	request, err := structpb.NewStruct(fields)
	if err != nil {
		return entity.AgentResult{}, fmt.Errorf("%w: encode task contract", entity.ErrInvalidRequest)
	}
	callCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	response := &structpb.Struct{}
	if err := c.conn.Invoke(callCtx, c.method, request, response); err != nil {
		return entity.AgentResult{}, mapGRPCError(err)
	}
	result := response.AsMap()
	if returned := strings.TrimSpace(asString(result["user_id"])); returned != "" && returned != userID {
		return entity.AgentResult{}, fmt.Errorf("%w: agent returned a different user scope", entity.ErrInvalidRequest)
	}
	return entity.AgentResult{Fields: result}, nil
}

// Router dispatches each task to its owning agent client.
type Router struct {
	clients map[string]usecase.AgentClient
}

var _ usecase.AgentClient = (*Router)(nil)

// NewRouter creates an agent router from verified agent clients.
func NewRouter(clients map[string]usecase.AgentClient) *Router {
	return &Router{clients: clients}
}

// NewRouterFromClients wires concrete agent clients at the composition root.
func NewRouterFromClients(clients map[string]*Client) *Router {
	wired := make(map[string]usecase.AgentClient, len(clients))
	for name, client := range clients {
		wired[name] = client
	}
	return NewRouter(wired)
}

// Dispatch routes one task to its owning agent.
func (r *Router) Dispatch(ctx context.Context, task entity.Task) (entity.AgentResult, error) {
	if r == nil {
		return entity.AgentResult{}, fmt.Errorf("%w: no agent router", entity.ErrUnavailable)
	}
	client, ok := r.clients[task.Agent]
	if !ok || client == nil {
		return entity.AgentResult{}, fmt.Errorf("%w: no client for %s", entity.ErrUnavailable, task.Agent)
	}
	return client.Dispatch(ctx, task)
}

func transportCredentials(opts Options) (credentials.TransportCredentials, error) {
	if !opts.TLS {
		return insecure.NewCredentials(), nil
	}
	if opts.CAFile != "" {
		creds, err := credentials.NewClientTLSFromFile(opts.CAFile, "")
		if err != nil {
			return nil, fmt.Errorf("load agent TLS CA: %w", err)
		}
		return creds, nil
	}
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}), nil
}

func mapGRPCError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled {
		return fmt.Errorf("%w: agent request cancelled", entity.ErrUnavailable)
	}
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%w: agent is unreachable", entity.ErrUnavailable)
	case codes.InvalidArgument, codes.FailedPrecondition, codes.PermissionDenied:
		return fmt.Errorf("%w: agent rejected the task", entity.ErrInvalidRequest)
	default:
		return fmt.Errorf("%w: agent returned an unexpected response", entity.ErrUnavailable)
	}
}

func wireFields(fields map[string]any) map[string]any {
	wire := make(map[string]any, len(fields))
	for key, value := range fields {
		wire[key] = wireValue(value)
	}
	return wire
}

func wireValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return wireFields(typed)
	case []map[string]any:
		values := make([]any, len(typed))
		for i, item := range typed {
			values[i] = wireFields(item)
		}
		return values
	case []any:
		values := make([]any, len(typed))
		for i, item := range typed {
			values[i] = wireValue(item)
		}
		return values
	case []string:
		values := make([]any, len(typed))
		for i, item := range typed {
			values[i] = item
		}
		return values
	default:
		return value
	}
}

func asString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}
