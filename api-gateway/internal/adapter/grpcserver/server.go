// Package grpcserver exposes the client-facing GatewayService over gRPC.
package grpcserver

import (
	"context"
	"log/slog"
	"time"

	"github.com/SaaS/YouTube/api-gateway/internal/domain/entity"
	"github.com/SaaS/YouTube/api-gateway/internal/domain/usecase"
	"github.com/SaaS/YouTube/api-gateway/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type gatewayServiceServer interface {
	HandleRequest(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

// Server implements GatewayService.
type Server struct {
	router usecase.Router
	logger *slog.Logger
}

var _ gatewayServiceServer = (*Server)(nil)

// New creates a Server.
func New(router usecase.Router, logger *slog.Logger) *Server {
	return &Server{router: router, logger: logger}
}

// ServiceDesc describes the GatewayService gRPC service.
func (s *Server) ServiceDesc() grpc.ServiceDesc {
	return grpc.ServiceDesc{
		ServiceName: contract.GatewayServiceName,
		HandlerType: (*gatewayServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "HandleRequest",
				Handler:    s.handleRequest,
			},
		},
	}
}

// HandleRequest routes one structured client request.
func (s *Server) HandleRequest(ctx context.Context, req *structpb.Struct) (*structpb.Struct, error) {
	start := time.Now()
	fields := req.AsMap()
	requestAction := firstString(fields, "action")
	responseStatus := entity.StatusError
	defer func() {
		s.logger.Info("handle_request",
			"action", requestAction,
			"status", responseStatus,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}()

	domainReq := decodeRequest(fields)
	resp, err := s.router.Handle(ctx, domainReq)
	if err != nil {
		resp = entity.ErrorResponse("internal_error", "The request could not be processed.")
	}
	responseStatus = resp.Status

	wire, err := structpb.NewStruct(encodeResponse(resp))
	if err != nil {
		s.logger.Error("encode_response", "error", err.Error())
		return nil, err
	}
	return wire, nil
}

func (s *Server) handleRequest(
	srv any,
	ctx context.Context,
	dec func(any) error,
	interceptor grpc.UnaryServerInterceptor,
) (any, error) {
	in := new(structpb.Struct)
	if err := dec(in); err != nil {
		return nil, err
	}
	server, ok := srv.(gatewayServiceServer)
	if !ok {
		return nil, grpc.ErrServerStopped
	}
	if interceptor == nil {
		return server.HandleRequest(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: contract.HandleRequestMethod}
	handler := func(handlerCtx context.Context, req any) (any, error) {
		return server.HandleRequest(handlerCtx, req.(*structpb.Struct))
	}
	return interceptor(ctx, in, info, handler)
}

func decodeRequest(fields map[string]any) entity.Request {
	payload, ok := fields["payload"].(map[string]any)
	if !ok {
		payload = map[string]any{}
	}
	return entity.Request{
		ClientType:   firstString(fields, "client_type"),
		Action:       firstString(fields, "action"),
		SessionToken: firstString(fields, "session_token"),
		Payload:      payload,
	}
}

func encodeResponse(resp entity.Response) map[string]any {
	fields := map[string]any{"status": resp.Status}
	if resp.ErrorCode != "" {
		fields["error_code"] = resp.ErrorCode
	}
	if resp.Error != "" {
		fields["error"] = resp.Error
	}
	if resp.Message != "" {
		fields["message"] = resp.Message
	}
	if resp.AccessToken != "" {
		fields["access_token"] = resp.AccessToken
	}
	if resp.RefreshToken != "" {
		fields["refresh_token"] = resp.RefreshToken
	}
	if resp.ExpiresIn > 0 {
		fields["expires_in"] = resp.ExpiresIn
	}
	if resp.UserID != "" {
		fields["user_id"] = resp.UserID
	}
	if resp.User.ID != "" || resp.User.Username != "" {
		fields["user"] = map[string]any{
			"id":           resp.User.ID,
			"username":     resp.User.Username,
			"role":         resp.User.Role,
			"display_name": resp.User.DisplayName,
		}
	}
	if resp.SeriesID != "" {
		fields["series_id"] = resp.SeriesID
	}
	if resp.EpisodeNumber > 0 {
		fields["episode_number"] = resp.EpisodeNumber
	}
	if resp.RunID != "" {
		fields["run_id"] = resp.RunID
	}
	if len(resp.Tasks) > 0 {
		fields["tasks"] = resp.Tasks
	}
	if len(resp.Artifacts) > 0 {
		fields["artifacts"] = resp.Artifacts
	}
	if len(resp.Conflicts) > 0 {
		fields["conflicts"] = resp.Conflicts
	}
	if len(resp.NextActions) > 0 {
		values := make([]any, len(resp.NextActions))
		for i, action := range resp.NextActions {
			values[i] = action
		}
		fields["next_actions"] = values
	}
	return fields
}

func firstString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}
