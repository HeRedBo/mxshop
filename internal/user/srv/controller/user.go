package controller

import (
	"context"
	"errors"

	"github.com/google/wire"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/srv/domain"
	"github.com/HeRedBo/mxshop/internal/user/srv/service"
)

type UserServer struct {
	userv1.UnimplementedUserServer
	svc service.UserService
}

func NewUserServer(svc service.UserService) userv1.UserServer {
	return &UserServer{svc: svc}
}

var _ userv1.UserServer = (*UserServer)(nil)

var ProviderSet = wire.NewSet(NewUserServer)

func modelToResponse(u *domain.User) *userv1.UserInfoResponse {
	rsp := &userv1.UserInfoResponse{
		Id:       u.ID,
		PassWord: u.Password,
		Mobile:   u.Mobile,
		NickName: u.NickName,
		Gender:   u.Gender,
		Role:     int32(u.Role),
	}
	if u.Birthday != nil {
		rsp.BirthDay = uint64(u.Birthday.Unix())
	}
	return rsp
}

func toStatusError(err error, internalMsg string) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, "用户不存在")
	case errors.Is(err, domain.ErrUserAlreadyExists):
		return status.Error(codes.AlreadyExists, "用户已存在")
	default:
		return status.Error(codes.Internal, internalMsg)
	}
}

func (s *UserServer) GetUserList(ctx context.Context, req *userv1.PageInfo) (*userv1.UserListResponse, error) {
	res, err := s.svc.GetUserList(ctx, domain.PageQuery{
		Page:     int(req.Pn),
		PageSize: int(req.PSize),
	})
	if err != nil {
		return nil, toStatusError(err, "查询用户列表失败")
	}

	rsp := &userv1.UserListResponse{Total: int32(res.Total)}
	for _, u := range res.Items {
		rsp.Data = append(rsp.Data, modelToResponse(u))
	}
	return rsp, nil
}

func (s *UserServer) GetUserByMobile(ctx context.Context, req *userv1.MobileRequest) (*userv1.UserInfoResponse, error) {
	user, err := s.svc.GetUserByMobile(ctx, req.Mobile)
	if err != nil {
		return nil, toStatusError(err, "查询用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) GetUserById(ctx context.Context, req *userv1.IdRequest) (*userv1.UserInfoResponse, error) {
	user, err := s.svc.GetUserByID(ctx, req.Id)
	if err != nil {
		return nil, toStatusError(err, "查询用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) CreateUser(ctx context.Context, req *userv1.CreateUserInfo) (*userv1.UserInfoResponse, error) {
	user, err := s.svc.CreateUser(ctx, domain.CreateUserDTO{
		NickName: req.NickName,
		Password: req.PassWord,
		Mobile:   req.Mobile,
	})
	if err != nil {
		return nil, toStatusError(err, "创建用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) UpdateUser(ctx context.Context, req *userv1.UpdateUserInfo) (*emptypb.Empty, error) {
	err := s.svc.UpdateUser(ctx, domain.UpdateUserDTO{
		ID:       req.Id,
		NickName: req.NickName,
		Gender:   req.Gender,
		BirthDay: req.BirthDay,
	})
	if err != nil {
		return nil, toStatusError(err, "更新用户失败")
	}
	return &emptypb.Empty{}, nil
}

func (s *UserServer) CheckPassWord(ctx context.Context, req *userv1.PasswordCheckInfo) (*userv1.CheckResponse, error) {
	return &userv1.CheckResponse{Success: s.svc.CheckPassword(req.Password, req.EncryptedPassword)}, nil
}
