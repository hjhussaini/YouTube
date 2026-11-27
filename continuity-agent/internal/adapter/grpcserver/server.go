// Package grpcserver exposes continuity-agent over the A2A gRPC contract.
package grpcserver

import (
	"context"
	"log/slog"
	"time"

	"github.com/SaaS/YouTube/continuity-agent/internal/domain/entity"
	"github.com/SaaS/YouTube/continuity-agent/internal/domain/usecase"
	"github.com/SaaS/YouTube/continuity-agent/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
)

type agentServiceServer interface {
	HandleTask(context.Context, *structpb.Struct) (*structpb.Struct, error)
}

type Server struct {
	service usecase.Continuity
	logger  *slog.Logger
}

var _ agentServiceServer = (*Server)(nil)

func New(service usecase.Continuity, logger *slog.Logger) *Server {
	return &Server{service: service, logger: logger}
}

func (s *Server) ServiceDesc() grpc.ServiceDesc {
	return grpc.ServiceDesc{
		ServiceName: contract.ServiceName,
		HandlerType: (*agentServiceServer)(nil),
		Methods:     []grpc.MethodDesc{{MethodName: contract.HandleTaskRPC, Handler: s.handleTask}},
	}
}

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

func (s *Server) handleTask(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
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
	if result.Task != "" {
		fields["task"] = result.Task
	}
	if result.CheckID != "" {
		fields["check_id"] = result.CheckID
	}
	if result.Result != "" {
		fields["result"] = result.Result
	}
	if len(result.Conflicts) > 0 {
		values := make([]any, 0, len(result.Conflicts))
		for _, c := range result.Conflicts {
			item := map[string]any{
				"conflict_id": c.ConflictID, "description": c.Description,
				"severity": c.Severity, "suggested_resolution": c.SuggestedResolution,
				"owning_agent": c.OwningAgent,
			}
			if c.CanonFactID != "" {
				item["canon_fact_id"] = c.CanonFactID
			}
			if c.Status != "" {
				item["status"] = c.Status
			}
			values = append(values, item)
		}
		fields["conflicts"] = values
	}
	if len(result.CanonUpdates) > 0 {
		values := make([]any, 0, len(result.CanonUpdates))
		for _, u := range result.CanonUpdates {
			item := map[string]any{"status": u.Status}
			if u.CanonFactID != "" {
				item["canon_fact_id"] = u.CanonFactID
			}
			if u.Category != "" {
				item["category"] = u.Category
			}
			if u.Subject != "" {
				item["subject"] = u.Subject
			}
			if u.Fact != "" {
				item["fact"] = u.Fact
			}
			if u.Source != "" {
				item["source"] = u.Source
			}
			values = append(values, item)
		}
		fields["canon_updates"] = values
	}
	if len(result.Context) > 0 {
		fields["context"] = result.Context
	}
	if result.Message != "" {
		fields["message"] = result.Message
	}
	if result.Error != "" {
		fields["error"] = result.Error
	}
	return fields
}
