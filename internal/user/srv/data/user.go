package data

import (
	"context"
	"errors"

	"github.com/google/wire"
	"gorm.io/gorm"

	"github.com/HeRedBo/mxshop/internal/user/srv/domain"
)

type userRepo struct {
	db *gorm.DB
}

func NewUserRepo(db *gorm.DB) domain.UserRepo {
	return &userRepo{db: db}
}

var ProviderSet = wire.NewSet(NewUserRepo)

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

func (r *userRepo) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.Model(&domain.User{}).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (r *userRepo) CountByMobile(ctx context.Context, mobile string) (int64, error) {
	var count int64
	if err := r.db.Model(&domain.User{}).Where(&domain.User{Mobile: mobile}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *userRepo) List(ctx context.Context, page, pageSize int) ([]*domain.User, error) {
	var users []*domain.User
	if err := r.db.Scopes(paginate(page, pageSize)).Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (r *userRepo) GetByMobile(ctx context.Context, mobile string) (*domain.User, error) {
	var user domain.User
	if err := r.db.Where(&domain.User{Mobile: mobile}).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *userRepo) GetByID(ctx context.Context, id int32) (*domain.User, error) {
	var user domain.User
	if err := r.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (r *userRepo) Create(ctx context.Context, user *domain.User) error {
	return r.db.Create(user).Error
}

func (r *userRepo) Save(ctx context.Context, user *domain.User) error {
	return r.db.Save(user).Error
}
