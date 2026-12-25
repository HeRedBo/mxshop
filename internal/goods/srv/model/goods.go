package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// GormList 将字符串切片以 JSON 形式存入数据库。
type GormList []string

func (g GormList) Value() (driver.Value, error) {
	return json.Marshal(g)
}

func (g *GormList) Scan(value any) error {
	if value == nil {
		*g = GormList{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("unsupported scan type for GormList: %T", value)
	}
	return json.Unmarshal(data, g)
}

type BaseModel struct {
	ID        int32          `gorm:"primarykey;comment:主键"`
	CreatedAt time.Time      `gorm:"column:created_at;comment:创建时间"`
	UpdatedAt time.Time      `gorm:"column:updated_at;comment:更新时间"`
	DeletedAt gorm.DeletedAt `gorm:"index;comment:删除时间"`
	IsDeleted bool           `gorm:"comment:是否删除"`
}

// Category 商品分类
type Category struct {
	BaseModel
	Name             string `gorm:"type:varchar(20);not null;comment:分类名称"`
	ParentCategoryID int32  `gorm:"index;default:0;comment:父分类ID"`
	Level            int32  `gorm:"default:1;not null;comment:分类层级"`
	IsTab            bool   `gorm:"default:false;not null;comment:是否展示在导航栏"`
}

// Brands 品牌
type Brands struct {
	BaseModel
	Name string `gorm:"type:varchar(50);not null;uniqueIndex;comment:品牌名称"`
	Logo string `gorm:"type:varchar(200);default:'';comment:品牌logo"`
}

// Banner 轮播图
type Banner struct {
	BaseModel
	Image string `gorm:"type:varchar(200);not null;comment:图片地址"`
	Url   string `gorm:"type:varchar(200);not null;comment:跳转地址"`
	Index int32  `gorm:"default:1;not null;comment:轮播图序号"`
}

// Goods 商品
type Goods struct {
	BaseModel
	CategoryID int32 `gorm:"not null;index;comment:分类ID"`
	BrandsID   int32 `gorm:"not null;index;comment:品牌ID"`

	OnSale   bool `gorm:"default:false;not null;comment:是否上架"`
	ShipFree bool `gorm:"default:false;not null;comment:是否免运费"`
	IsNew    bool `gorm:"default:false;not null;comment:是否新品"`
	IsHot    bool `gorm:"default:false;not null;comment:是否热销"`

	Name            string   `gorm:"type:varchar(100);not null;comment:商品名称"`
	GoodsSn         string   `gorm:"type:varchar(50);not null;comment:商品编号"`
	ClickNum        int32    `gorm:"default:0;not null;comment:点击量"`
	SoldNum         int32    `gorm:"default:0;not null;comment:销售量"`
	FavNum          int32    `gorm:"default:0;not null;comment:收藏数"`
	MarketPrice     int64    `gorm:"not null;comment:市场价格(分)"`
	ShopPrice       int64    `gorm:"not null;comment:商城价格(分)"`
	GoodsBrief      string   `gorm:"type:varchar(200);default:'';comment:商品简介"`
	GoodsDesc       string   `gorm:"type:varchar(500);default:'';comment:商品描述"`
	Images          GormList `gorm:"type:varchar(1000);comment:图片列表"`
	DescImages      GormList `gorm:"type:varchar(1000);comment:详情图片列表"`
	GoodsFrontImage string   `gorm:"type:varchar(200);default:'';comment:封面图"`
}

// GoodsCategoryBrand 分类-品牌关联
type GoodsCategoryBrand struct {
	BaseModel
	CategoryID int32 `gorm:"uniqueIndex:idx_category_brand;not null;comment:分类ID"`
	BrandsID   int32 `gorm:"uniqueIndex:idx_category_brand;not null;comment:品牌ID"`
}

func (GoodsCategoryBrand) TableName() string {
	return "goodscategorybrand"
}
