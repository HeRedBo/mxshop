package handler

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/srv/model"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type UserServer struct {
	userv1.UnimplementedUserServer
	db *gorm.DB
}

func NewUserServer(db *gorm.DB) *UserServer {
	return &UserServer{db: db}
}

var _ userv1.UserServer = (*UserServer)(nil)

func modelToResponse(u model.User) *userv1.UserInfoResponse {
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

func paginate(page, pageSize int) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if page <= 0 {
			page = 1
		}
		switch {
		case pageSize <= 0:
			pageSize = 10
		case pageSize > 100:
			pageSize = 100
		}
		return db.Offset((page - 1) * pageSize).Limit(pageSize)
	}
}

func (s *UserServer) GetUserList(ctx context.Context, req *userv1.PageInfo) (*userv1.UserListResponse, error) {
	var total int64
	if err := s.db.Model(&model.User{}).Count(&total).Error; err != nil {
		zap.L().Error("count users failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询用户列表失败")
	}

	var users []model.User
	if err := s.db.Scopes(paginate(int(req.Pn), int(req.PSize))).Find(&users).Error; err != nil {
		zap.L().Error("find users failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询用户列表失败")
	}

	rsp := &userv1.UserListResponse{Total: int32(total)}
	for _, u := range users {
		rsp.Data = append(rsp.Data, modelToResponse(u))
	}
	return rsp, nil
}

func (s *UserServer) GetUserByMobile(ctx context.Context, req *userv1.MobileRequest) (*userv1.UserInfoResponse, error) {
	var user model.User
	if err := s.db.Where(&model.User{Mobile: req.Mobile}).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "用户不存在")
		}
		zap.L().Error("get user by mobile failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) GetUserById(ctx context.Context, req *userv1.IdRequest) (*userv1.UserInfoResponse, error) {
	var user model.User
	if err := s.db.First(&user, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "用户不存在")
		}
		zap.L().Error("get user by id failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) CreateUser(ctx context.Context, req *userv1.CreateUserInfo) (*userv1.UserInfoResponse, error) {
	var count int64
	if err := s.db.Model(&model.User{}).Where(&model.User{Mobile: req.Mobile}).Count(&count).Error; err != nil {
		zap.L().Error("check user mobile failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建用户失败")
	}
	if count > 0 {
		return nil, status.Error(codes.AlreadyExists, "用户已存在")
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.PassWord), bcrypt.DefaultCost)
	if err != nil {
		zap.L().Error("hash password failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建用户失败")
	}

	user := model.User{
		Mobile:   req.Mobile,
		Password: string(hashed),
		NickName: req.NickName,
	}
	if err := s.db.Create(&user).Error; err != nil {
		zap.L().Error("create user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建用户失败")
	}
	return modelToResponse(user), nil
}

func (s *UserServer) UpdateUser(ctx context.Context, req *userv1.UpdateUserInfo) (*emptypb.Empty, error) {
	var user model.User
	if err := s.db.First(&user, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "用户不存在")
		}
		zap.L().Error("get user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新用户失败")
	}

	user.NickName = req.NickName
	user.Gender = req.Gender
	if req.BirthDay > 0 {
		birthday := time.Unix(int64(req.BirthDay), 0)
		user.Birthday = &birthday
	}

	if err := s.db.Save(&user).Error; err != nil {
		zap.L().Error("update user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新用户失败")
	}
	return &emptypb.Empty{}, nil
}

func (s *UserServer) CheckPassWord(ctx context.Context, req *userv1.PasswordCheckInfo) (*userv1.CheckResponse, error) {
	success := bcrypt.CompareHashAndPassword([]byte(req.EncryptedPassword), []byte(req.Password)) == nil
	return &userv1.CheckResponse{Success: success}, nil
}
