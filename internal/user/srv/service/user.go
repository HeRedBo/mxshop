package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/wire"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/HeRedBo/mxshop/internal/user/srv/domain"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type UserService interface {
	GetUserList(ctx context.Context, query domain.PageQuery) (*domain.UserListDTO, error)
	GetUserByMobile(ctx context.Context, mobile string) (*domain.User, error)
	GetUserByID(ctx context.Context, id int32) (*domain.User, error)
	CreateUser(ctx context.Context, dto domain.CreateUserDTO) (*domain.User, error)
	UpdateUser(ctx context.Context, dto domain.UpdateUserDTO) error
	CheckPassword(password, encryptedPassword string) bool
}

type userService struct {
	repo domain.UserRepo
}

func NewUserService(repo domain.UserRepo) UserService {
	return &userService{repo: repo}
}

var ProviderSet = wire.NewSet(NewUserService)

func (s *userService) GetUserList(ctx context.Context, query domain.PageQuery) (*domain.UserListDTO, error) {
	total, err := s.repo.Count(ctx)
	if err != nil {
		zap.L().Error("count users failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}

	users, err := s.repo.List(ctx, query.Page, query.PageSize)
	if err != nil {
		zap.L().Error("find users failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}

	return &domain.UserListDTO{Total: total, Items: users}, nil
}

func (s *userService) GetUserByMobile(ctx context.Context, mobile string) (*domain.User, error) {
	user, err := s.repo.GetByMobile(ctx, mobile)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, err
		}
		zap.L().Error("get user by mobile failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	return user, nil
}

func (s *userService) GetUserByID(ctx context.Context, id int32) (*domain.User, error) {
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, err
		}
		zap.L().Error("get user by id failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	return user, nil
}

func (s *userService) CreateUser(ctx context.Context, dto domain.CreateUserDTO) (*domain.User, error) {
	count, err := s.repo.CountByMobile(ctx, dto.Mobile)
	if err != nil {
		zap.L().Error("check user mobile failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	if count > 0 {
		return nil, domain.ErrUserAlreadyExists
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		zap.L().Error("hash password failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}

	user := &domain.User{
		Mobile:   dto.Mobile,
		Password: string(hashed),
		NickName: dto.NickName,
	}
	if err := s.repo.Create(ctx, user); err != nil {
		zap.L().Error("create user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	return user, nil
}

func (s *userService) UpdateUser(ctx context.Context, dto domain.UpdateUserDTO) error {
	user, err := s.repo.GetByID(ctx, dto.ID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return err
		}
		zap.L().Error("get user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return err
	}

	user.NickName = dto.NickName
	user.Gender = dto.Gender
	if dto.BirthDay > 0 {
		birthday := time.Unix(int64(dto.BirthDay), 0)
		user.Birthday = &birthday
	}

	if err := s.repo.Save(ctx, user); err != nil {
		zap.L().Error("update user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return err
	}
	return nil
}

func (s *userService) CheckPassword(password, encryptedPassword string) bool {
	return bcrypt.CompareHashAndPassword([]byte(encryptedPassword), []byte(password)) == nil
}
