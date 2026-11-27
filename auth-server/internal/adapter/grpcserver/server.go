package grpcserver

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
	"github.com/SaaS/YouTube/auth-server/pkg/contract"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type Service interface {
	Login(ctx context.Context, username string, password string, clientIP string) (entity.AuthResult, error)
	Refresh(ctx context.Context, refreshToken string) (entity.AuthResult, error)
	VerifySession(ctx context.Context, accessToken string, resource string) (entity.Identity, error)
	Logout(ctx context.Context, accessToken string, refreshToken string) (bool, error)
	CreateUser(ctx context.Context, accessToken string, input entity.UserInput) (entity.User, error)
	UpdateUser(ctx context.Context, accessToken string, userID string, update entity.UserUpdate) (entity.User, error)
	DeleteUser(ctx context.Context, accessToken string, userID string) error
	SetRole(ctx context.Context, accessToken string, userID string, role string) (entity.User, error)
	SetPermissions(ctx context.Context, accessToken string, userID string, permissions []entity.Permission) error
	ListUsers(ctx context.Context, accessToken string, limit int, offset int) ([]entity.User, error)
	GetUser(ctx context.Context, accessToken string, userID string) (entity.User, error)
}

type handlerFunc func(context.Context, Service, map[string]any) (map[string]any, error)

func newHandler(fullMethod string, fn handlerFunc) func(any, context.Context, func(any) error, grpc.UnaryServerInterceptor) (any, error) {
	return func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
		service, ok := srv.(Service)
		if !ok {
			return nil, status.Error(codes.Internal, "invalid service")
		}
		request := &structpb.Struct{}
		if err := dec(request); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid request")
		}
		base := func(inner context.Context, raw any) (any, error) {
			message, ok := raw.(*structpb.Struct)
			if !ok {
				return nil, status.Error(codes.InvalidArgument, "invalid request")
			}
			result, err := fn(inner, service, message.AsMap())
			if err != nil {
				return nil, err
			}
			return structpb.NewStruct(result)
		}
		if interceptor == nil {
			return base(ctx, request)
		}
		return interceptor(ctx, request, &grpc.UnaryServerInfo{Server: srv, FullMethod: fullMethod}, base)
	}
}

var authServiceDesc = grpc.ServiceDesc{
	ServiceName: contract.AuthServiceName,
	HandlerType: (*Service)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "Login", Handler: newHandler("/"+contract.AuthServiceName+"/Login", login)},
		{MethodName: "Refresh", Handler: newHandler("/"+contract.AuthServiceName+"/Refresh", refresh)},
		{MethodName: "VerifySession", Handler: newHandler("/"+contract.AuthServiceName+"/VerifySession", verifySession)},
		{MethodName: "Logout", Handler: newHandler("/"+contract.AuthServiceName+"/Logout", logout)},
	},
}

var adminServiceDesc = grpc.ServiceDesc{
	ServiceName: contract.AdminServiceName,
	HandlerType: (*Service)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "CreateUser", Handler: newHandler("/"+contract.AdminServiceName+"/CreateUser", createUser)},
		{MethodName: "UpdateUser", Handler: newHandler("/"+contract.AdminServiceName+"/UpdateUser", updateUser)},
		{MethodName: "DeleteUser", Handler: newHandler("/"+contract.AdminServiceName+"/DeleteUser", deleteUser)},
		{MethodName: "SetRole", Handler: newHandler("/"+contract.AdminServiceName+"/SetRole", setRole)},
		{MethodName: "SetPermissions", Handler: newHandler("/"+contract.AdminServiceName+"/SetPermissions", setPermissions)},
		{MethodName: "ListUsers", Handler: newHandler("/"+contract.AdminServiceName+"/ListUsers", listUsers)},
		{MethodName: "GetUser", Handler: newHandler("/"+contract.AdminServiceName+"/GetUser", getUser)},
	},
}

func Register(server *grpc.Server, service Service) {
	server.RegisterService(&authServiceDesc, service)
	server.RegisterService(&adminServiceDesc, service)
}

func login(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	result, err := service.Login(ctx, text(fields, "username"), text(fields, "password"), clientIP(ctx, fields))
	if err != nil {
		return failure(err), nil
	}
	return ok(authResult(result)), nil
}

func refresh(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	result, err := service.Refresh(ctx, text(fields, "refresh_token"))
	if err != nil {
		return failure(err), nil
	}
	return ok(authResult(result)), nil
}

func verifySession(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	identity, err := service.VerifySession(ctx, text(fields, "access_token"), text(fields, "resource"))
	if err != nil {
		return authRequired(err), nil
	}
	permissions := make([]any, 0, len(identity.Permissions))
	for _, permission := range identity.Permissions {
		permissions = append(permissions, permission)
	}
	return ok(map[string]any{
		"user_id":     identity.UserID,
		"username":    identity.Username,
		"role":        identity.Role,
		"session_id":  identity.SessionID,
		"allowed":     identity.Allowed,
		"permissions": permissions,
	}), nil
}

