package domain

import (
	"context"
	"errors"
	"time"
)

var (
	ErrSmsCodeInvalid      = errors.New("验证码错误")
	ErrCaptchaInvalid      = errors.New("验证码错误")
	ErrUserNotFound        = errors.New("用户不存在")
	ErrPasswordIncorrect   = errors.New("登录失败")
	ErrCheckPasswordFailed = errors.New("check password failed")
)

type RegisterDTO struct {
	Mobile   string
	Password string
	Code     string
}

type LoginDTO struct {
	Mobile    string
	Password  string
	Captcha   string
	CaptchaID string
}

type SendSmsDTO struct {
	Mobile string
	Type   string
}

type UserListQuery struct {
	Page     int
	PageSize int
	UserID   uint
}

type UserInfo struct {
	ID       int32
	Mobile   string
	NickName string
	Gender   string
	BirthDay uint64
	Role     int32
	// Password 仅用于登录时校验密码，不输出到响应。
	Password string
}

type UserListResult struct {
	Total int32
	Items []*UserInfo
}

type CaptchaResult struct {
	ID      string
	PicPath string
	Answer  string
}

type UserRepo interface {
	CreateUser(ctx context.Context, dto RegisterDTO) (*UserInfo, error)
	GetByMobile(ctx context.Context, mobile string) (*UserInfo, error)
	CheckPassword(ctx context.Context, password, encryptedPassword string) (bool, error)
	GetUserList(ctx context.Context, query UserListQuery) (*UserListResult, error)
}

type SmsCodeRepo interface {
	Get(ctx context.Context, mobile string) (string, error)
	Set(ctx context.Context, mobile, code string, ttl time.Duration) error
}

type CaptchaRepo interface {
	Generate() (*CaptchaResult, error)
	Verify(id, answer string) bool
}
