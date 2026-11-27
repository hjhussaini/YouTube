// Package grpcserver exposes character-agent over the A2A gRPC contract.
package grpcserver

import (
	"context"
	"log/slog"
	"time"

	"github.com/SaaS/YouTube/character-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/character-agent/internal/domain/usecase"
	"github.com/SaaS/YouTube/character-agent/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type agentServiceServer interface {
	HandleTask(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

// Server implements a2a.AgentService.
type Server struct {
	service usecase.Character
	logger  *slog.Logger
}

var _ agentServiceServer = (*Server)(nil)

// New creates a Server.
func New(service usecase.Character, logger *slog.Logger) *Server {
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
	if result.CharacterID != "" {
		fields["character_id"] = result.CharacterID
	}
	if result.CharacterVersion > 0 {
		fields["character_version"] = result.CharacterVersion
	}
	if result.Name != "" {
		fields["name"] = result.Name
	}
	if len(result.Profile) > 0 {
		fields["profile"] = result.Profile
	}
	if len(result.Accessories) > 0 {
		fields["accessories"] = accessoryValues(result.Accessories)
	}
	if len(result.Images) > 0 {
		fields["images"] = imageValues(result.Images)
	}
	if result.Message != "" {
		fields["message"] = result.Message
	}
	if result.Error != "" {
		fields["error"] = result.Error
	}
	return fields
}

func accessoryValues(accessories []entity.Accessory) []any {
	values := make([]any, 0, len(accessories))
	for _, accessory := range accessories {
		values = append(values, map[string]any{
			"name":         accessory.Name,
			"category":     accessory.Category,
			"description":  accessory.Description,
			"placement":    accessory.Placement,
			"is_signature": accessory.IsSignature,
		})
	}
	return values
}

func imageValues(images []entity.ReferenceImage) []any {
	values := make([]any, 0, len(images))
	for _, image := range images {
		values = append(values, map[string]any{
			"kind":        image.Kind,
			"storage_uri": image.StorageURI,
			"source":      image.Source,
			"is_primary":  image.IsPrimary,
		})
	}
	return values
}
