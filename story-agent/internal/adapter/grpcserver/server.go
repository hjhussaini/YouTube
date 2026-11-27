// Package grpcserver exposes story-agent over the A2A gRPC contract.
package grpcserver

import (
	"context"
	"log/slog"
	"time"

	"github.com/SaaS/YouTube/story-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/story-agent/internal/domain/usecase"
	"github.com/SaaS/YouTube/story-agent/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type agentServiceServer interface {
	HandleTask(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

// Server implements a2a.AgentService.
type Server struct {
	service usecase.Story
	logger  *slog.Logger
}

var _ agentServiceServer = (*Server)(nil)

// New creates a Server.
func New(service usecase.Story, logger *slog.Logger) *Server {
	return &Server{service: service, logger: logger}
}

// ServiceDesc describes the A2A gRPC service.
func (s *Server) ServiceDesc() grpc.ServiceDesc {
	return grpc.ServiceDesc{
		ServiceName: contract.ServiceName,
		HandlerType: (*agentServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: contract.HandleTaskRPC,
				Handler:    s.handleTask,
			},
		},
	}
}

// HandleTask processes one orchestrator task.
func (s *Server) HandleTask(ctx context.Context, req *structpb.Struct) (*structpb.Struct, error) {
	start := time.Now()
	status := entity.StatusError
	defer func() {
		if s.logger != nil {
			s.logger.Info("handle_task", "status", status, "duration_ms", time.Since(start).Milliseconds())
		}
	}()

	fields := map[string]any{}
	if req != nil {
		fields = req.AsMap()
	}
	result := s.service.Handle(ctx, entity.TaskFromFields(fields))
	status = result.Status

	wire, err := structpb.NewStruct(encodeResult(result))
	if err != nil {
		if s.logger != nil {
			s.logger.Error("encode_result", "error", err.Error())
		}
		return nil, err
	}
	return wire, nil
}

func (s *Server) handleTask(
	srv any,
	ctx context.Context,
	dec func(any) error,
	interceptor grpc.UnaryServerInterceptor,
) (any, error) {
	in := new(structpb.Struct)
	if err := dec(in); err != nil {
		return nil, err
	}
	server, ok := srv.(agentServiceServer)
	if !ok {
		return nil, grpc.ErrServerStopped
	}
	if interceptor == nil {
		return server.HandleTask(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: contract.HandleTaskMethod}
	handler := func(handlerCtx context.Context, req any) (any, error) {
		return server.HandleTask(handlerCtx, req.(*structpb.Struct))
	}
	return interceptor(ctx, in, info, handler)
}

func encodeResult(result entity.Result) map[string]any {
	fields := map[string]any{"status": result.Status}
	if result.UserID != "" {
		fields["user_id"] = result.UserID
	}
	if result.SeriesID != "" {
		fields["series_id"] = result.SeriesID
	}
	if result.EpisodeNumber > 0 {
		fields["episode_number"] = result.EpisodeNumber
	}
	if result.StoryID != "" {
		fields["story_id"] = result.StoryID
	}
	if result.StoryVersion > 0 {
		fields["story_version"] = result.StoryVersion
	}
	if result.Title != "" {
		fields["title"] = result.Title
	}
	if len(result.TitleAlternatives) > 0 {
		values := make([]any, 0, len(result.TitleAlternatives))
		for _, value := range result.TitleAlternatives {
			values = append(values, value)
		}
		fields["title_alternatives"] = values
	}
	if result.Story != "" {
		fields["story"] = result.Story
	}
	if result.Summary != "" {
		fields["summary"] = result.Summary
	}
	if len(result.CharactersUsed) > 0 {
		values := make([]any, 0, len(result.CharactersUsed))
		for _, value := range result.CharactersUsed {
			values = append(values, value)
		}
		fields["characters_used"] = values
	}
	if result.Message != "" {
		fields["message"] = result.Message
	}
	if result.Error != "" {
		fields["error"] = result.Error
	}
	return fields
}
