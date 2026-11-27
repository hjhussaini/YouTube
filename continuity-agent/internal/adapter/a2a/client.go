// Package a2a adapts agent consultations to the A2A gRPC protocol.
package a2a

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/continuity-agent/internal/domain/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/structpb"
)

type Options struct {
	Address        string
	Method         string
	TLS            bool
	CAFile         string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
}

type Client struct {
	address        string
	method         string
	creds          credentials.TransportCredentials
	connectTimeout time.Duration
	requestTimeout time.Duration
}

func New(opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Address) == "" {
		return nil, fmt.Errorf("agent address is required")
	}
	method := strings.TrimSpace(opts.Method)
	if method == "" {
		return nil, fmt.Errorf("agent A2A method is required")
	}
	creds, err := transportCredentials(opts)
	if err != nil {
		return nil, err
	}
	connectTimeout := opts.ConnectTimeout
	if connectTimeout <= 0 {
		connectTimeout = 5 * time.Second
	}
	requestTimeout := opts.RequestTimeout
	if requestTimeout <= 0 {
		requestTimeout = 30 * time.Second
	}
	return &Client{address: opts.Address, method: method, creds: creds, connectTimeout: connectTimeout, requestTimeout: requestTimeout}, nil
}

func (c *Client) Consult(ctx context.Context, userID, agent, task string, fields map[string]any) (map[string]any, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: no agent client", entity.ErrUnavailable)
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("%w: missing verified user scope", entity.ErrInvalidRequest)
	}
	args := make(map[string]any, len(fields)+2)
	for key, value := range fields {
		if value != nil {
			args[key] = value
		}
	}
	args["user_id"] = userID
	args["task"] = task
	request, err := structpb.NewStruct(args)
	if err != nil {
		return nil, fmt.Errorf("%w: encode %s consultation: %v", entity.ErrInvalidRequest, agent, err)
	}
	dialCtx, cancel := context.WithTimeout(ctx, c.connectTimeout)
	defer cancel()
	conn, err := grpc.DialContext(dialCtx, c.address, grpc.WithTransportCredentials(c.creds))
	if err != nil {
		return nil, fmt.Errorf("%w: dial %s: %v", entity.ErrUnavailable, agent, err)
	}
	defer conn.Close()
	callCtx, callCancel := context.WithTimeout(ctx, c.requestTimeout)
	defer callCancel()
	response := &structpb.Struct{}
	if err := conn.Invoke(callCtx, c.method, request, response); err != nil {
		return nil, fmt.Errorf("%w: %s consultation: %v", entity.ErrUnavailable, agent, err)
	}
	return response.AsMap(), nil
}

type Router struct{ clients map[string]*Client }

var _ usecase.Consultant = (*Router)(nil)

func NewRouterFromClients(clients map[string]*Client) *Router { return &Router{clients: clients} }

func (r *Router) Consult(ctx context.Context, userID, agent, task string, fields map[string]any) (map[string]any, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: no agent router", entity.ErrUnavailable)
	}
	client, ok := r.clients[agent]
	if !ok || client == nil {
		return nil, fmt.Errorf("%w: no client for %s", entity.ErrUnavailable, agent)
	}
	return client.Consult(ctx, userID, agent, task, fields)
}

func transportCredentials(opts Options) (credentials.TransportCredentials, error) {
	if !opts.TLS {
		return insecure.NewCredentials(), nil
	}
	if strings.TrimSpace(opts.CAFile) != "" {
		creds, err := credentials.NewClientTLSFromFile(opts.CAFile, "")
		if err != nil {
			return nil, fmt.Errorf("load agent TLS CA: %w", err)
		}
		return creds, nil
	}
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}), nil
}
