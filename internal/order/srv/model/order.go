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

// OrderInfo 订单主表
type OrderInfo struct {
	BaseModel
	User         int32      `gorm:"column:user;index;not null;comment:用户ID"`
	OrderSn      string     `gorm:"column:order_sn;type:varchar(64);uniqueIndex;not null;comment:订单号"`
	PayType      string     `gorm:"column:pay_type;type:varchar(20);comment:alipay(支付宝)，wechat(微信)"`
	Status       string     `gorm:"column:status;type:varchar(20);comment:PAYING(待支付), TRADE_SUCCESS(成功), TRADE_CLOSED(超时关闭), WAIT_BUYER_PAY(交易创建), TRADE_FINISHED(交易结束)"`
	TradeNo      string     `gorm:"column:trade_no;type:varchar(100);comment:交易号"`
	OrderMount   int64      `gorm:"column:order_mount;comment:订单金额(分)"`
	PayTime      *time.Time `gorm:"column:pay_time;type:datetime;comment:支付时间"`
	Address      string     `gorm:"column:address;type:varchar(100);comment:收货地址"`
	SignerName   string     `gorm:"column:signer_name;type:varchar(20);comment:收货人姓名"`
	SignerMobile string     `gorm:"column:signer_mobile;type:varchar(11);comment:收货人手机号"`
	Post         string     `gorm:"column:post;type:varchar(20);comment:邮编"`
}

func (OrderInfo) TableName() string {
	return "orderinfo"
}

// OrderGoods 订单商品明细表（冗余商品快照）
type OrderGoods struct {
	BaseModel
	OrderID    int32  `gorm:"column:order_id;index;not null;comment:订单ID"`
	GoodsID    int32  `gorm:"column:goods_id;index;not null;comment:商品ID"`
	GoodsName  string `gorm:"column:goods_name;type:varchar(100);comment:商品名称"`
	GoodsImage string `gorm:"column:goods_image;type:varchar(200);comment:商品图片"`
	GoodsPrice int64  `gorm:"column:goods_price;comment:商品单价(分)"`
	Nums       int32  `gorm:"column:nums;comment:购买数量"`
}

func (OrderGoods) TableName() string {
	return "ordergoods"
}
