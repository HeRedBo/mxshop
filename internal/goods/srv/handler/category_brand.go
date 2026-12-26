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
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (s *GoodsServer) CategoryBrandList(ctx context.Context, req *goodsv1.CategoryBrandFilterRequest) (*goodsv1.CategoryBrandListResponse, error) {
	var total int64
	if err := s.db.Model(&model.GoodsCategoryBrand{}).Count(&total).Error; err != nil {
		zap.L().Error("count category brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌分类列表失败")
	}

	var categoryBrands []model.GoodsCategoryBrand
	if err := s.db.Scopes(paginate(int(req.Pages), int(req.PagePerNums))).Order("id ASC").Find(&categoryBrands).Error; err != nil {
		zap.L().Error("find category brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌分类列表失败")
	}

	rsp := &goodsv1.CategoryBrandListResponse{Total: int32(total)}
	if len(categoryBrands) == 0 {
		return rsp, nil
	}

	categoryIDs := make([]int32, 0, len(categoryBrands))
	brandIDs := make([]int32, 0, len(categoryBrands))
	for _, cb := range categoryBrands {
		categoryIDs = append(categoryIDs, cb.CategoryID)
		brandIDs = append(brandIDs, cb.BrandsID)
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

	for _, cb := range categoryBrands {
		c := categoryMap[cb.CategoryID]
		b := brandMap[cb.BrandsID]
		rsp.Data = append(rsp.Data, &goodsv1.CategoryBrandResponse{
			Id:       cb.ID,
			Category: modelToCategoryResponse(c),
			Brand: &goodsv1.BrandInfoResponse{
				Id:   b.ID,
				Name: b.Name,
				Logo: b.Logo,
			},
		})
	}
	return rsp, nil
}

func (s *GoodsServer) GetCategoryBrandList(ctx context.Context, req *goodsv1.CategoryInfoRequest) (*goodsv1.BrandListResponse, error) {
	var category model.Category
	if err := s.db.First(&category, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "商品分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}

	var categoryBrands []model.GoodsCategoryBrand
	if err := s.db.Where("category_id = ?", req.Id).Find(&categoryBrands).Error; err != nil {
		zap.L().Error("find category brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌分类失败")
	}

	rsp := &goodsv1.BrandListResponse{}
	if len(categoryBrands) == 0 {
		return rsp, nil
	}

	brandIDs := make([]int32, 0, len(categoryBrands))
	for _, cb := range categoryBrands {
		brandIDs = append(brandIDs, cb.BrandsID)
	}
	var brands []model.Brands
	if err := s.db.Where("id IN ?", brandIDs).Find(&brands).Error; err != nil {
		zap.L().Error("find brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌失败")
	}
	brandMap := make(map[int32]model.Brands, len(brands))
	for _, b := range brands {
		brandMap[b.ID] = b
	}

	for _, cb := range categoryBrands {
		b := brandMap[cb.BrandsID]
		rsp.Data = append(rsp.Data, &goodsv1.BrandInfoResponse{
			Id:   b.ID,
			Name: b.Name,
			Logo: b.Logo,
		})
	}
	rsp.Total = int32(len(rsp.Data))
	return rsp, nil
}

func (s *GoodsServer) CreateCategoryBrand(ctx context.Context, req *goodsv1.CategoryBrandRequest) (*goodsv1.CategoryBrandResponse, error) {
	var category model.Category
	if err := s.db.First(&category, req.CategoryId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌分类失败")
	}
	var brand model.Brands
	if err := s.db.First(&brand, req.BrandId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌不存在")
		}
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌分类失败")
	}

	var count int64
	if err := s.db.Model(&model.GoodsCategoryBrand{}).
		Where("category_id = ? AND brands_id = ?", req.CategoryId, req.BrandId).
		Count(&count).Error; err != nil {
		zap.L().Error("check category brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌分类失败")
	}
	if count > 0 {
		return nil, status.Error(codes.AlreadyExists, "记录已存在")
	}

	categoryBrand := model.GoodsCategoryBrand{
		CategoryID: req.CategoryId,
		BrandsID:   req.BrandId,
	}
	if err := s.db.Create(&categoryBrand).Error; err != nil {
		zap.L().Error("create category brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌分类失败")
	}
	return &goodsv1.CategoryBrandResponse{
		Id:       categoryBrand.ID,
		Category: modelToCategoryResponse(category),
		Brand: &goodsv1.BrandInfoResponse{
			Id:   brand.ID,
			Name: brand.Name,
			Logo: brand.Logo,
		},
	}, nil
}

func (s *GoodsServer) DeleteCategoryBrand(ctx context.Context, req *goodsv1.CategoryBrandRequest) (*emptypb.Empty, error) {
	if req.Id <= 0 {
		return nil, status.Error(codes.NotFound, "品牌分类不存在")
	}
	result := s.db.Delete(&model.GoodsCategoryBrand{}, req.Id)
	if result.Error != nil {
		zap.L().Error("delete category brand failed", zap.Error(result.Error), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "删除品牌分类失败")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "品牌分类不存在")
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateCategoryBrand(ctx context.Context, req *goodsv1.CategoryBrandRequest) (*emptypb.Empty, error) {
	var categoryBrand model.GoodsCategoryBrand
	if err := s.db.First(&categoryBrand, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌分类不存在")
		}
		zap.L().Error("find category brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌分类失败")
	}

	var category model.Category
	if err := s.db.First(&category, req.CategoryId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌分类失败")
	}
	var brand model.Brands
	if err := s.db.First(&brand, req.BrandId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌不存在")
		}
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌分类失败")
	}

	var count int64
	if err := s.db.Model(&model.GoodsCategoryBrand{}).
		Where("category_id = ? AND brands_id = ? AND id <> ?", req.CategoryId, req.BrandId, req.Id).
		Count(&count).Error; err != nil {
		zap.L().Error("check category brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌分类失败")
	}
	if count > 0 {
		return nil, status.Error(codes.AlreadyExists, "记录已存在")
	}

	categoryBrand.CategoryID = category.ID
	categoryBrand.BrandsID = brand.ID
	if err := s.db.Save(&categoryBrand).Error; err != nil {
		zap.L().Error("update category brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌分类失败")
	}
	return &emptypb.Empty{}, nil
}
