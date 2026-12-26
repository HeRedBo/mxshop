package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/google/wire"
	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/internal/user/web/domain"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

const smsCodeTTL = 5 * time.Minute

type UserService interface {
	GetCaptcha(ctx context.Context) (*domain.CaptchaResult, error)
	SendSms(ctx context.Context, dto domain.SendSmsDTO) error
	Register(ctx context.Context, dto domain.RegisterDTO) (*domain.UserInfo, error)
	PassWordLogin(ctx context.Context, dto domain.LoginDTO) (*domain.UserInfo, error)
	GetUserList(ctx context.Context, query domain.UserListQuery) (*domain.UserListResult, error)
}

type userService struct {
	userRepo    domain.UserRepo
	smsRepo     domain.SmsCodeRepo
	captchaRepo domain.CaptchaRepo
}

func NewUserService(userRepo domain.UserRepo, smsRepo domain.SmsCodeRepo, captchaRepo domain.CaptchaRepo) UserService {
	return &userService{userRepo: userRepo, smsRepo: smsRepo, captchaRepo: captchaRepo}
}

var ProviderSet = wire.NewSet(NewUserService)

func (s *userService) GetCaptcha(ctx context.Context) (*domain.CaptchaResult, error) {
	result, err := s.captchaRepo.Generate()
	if err != nil {
		zap.L().Error("generate captcha failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	zap.L().Debug("captcha generated", zap.String("id", result.ID), zap.String("answer", result.Answer), tracing.WithTraceID(ctx))
	return result, nil
}

func (s *userService) SendSms(ctx context.Context, dto domain.SendSmsDTO) error {
	code := make([]byte, 6)
	for i := range code {
		code[i] = byte('0' + rand.IntN(10))
	}

	if err := s.smsRepo.Set(ctx, dto.Mobile, string(code), smsCodeTTL); err != nil {
		zap.L().Error("save sms code failed", zap.String("mobile", dto.Mobile), zap.Error(err), tracing.WithTraceID(ctx))
		return err
	}

	zap.L().Info("mock sms code", zap.String("mobile", dto.Mobile), zap.String("code", string(code)), tracing.WithTraceID(ctx))
	return nil
}

func (s *userService) Register(ctx context.Context, dto domain.RegisterDTO) (*domain.UserInfo, error) {
	value, err := s.smsRepo.Get(ctx, dto.Mobile)
	if err != nil {
		if errors.Is(err, domain.ErrSmsCodeInvalid) {
			return nil, domain.ErrSmsCodeInvalid
		}
		zap.L().Error("get sms code failed", zap.String("mobile", dto.Mobile), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	if value != dto.Code {
		return nil, domain.ErrSmsCodeInvalid
	}

	user, err := s.userRepo.CreateUser(ctx, dto)
	if err != nil {
		zap.L().Error("create user failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	return user, nil
}

func (s *userService) PassWordLogin(ctx context.Context, dto domain.LoginDTO) (*domain.UserInfo, error) {
	if !s.captchaRepo.Verify(dto.CaptchaID, dto.Captcha) {
		return nil, domain.ErrCaptchaInvalid
	}

	user, err := s.userRepo.GetByMobile(ctx, dto.Mobile)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, err
		}
		zap.L().Error("get user by mobile failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}

	ok, err := s.userRepo.CheckPassword(ctx, dto.Password, user.Password)
	if err != nil {
		zap.L().Error("check password failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, fmt.Errorf("%w: %w", domain.ErrCheckPasswordFailed, err)
	}
	if !ok {
		return nil, domain.ErrPasswordIncorrect
	}
	return user, nil
}

func (s *userService) GetUserList(ctx context.Context, query domain.UserListQuery) (*domain.UserListResult, error) {
	if query.UserID > 0 {
		zap.L().Info("get user list", zap.Uint("user_id", query.UserID), tracing.WithTraceID(ctx))
	}

	result, err := s.userRepo.GetUserList(ctx, query)
	if err != nil {
		zap.L().Error("get user list failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, err
	}
	return result, nil
}
