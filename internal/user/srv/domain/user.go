package domain

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrUserAlreadyExists = errors.New("user already exists")
)

type BaseModel struct {
	ID        int32          `gorm:"primarykey;comment:主键"`
	CreatedAt time.Time      `gorm:"column:created_at;comment:创建时间"`
	UpdatedAt time.Time      `gorm:"column:updated_at;comment:更新时间"`
	DeletedAt gorm.DeletedAt `gorm:"index;comment:删除时间"`
	IsDeleted bool           `gorm:"comment:是否删除"`
}

type User struct {
	BaseModel
	Mobile   string     `gorm:"index:idx_mobile;unique;type:varchar(11);not null;comment:手机号码"`
	Password string     `gorm:"type:varchar(100);not null;comment:密码"`
	NickName string     `gorm:"type:varchar(20);comment:昵称"`
	Birthday *time.Time `gorm:"type:datetime;comment:出生日期"`
	Gender   string     `gorm:"column:gender;default:male;type:varchar(6);comment:female表示女, male表示男"`
	Role     int8       `gorm:"column:role;default:1;comment:1表示普通用户, 2表示管理员"`
}

type UserRepo interface {
	Count(ctx context.Context) (int64, error)
	CountByMobile(ctx context.Context, mobile string) (int64, error)
	List(ctx context.Context, page, pageSize int) ([]*User, error)
	GetByMobile(ctx context.Context, mobile string) (*User, error)
	GetByID(ctx context.Context, id int32) (*User, error)
	Create(ctx context.Context, user *User) error
	Save(ctx context.Context, user *User) error
}
