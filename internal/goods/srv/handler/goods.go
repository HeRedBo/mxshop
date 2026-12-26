package handler

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/srv/model"
	"github.com/HeRedBo/mxshop/internal/goods/srv/search"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type GoodsServer struct {
	goodsv1.UnimplementedGoodsServer
	db *gorm.DB
	es *search.Client
}

func NewGoodsServer(db *gorm.DB, es *search.Client) *GoodsServer {
	return &GoodsServer{db: db, es: es}
}

var _ goodsv1.GoodsServer = (*GoodsServer)(nil)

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

func modelToResponse(goods model.Goods, category model.Category, brand model.Brands) *goodsv1.GoodsInfoResponse {
	return &goodsv1.GoodsInfoResponse{
		Id:              goods.ID,
		CategoryId:      goods.CategoryID,
		Name:            goods.Name,
		GoodsSn:         goods.GoodsSn,
		ClickNum:        goods.ClickNum,
		SoldNum:         goods.SoldNum,
		FavNum:          goods.FavNum,
		MarketPrice:     goods.MarketPrice,
		ShopPrice:       goods.ShopPrice,
		GoodsBrief:      goods.GoodsBrief,
		GoodsDesc:       goods.GoodsDesc,
		ShipFree:        goods.ShipFree,
		Images:          []string(goods.Images),
		DescImages:      []string(goods.DescImages),
		GoodsFrontImage: goods.GoodsFrontImage,
		IsNew:           goods.IsNew,
		IsHot:           goods.IsHot,
		OnSale:          goods.OnSale,
		AddTime:         goods.CreatedAt.Unix(),
		Category: &goodsv1.CategoryBriefInfoResponse{
			Id:   category.ID,
			Name: category.Name,
		},
		Brand: &goodsv1.BrandInfoResponse{
			Id:   brand.ID,
			Name: brand.Name,
			Logo: brand.Logo,
		},
	}
}

