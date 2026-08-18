// grpc.go — the gRPC server adapter for the user service. A thin translation
// layer: it implements the generated UserService server interface and delegates
// to the transport-agnostic domain Service, so the same business logic backs
// both the gRPC surface (service-to-service) and the REST surface (browser).
package users

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "platform/clients/user/v1"
)

// UserServer adapts Service to the gRPC UserService.
type UserServer struct {
	userv1.UnimplementedUserServiceServer
	svc *Service
}

// NewUserServer builds the gRPC adapter over the user domain service.
func NewUserServer(svc *Service) *UserServer { return &UserServer{svc: svc} }

func (s *UserServer) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	u, err := s.svc.GetByID(ctx, req.GetId())
	if err != nil || u == nil {
		return nil, status.Errorf(codes.NotFound, "user %q not found", req.GetId())
	}
	return &userv1.GetUserResponse{User: toProtoUser(u)}, nil
}

func (s *UserServer) GetUserByUsername(ctx context.Context, req *userv1.GetUserByUsernameRequest) (*userv1.GetUserByUsernameResponse, error) {
	u, err := s.svc.GetByUsername(ctx, req.GetUsername())
	if err != nil || u == nil {
		return nil, status.Errorf(codes.NotFound, "user %q not found", req.GetUsername())
	}
	return &userv1.GetUserByUsernameResponse{User: toProtoUser(u)}, nil
}

func toProtoUser(u *User) *userv1.User {
	return &userv1.User{
		Id:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Roles:       u.Roles,
		Permissions: u.Permissions,
		TenantId:    u.TenantID,
	}
}
