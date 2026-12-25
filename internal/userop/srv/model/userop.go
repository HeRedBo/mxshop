package model

import (
	"time"

	"gorm.io/gorm"
)

type BaseModel struct {
	ID        int32          `gorm:"primarykey;comment:主键"`
	CreatedAt time.Time      `gorm:"column:created_at;comment:创建时间"`
	UpdatedAt time.Time      `gorm:"column:updated_at;comment:更新时间"`
	DeletedAt gorm.DeletedAt `gorm:"index;comment:删除时间"`
	IsDeleted bool           `gorm:"comment:是否删除"`
}

// UserFav 用户收藏表
type UserFav struct {
	BaseModel
	User  int32 `gorm:"column:user;uniqueIndex:idx_user_goods;not null;comment:用户id"`
	Goods int32 `gorm:"column:goods;uniqueIndex:idx_user_goods;not null;comment:商品id"`
}

func (UserFav) TableName() string {
	return "userfav"
}

// Address 收货地址表
type Address struct {
	BaseModel
	User         int32  `gorm:"column:user;index;not null;comment:用户id"`
	Province     string `gorm:"column:province;type:varchar(10);comment:省份"`
	City         string `gorm:"column:city;type:varchar(10);comment:城市"`
	District     string `gorm:"column:district;type:varchar(20);comment:区县"`
	Address      string `gorm:"column:address;type:varchar(100);comment:详细地址"`
	SignerName   string `gorm:"column:signer_name;type:varchar(20);comment:收货人姓名"`
	SignerMobile string `gorm:"column:signer_mobile;type:varchar(11);comment:收货人手机号"`
}

func (Address) TableName() string {
	return "address"
}

// LeavingMessages 留言表
type LeavingMessages struct {
	BaseModel
	User        int32  `gorm:"column:user;index;not null;comment:用户id"`
	MessageType int32  `gorm:"column:message_type;comment:1(留言),2(投诉),3(询问),4(售后),5(求购)"`
	Subject     string `gorm:"column:subject;type:varchar(100);comment:主题"`
	Message     string `gorm:"column:message;type:text;comment:留言内容"`
	File        string `gorm:"column:file;type:varchar(200);comment:附件"`
}

func (LeavingMessages) TableName() string {
	return "leavingmessages"
}