func (s *GoodsServer) goodsToResponses(ctx context.Context, goods []model.Goods) ([]*goodsv1.GoodsInfoResponse, error) {
	if len(goods) == 0 {
		return nil, nil
	}

	categoryIDs := make([]int32, 0, len(goods))
	brandIDs := make([]int32, 0, len(goods))
	for _, g := range goods {
		categoryIDs = append(categoryIDs, g.CategoryID)
		brandIDs = append(brandIDs, g.BrandsID)
	}

	var categories []model.Category
	if err := s.db.Where("id IN ?", categoryIDs).Find(&categories).Error; err != nil {
		zap.L().Error("find categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}
	var brands []model.Brands
	if err := s.db.Where("id IN ?", brandIDs).Find(&brands).Error; err != nil {
		zap.L().Error("find brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌失败")
	}
	categoryMap := make(map[int32]model.Category, len(categories))
	for _, c := range categories {
		categoryMap[c.ID] = c
	}
	brandMap := make(map[int32]model.Brands, len(brands))
	for _, b := range brands {
		brandMap[b.ID] = b
	}

	rsp := make([]*goodsv1.GoodsInfoResponse, 0, len(goods))
	for _, g := range goods {
		rsp = append(rsp, modelToResponse(g, categoryMap[g.CategoryID], brandMap[g.BrandsID]))
	}
	return rsp, nil
}

// childCategoryIDs 返回给定父分类的直接子分类 ID 列表。
func (s *GoodsServer) childCategoryIDs(ctx context.Context, parentIDs []int32) ([]int32, error) {
	if len(parentIDs) == 0 {
		return nil, nil
	}
	var ids []int32
	if err := s.db.Model(&model.Category{}).Where("parent_category_id IN ?", parentIDs).Pluck("id", &ids).Error; err != nil {
		zap.L().Error("find sub categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}
	return ids, nil
}

// categoryIDsByLevel 按分类层级展开查询商品所需的分类 ID 列表，与旧逻辑保持一致：
// level 1 取其孙级（三级）分类 ID，level 2 取其子级（三级）分类 ID，level 3 取自身 ID。
func (s *GoodsServer) categoryIDsByLevel(ctx context.Context, category model.Category) ([]int32, error) {
	switch category.Level {
	case 1:
		level2IDs, err := s.childCategoryIDs(ctx, []int32{category.ID})
		if err != nil {
			return nil, err
		}
		return s.childCategoryIDs(ctx, level2IDs)
	case 2:
		return s.childCategoryIDs(ctx, []int32{category.ID})
	default:
		return []int32{category.ID}, nil
	}
}

// tabCategoryIDs 返回所有导航栏分类（is_tab=true）及其子孙分类的 ID 列表。
func (s *GoodsServer) tabCategoryIDs(ctx context.Context) ([]int32, error) {
	var categories []model.Category
	if err := s.db.Where("is_tab = ?", true).Find(&categories).Error; err != nil {
		zap.L().Error("find tab categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}
	if len(categories) == 0 {
		return nil, nil
	}
	ids := make([]int32, 0, len(categories))
	for _, c := range categories {
		ids = append(ids, c.ID)
	}
	current := ids
	for depth := 0; depth < 5 && len(current) > 0; depth++ {
		children, err := s.childCategoryIDs(ctx, current)
		if err != nil {
			return nil, err
		}
		if len(children) == 0 {
			break
		}
		ids = append(ids, children...)
		current = children
	}
	return ids, nil
}

func (s *GoodsServer) GoodsList(ctx context.Context, req *goodsv1.GoodsFilterRequest) (*goodsv1.GoodsListResponse, error) {
	var tabCategoryIDs []int32
	if req.IsTab {
		ids, err := s.tabCategoryIDs(ctx)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return &goodsv1.GoodsListResponse{Total: 0, Data: []*goodsv1.GoodsInfoResponse{}}, nil
		}
		tabCategoryIDs = ids
	}

	var categoryIDs []int32
	if req.TopCategory > 0 {
		var category model.Category
		if err := s.db.First(&category, req.TopCategory).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, status.Error(codes.NotFound, "商品分类不存在")
			}
			zap.L().Error("find top category failed", zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Error(codes.Internal, "查询商品列表失败")
		}
		ids, err := s.categoryIDsByLevel(ctx, category)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return &goodsv1.GoodsListResponse{Total: 0, Data: []*goodsv1.GoodsInfoResponse{}}, nil
		}
		categoryIDs = ids
	}

	ids, total, err := s.es.Search(ctx, search.SearchParams{
		Keywords:       req.KeyWords,
		IsHot:          req.IsHot,
		IsNew:          req.IsNew,
		PriceMin:       req.PriceMin,
		PriceMax:       req.PriceMax,
		Brand:          req.Brand,
		CategoryIDs:    categoryIDs,
		TabCategoryIDs: tabCategoryIDs,
		Pages:          req.Pages,
		PagePerNums:    req.PagePerNums,
	})
	if err != nil {
		zap.L().Error("搜索商品失败", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "搜索商品失败")
	}
	if total == 0 || len(ids) == 0 {
		return &goodsv1.GoodsListResponse{Total: int32(total), Data: []*goodsv1.GoodsInfoResponse{}}, nil
	}

	var goods []model.Goods
	if err := s.db.Where("id IN ?", ids).Find(&goods).Error; err != nil {
		zap.L().Error("find goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询商品列表失败")
	}
	goodsMap := make(map[int32]model.Goods, len(goods))
	for _, g := range goods {
		goodsMap[g.ID] = g
	}
	ordered := make([]model.Goods, 0, len(ids))
	for _, id := range ids {
		if g, ok := goodsMap[id]; ok {
			ordered = append(ordered, g)
		}
	}

	data, err := s.goodsToResponses(ctx, ordered)
	if err != nil {
		return nil, err
	}
	return &goodsv1.GoodsListResponse{Total: int32(total), Data: data}, nil
}

func (s *GoodsServer) BatchGetGoods(ctx context.Context, req *goodsv1.BatchGoodsIdInfo) (*goodsv1.GoodsListResponse, error) {
	if len(req.Id) == 0 {
		return &goodsv1.GoodsListResponse{}, nil
	}
	var goods []model.Goods
	if err := s.db.Where("id IN ?", req.Id).Find(&goods).Error; err != nil {
		zap.L().Error("find goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询商品失败")
	}
	data, err := s.goodsToResponses(ctx, goods)
	if err != nil {
		return nil, err
	}
	return &goodsv1.GoodsListResponse{Total: int32(len(data)), Data: data}, nil
}

func (s *GoodsServer) GetGoodsDetail(ctx context.Context, req *goodsv1.GoodInfoRequest) (*goodsv1.GoodsInfoResponse, error) {
	var goods model.Goods
	if err := s.db.First(&goods, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "商品不存在")
		}
		zap.L().Error("find goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询商品失败")
	}

	var category model.Category
	if err := s.db.First(&category, goods.CategoryID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}
	var brand model.Brands
	if err := s.db.First(&brand, goods.BrandsID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌失败")
	}
	return modelToResponse(goods, category, brand), nil
}

func (s *GoodsServer) CreateGoods(ctx context.Context, req *goodsv1.CreateGoodsInfo) (*goodsv1.GoodsInfoResponse, error) {
	var category model.Category
	if err := s.db.First(&category, req.CategoryId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建商品失败")
	}
	var brand model.Brands
	if err := s.db.First(&brand, req.BrandId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌不存在")
		}
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建商品失败")
	}

	goods := model.Goods{
		CategoryID:      category.ID,
		BrandsID:        brand.ID,
		Name:            req.Name,
		GoodsSn:         req.GoodsSn,
		MarketPrice:     req.MarketPrice,
		ShopPrice:       req.ShopPrice,
		GoodsBrief:      req.GoodsBrief,
		GoodsDesc:       req.GoodsDesc,
		ShipFree:        req.ShipFree,
		Images:          model.GormList(req.Images),
		DescImages:      model.GormList(req.DescImages),
		GoodsFrontImage: req.GoodsFrontImage,
		IsNew:           req.IsNew,
		IsHot:           req.IsHot,
		OnSale:          req.OnSale,
	}
	if err := s.db.Create(&goods).Error; err != nil {
		zap.L().Error("create goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建商品失败")
	}
	if err := s.es.IndexDoc(ctx, search.DocFromModel(goods)); err != nil {
		zap.L().Error("同步商品到 Elasticsearch 失败", zap.Int32("goods_id", goods.ID), zap.Error(err), tracing.WithTraceID(ctx))
	}
	return modelToResponse(goods, category, brand), nil
}

