// Package grpcserver exposes the orchestrator WorkflowService over gRPC.
package grpcserver

import (
	"context"
	"log/slog"
	"time"

	"github.com/SaaS/YouTube/orchestrator/internal/domain/entity"
	"github.com/SaaS/YouTube/orchestrator/internal/domain/usecase"
	"github.com/SaaS/YouTube/orchestrator/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type workflowServiceServer interface {
	HandleRequest(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

// Server implements WorkflowService.
type Server struct {
	workflow usecase.Workflow
	logger   *slog.Logger
}

var _ workflowServiceServer = (*Server)(nil)

// New creates a Server.
func New(workflow usecase.Workflow, logger *slog.Logger) *Server {
	return &Server{workflow: workflow, logger: logger}
}

// ServiceDesc describes the WorkflowService gRPC service.
func (s *Server) ServiceDesc() grpc.ServiceDesc {
	return grpc.ServiceDesc{
		ServiceName: contract.WorkflowServiceName,
		HandlerType: (*workflowServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: contract.HandleRequestRPC,
				Handler:    s.handleRequest,
			},
		},
	}
}

// HandleRequest processes one gateway-authenticated workflow request.
func (s *Server) HandleRequest(ctx context.Context, req *structpb.Struct) (*structpb.Struct, error) {
	start := time.Now()
	status := entity.StatusError
	defer func() {
		if s.logger != nil {
			s.logger.Info("handle_request", "status", status, "duration_ms", time.Since(start).Milliseconds())
		}
	}()

	fields := req.AsMap()
	payload, ok := fields["payload"].(map[string]any)
	if !ok {
		payload = map[string]any{}
	}
	resp, err := s.workflow.Handle(ctx, entity.Request{
		UserID:  firstString(fields, "user_id", "userId"),
		Payload: payload,
	})
	if err != nil {
		resp = entity.ErrorResponse("", "internal_error", "The request could not be processed.")
	}
	status = resp.Status

	wire, err := structpb.NewStruct(encodeResponse(resp))
	if err != nil {
		if s.logger != nil {
			s.logger.Error("encode_response", "error", err.Error())
		}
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
	server, ok := srv.(workflowServiceServer)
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
	if resp.UserID != "" {
		fields["user_id"] = resp.UserID
	}
	if resp.SeriesID != "" {
		fields["series_id"] = resp.SeriesID
	}
	if resp.RunID != "" {
		fields["run_id"] = resp.RunID
	}
	if resp.EpisodeNumber > 0 {
		fields["episode_number"] = resp.EpisodeNumber
	}
	if resp.TargetType != "" {
		fields["target_type"] = resp.TargetType
	}
	if resp.TargetID != "" {
		fields["target_id"] = resp.TargetID
	}
	if len(resp.Tasks) > 0 {
		fields["tasks"] = mapValues(resp.Tasks)
	}
	if len(resp.Artifacts) > 0 {
		fields["artifacts"] = mapValues(resp.Artifacts)
	}
	if len(resp.Conflicts) > 0 {
		fields["conflicts"] = mapValues(resp.Conflicts)
	}
	if len(resp.NextActions) > 0 {
		actions := make([]any, len(resp.NextActions))
		for i, action := range resp.NextActions {
			actions[i] = action
		}
		fields["next_actions"] = actions
	}
	return fields
}

func mapValues(values []map[string]any) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func firstString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}
