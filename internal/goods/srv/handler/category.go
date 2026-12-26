package handler

import (
	"context"
	"encoding/json"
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

// categoryNode 用于 GetAllCategorysList 的 jsonData 树形输出，字段与旧版 json.Marshal 结果保持一致。
type categoryNode struct {
	ID          int32           `json:"id"`
	Name        string          `json:"name"`
	Parent      int32           `json:"parent"`
	Level       int32           `json:"level"`
	IsTab       bool            `json:"is_tab"`
	SubCategory []*categoryNode `json:"sub_category"`
}

func buildCategoryNodes(parentID int32, depth int, children map[int32][]model.Category) []*categoryNode {
	if depth <= 0 {
		return nil
	}
	list := children[parentID]
	if len(list) == 0 {
		return nil
	}
	nodes := make([]*categoryNode, 0, len(list))
	for _, c := range list {
		node := &categoryNode{
			ID:     c.ID,
			Name:   c.Name,
			Parent: c.ParentCategoryID,
			Level:  c.Level,
			IsTab:  c.IsTab,
		}
		node.SubCategory = buildCategoryNodes(c.ID, depth-1, children)
		nodes = append(nodes, node)
	}
	return nodes
}

func modelToCategoryResponse(c model.Category) *goodsv1.CategoryInfoResponse {
	return &goodsv1.CategoryInfoResponse{
		Id:             c.ID,
		Name:           c.Name,
		ParentCategory: c.ParentCategoryID,
		Level:          c.Level,
		IsTab:          c.IsTab,
	}
}

// GetAllCategorysList 返回 level=1 的分类树 jsonData（最多展开两级子分类）。
func (s *GoodsServer) GetAllCategorysList(ctx context.Context, req *emptypb.Empty) (*goodsv1.CategoryListResponse, error) {
	var all []model.Category
	if err := s.db.Order("id ASC").Find(&all).Error; err != nil {
		zap.L().Error("find categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类列表失败")
	}

	children := make(map[int32][]model.Category)
	for _, c := range all {
		children[c.ParentCategoryID] = append(children[c.ParentCategoryID], c)
	}

	var roots []*categoryNode
	for _, c := range all {
		if c.Level != 1 {
			continue
		}
		node := &categoryNode{
			ID:     c.ID,
			Name:   c.Name,
			Parent: c.ParentCategoryID,
			Level:  c.Level,
			IsTab:  c.IsTab,
		}
		node.SubCategory = buildCategoryNodes(c.ID, 2, children)
		roots = append(roots, node)
	}

	b, err := json.Marshal(&roots)
	if err != nil {
		zap.L().Error("marshal categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类列表失败")
	}
	return &goodsv1.CategoryListResponse{JsonData: string(b)}, nil
}

func (s *GoodsServer) GetSubCategory(ctx context.Context, req *goodsv1.CategoryListRequest) (*goodsv1.SubCategoryListResponse, error) {
	var category model.Category
	if err := s.db.First(&category, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "商品分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询分类失败")
	}

	rsp := &goodsv1.SubCategoryListResponse{
		Info: modelToCategoryResponse(category),
	}

	var subCategories []model.Category
	if err := s.db.Where("parent_category_id = ?", req.Id).Order("id ASC").Find(&subCategories).Error; err != nil {
		zap.L().Error("find sub categories failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询子分类失败")
	}
	for _, sub := range subCategories {
		rsp.SubCategorys = append(rsp.SubCategorys, modelToCategoryResponse(sub))
	}
	return rsp, nil
}

func (s *GoodsServer) CreateCategory(ctx context.Context, req *goodsv1.CategoryInfoRequest) (*goodsv1.CategoryInfoResponse, error) {
	category := model.Category{
		Name:             req.Name,
		ParentCategoryID: req.ParentCategory,
		Level:            req.Level,
		IsTab:            req.IsTab,
	}
	if req.Level != 1 {
		var parent model.Category
		if err := s.db.First(&parent, req.ParentCategory).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, status.Error(codes.NotFound, "父分类不存在")
			}
			zap.L().Error("find parent category failed", zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Error(codes.Internal, "创建分类失败")
		}
		category.ParentCategoryID = parent.ID
	}

	if err := s.db.Create(&category).Error; err != nil {
		zap.L().Error("create category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建分类失败")
	}
	return modelToCategoryResponse(category), nil
}

func (s *GoodsServer) DeleteCategory(ctx context.Context, req *goodsv1.DeleteCategoryRequest) (*emptypb.Empty, error) {
	if req.Id <= 0 {
		return nil, status.Error(codes.NotFound, "商品分类不存在")
	}
	result := s.db.Delete(&model.Category{}, req.Id)
	if result.Error != nil {
		zap.L().Error("delete category failed", zap.Error(result.Error), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "删除分类失败")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "商品分类不存在")
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateCategory(ctx context.Context, req *goodsv1.CategoryInfoRequest) (*emptypb.Empty, error) {
	var category model.Category
	if err := s.db.First(&category, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "商品分类不存在")
		}
		zap.L().Error("find category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新分类失败")
	}

	if req.Name != "" {
		category.Name = req.Name
	}
	if req.ParentCategory != 0 {
		category.ParentCategoryID = req.ParentCategory
	}
	if req.Level != 0 {
		category.Level = req.Level
	}
	if req.IsTab {
		category.IsTab = req.IsTab
	}

	if err := s.db.Save(&category).Error; err != nil {
		zap.L().Error("update category failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新分类失败")
	}
	return &emptypb.Empty{}, nil
}