func (s *GoodsServer) DeleteGoods(ctx context.Context, req *goodsv1.DeleteGoodsInfo) (*emptypb.Empty, error) {
	if req.Id <= 0 {
		return nil, status.Error(codes.NotFound, "商品不存在")
	}
	result := s.db.Delete(&model.Goods{}, req.Id)
	if result.Error != nil {
		zap.L().Error("delete goods failed", zap.Error(result.Error), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "删除商品失败")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "商品不存在")
	}
	if err := s.es.DeleteDoc(ctx, req.Id); err != nil {
		zap.L().Error("从 Elasticsearch 删除商品失败", zap.Int32("goods_id", req.Id), zap.Error(err), tracing.WithTraceID(ctx))
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateGoods(ctx context.Context, req *goodsv1.CreateGoodsInfo) (*emptypb.Empty, error) {
	var goods model.Goods
	if err := s.db.First(&goods, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "商品不存在")
		}
		zap.L().Error("find goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新商品失败")
	}

	var category model.Category
	if err := s.db.First(&category, req.CategoryId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新商品失败")
	}
	var brand model.Brands
	if err := s.db.First(&brand, req.BrandId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌不存在")
		}
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新商品失败")
	}

	goods.CategoryID = category.ID
	goods.BrandsID = brand.ID
	goods.Name = req.Name
	goods.GoodsSn = req.GoodsSn
	goods.MarketPrice = req.MarketPrice
	goods.ShopPrice = req.ShopPrice
	goods.GoodsBrief = req.GoodsBrief
	goods.GoodsDesc = req.GoodsDesc
	goods.ShipFree = req.ShipFree
	goods.Images = model.GormList(req.Images)
	goods.DescImages = model.GormList(req.DescImages)
	goods.GoodsFrontImage = req.GoodsFrontImage
	goods.IsNew = req.IsNew
	goods.IsHot = req.IsHot
	goods.OnSale = req.OnSale

	if err := s.db.Save(&goods).Error; err != nil {
		zap.L().Error("update goods failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新商品失败")
	}
	if err := s.es.IndexDoc(ctx, search.DocFromModel(goods)); err != nil {
		zap.L().Error("同步商品到 Elasticsearch 失败", zap.Int32("goods_id", goods.ID), zap.Error(err), tracing.WithTraceID(ctx))
	}
	return &emptypb.Empty{}, nil
}
