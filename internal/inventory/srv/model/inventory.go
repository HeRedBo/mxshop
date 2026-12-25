package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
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

// Stock 商品库存
type Stock struct {
	BaseModel
	GoodsID int32 `gorm:"column:goods_id;uniqueIndex;not null;comment:商品ID"`
	Stocks  int32 `gorm:"not null;default:0;comment:库存数量"`
}

func (Stock) TableName() string {
	return "stocks"
}

// GoodsDetail 库存扣减明细项
type GoodsDetail struct {
	GoodsID int32 `json:"goods_id"`
	Num     int32 `json:"num"`
}

// GoodsDetailList 以 JSON 字符串存储的扣减明细列表
type GoodsDetailList []GoodsDetail

func (g GoodsDetailList) Value() (driver.Value, error) {
	return json.Marshal(g)
}

func (g *GoodsDetailList) Scan(value any) error {
	if value == nil {
		*g = nil
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("unsupported scan type for GoodsDetailList: %T", value)
	}
	return json.Unmarshal(data, g)
}

// StockSellDetail 库存扣减记录
type StockSellDetail struct {
	BaseModel
	OrderSn string          `gorm:"type:varchar(64);uniqueIndex;not null;comment:订单号"`
	Status  int8            `gorm:"not null;default:1;comment:1已扣减 2已归还"`
	Detail  GoodsDetailList `gorm:"type:varchar(1000);comment:扣减明细"`
}

func (StockSellDetail) TableName() string {
	return "stockselldetails"
}