func logout(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	revoked, err := service.Logout(ctx, text(fields, "access_token"), text(fields, "refresh_token"))
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"revoked": revoked}), nil
}

func createUser(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	input := entity.UserInput{
		Username:    text(fields, "username"),
		Password:    text(fields, "password"),
		Email:       text(fields, "email"),
		DisplayName: text(fields, "display_name"),
		Role:        text(fields, "role"),
		Permissions: parsePermissions(fields["permissions"]),
	}
	user, err := service.CreateUser(ctx, text(fields, "access_token"), input)
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"user": userMap(user)}), nil
}

func updateUser(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	update := entity.UserUpdate{
		Email:       text(fields, "email"),
		DisplayName: text(fields, "display_name"),
		Password:    text(fields, "password"),
		Status:      text(fields, "status"),
	}
	user, err := service.UpdateUser(ctx, text(fields, "access_token"), text(fields, "user_id"), update)
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"user": userMap(user)}), nil
}

func deleteUser(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	if err := service.DeleteUser(ctx, text(fields, "access_token"), text(fields, "user_id")); err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"deleted": true}), nil
}

func setRole(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	user, err := service.SetRole(ctx, text(fields, "access_token"), text(fields, "user_id"), text(fields, "role"))
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"user": userMap(user)}), nil
}

func setPermissions(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	err := service.SetPermissions(ctx, text(fields, "access_token"), text(fields, "user_id"), parsePermissions(fields["permissions"]))
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"permissions_changed": true}), nil
}

func listUsers(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	users, err := service.ListUsers(ctx, text(fields, "access_token"), integer(fields, "limit", 100), integer(fields, "offset", 0))
	if err != nil {
		return failure(err), nil
	}
	items := make([]any, 0, len(users))
	for _, user := range users {
		items = append(items, userMap(user))
	}
	return ok(map[string]any{"users": items}), nil
}

func getUser(ctx context.Context, service Service, fields map[string]any) (map[string]any, error) {
	user, err := service.GetUser(ctx, text(fields, "access_token"), text(fields, "user_id"))
	if err != nil {
		return failure(err), nil
	}
	return ok(map[string]any{"user": userMap(user)}), nil
}

func authResult(result entity.AuthResult) map[string]any {
	return map[string]any{
		"access_token":  result.AccessToken,
		"refresh_token": result.RefreshToken,
		"expires_in":    result.ExpiresIn,
		"user":          userMap(result.User),
	}
}

func userMap(user entity.User) map[string]any {
	return map[string]any{
		"id":           user.ID,
		"user_id":      user.ID,
		"username":     user.Username,
		"role":         user.Role,
		"status":       user.Status,
		"email":        user.Email,
		"display_name": user.DisplayName,
	}
}

func ok(fields map[string]any) map[string]any {
	fields["status"] = "completed"
	fields["result"] = "ok"
	return fields
}

func failure(err error) map[string]any {
	return map[string]any{
		"status":  "error",
		"result":  "error",
		"code":    entity.Code(err),
		"message": entity.Message(err),
	}
}

func authRequired(err error) map[string]any {
	result := failure(err)
	result["status"] = "auth_required"
	return result
}

func parsePermissions(value any) []entity.Permission {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]entity.Permission, 0, len(items))
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			resource := strings.TrimSpace(typed)
			if resource != "" {
				result = append(result, entity.Permission{Resource: resource, Allowed: true})
			}
		case map[string]any:
			resource := text(typed, "resource")
			if resource == "" {
				continue
			}
			allowed := true
			if raw, exists := typed["allowed"]; exists {
				if value, ok := raw.(bool); ok {
					allowed = value
				}
			}
			result = append(result, entity.Permission{Resource: resource, Allowed: allowed})
		}
	}
	return result
}

func clientIP(ctx context.Context, fields map[string]any) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		for _, key := range []string{"x-client-ip", "x-forwarded-for"} {
			if values := md.Get(key); len(values) > 0 {
				return strings.TrimSpace(strings.Split(values[0], ",")[0])
			}
		}
	}
	if value := text(fields, "client_ip"); value != "" {
		return value
	}
	if remote, ok := peer.FromContext(ctx); ok && remote.Addr != nil {
		host, _, err := net.SplitHostPort(remote.Addr.String())
		if err == nil {
			return host
		}
		return remote.Addr.String()
	}
	return ""
}

func text(fields map[string]any, key string) string {
	value, ok := fields[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	return fmt.Sprint(value)
}

func integer(fields map[string]any, key string, fallback int) int {
	switch value := fields[key].(type) {
	case int:
		return value
	case int32:
		return int(value)
	case int64:
		return int(value)
	case float64:
		return int(value)
	case string:
		var parsed int
		if _, err := fmt.Sscan(value, &parsed); err == nil {
			return parsed
		}
	}
	return fallback
}
