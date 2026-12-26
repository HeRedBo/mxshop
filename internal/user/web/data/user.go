package data

import (
	"context"
	"errors"
	"time"

	"github.com/google/wire"
	"github.com/mojocn/base64Captcha"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/web/domain"
)

type userRPCRepo struct {
	client userv1.UserClient
}

func NewUserRepo(client userv1.UserClient) domain.UserRepo {
	return &userRPCRepo{client: client}
}

type smsCodeRepo struct {
	rdb *redis.Client
}

func NewSmsCodeRepo(rdb *redis.Client) domain.SmsCodeRepo {
	return &smsCodeRepo{rdb: rdb}
}

type captchaRepo struct {
	store base64Captcha.Store
}

func NewCaptchaRepo() domain.CaptchaRepo {
	return &captchaRepo{store: base64Captcha.DefaultMemStore}
}

var ProviderSet = wire.NewSet(NewUserRepo, NewSmsCodeRepo, NewCaptchaRepo)

func userInfoFromProto(u *userv1.UserInfoResponse) *domain.UserInfo {
	if u == nil {
		return nil
	}
	return &domain.UserInfo{
		ID:       u.Id,
		Mobile:   u.Mobile,
		NickName: u.NickName,
		Gender:   u.Gender,
		BirthDay: u.BirthDay,
		Role:     u.Role,
		Password: u.PassWord,
	}
}

func (r *userRPCRepo) CreateUser(ctx context.Context, dto domain.RegisterDTO) (*domain.UserInfo, error) {
	rsp, err := r.client.CreateUser(ctx, &userv1.CreateUserInfo{
		Mobile:   dto.Mobile,
		PassWord: dto.Password,
		NickName: dto.Mobile,
	})
	if err != nil {
		return nil, err
	}
	return userInfoFromProto(rsp), nil
}

func (r *userRPCRepo) GetByMobile(ctx context.Context, mobile string) (*domain.UserInfo, error) {
	rsp, err := r.client.GetUserByMobile(ctx, &userv1.MobileRequest{Mobile: mobile})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return userInfoFromProto(rsp), nil
}

func (r *userRPCRepo) CheckPassword(ctx context.Context, password, encryptedPassword string) (bool, error) {
	rsp, err := r.client.CheckPassWord(ctx, &userv1.PasswordCheckInfo{
		Password:          password,
		EncryptedPassword: encryptedPassword,
	})
	if err != nil {
		return false, err
	}
	return rsp.Success, nil
}

func (r *userRPCRepo) GetUserList(ctx context.Context, query domain.UserListQuery) (*domain.UserListResult, error) {
	rsp, err := r.client.GetUserList(ctx, &userv1.PageInfo{
		Pn:    uint32(query.Page),
		PSize: uint32(query.PageSize),
	})
	if err != nil {
		return nil, err
	}
	items := make([]*domain.UserInfo, 0, len(rsp.Data))
	for _, v := range rsp.Data {
		items = append(items, userInfoFromProto(v))
	}
	return &domain.UserListResult{Total: rsp.Total, Items: items}, nil
}

func (r *smsCodeRepo) Get(ctx context.Context, mobile string) (string, error) {
	value, err := r.rdb.Get(ctx, mobile).Result()
	if errors.Is(err, redis.Nil) {
		return "", domain.ErrSmsCodeInvalid
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

func (r *smsCodeRepo) Set(ctx context.Context, mobile, code string, ttl time.Duration) error {
	return r.rdb.Set(ctx, mobile, code, ttl).Err()
}

func (r *captchaRepo) Generate() (*domain.CaptchaResult, error) {
	driver := base64Captcha.NewDriverDigit(80, 240, 5, 0.7, 80)
	cp := base64Captcha.NewCaptcha(driver, r.store)
	id, b64s, answer, err := cp.Generate()
	if err != nil {
		return nil, err
	}
	return &domain.CaptchaResult{ID: id, PicPath: b64s, Answer: answer}, nil
}

func (r *captchaRepo) Verify(id, answer string) bool {
	return r.store.Verify(id, answer, false)
}
