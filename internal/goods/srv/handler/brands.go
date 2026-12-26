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

func (s *GoodsServer) BrandList(ctx context.Context, req *goodsv1.BrandFilterRequest) (*goodsv1.BrandListResponse, error) {
	var total int64
	if err := s.db.Model(&model.Brands{}).Count(&total).Error; err != nil {
		zap.L().Error("count brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌列表失败")
	}

	var brands []model.Brands
	if err := s.db.Scopes(paginate(int(req.Pages), int(req.PagePerNums))).Order("id ASC").Find(&brands).Error; err != nil {
		zap.L().Error("find brands failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询品牌列表失败")
	}

	rsp := &goodsv1.BrandListResponse{Total: int32(total)}
	for _, brand := range brands {
		rsp.Data = append(rsp.Data, &goodsv1.BrandInfoResponse{
			Id:   brand.ID,
			Name: brand.Name,
			Logo: brand.Logo,
		})
	}
	return rsp, nil
}

func (s *GoodsServer) CreateBrand(ctx context.Context, req *goodsv1.BrandRequest) (*goodsv1.BrandInfoResponse, error) {
	var count int64
	if err := s.db.Model(&model.Brands{}).Where("name = ?", req.Name).Count(&count).Error; err != nil {
		zap.L().Error("check brand name failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌失败")
	}
	if count > 0 {
		return nil, status.Error(codes.AlreadyExists, "品牌已存在")
	}

	brand := model.Brands{
		Name: req.Name,
		Logo: req.Logo,
	}
	if err := s.db.Create(&brand).Error; err != nil {
		zap.L().Error("create brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建品牌失败")
	}
	return &goodsv1.BrandInfoResponse{
		Id:   brand.ID,
		Name: brand.Name,
		Logo: brand.Logo,
	}, nil
}

func (s *GoodsServer) DeleteBrand(ctx context.Context, req *goodsv1.BrandRequest) (*emptypb.Empty, error) {
	if req.Id <= 0 {
		return nil, status.Error(codes.NotFound, "品牌不存在")
	}
	result := s.db.Delete(&model.Brands{}, req.Id)
	if result.Error != nil {
		zap.L().Error("delete brand failed", zap.Error(result.Error), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "删除品牌失败")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "品牌不存在")
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateBrand(ctx context.Context, req *goodsv1.BrandRequest) (*emptypb.Empty, error) {
	var brand model.Brands
	if err := s.db.First(&brand, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "品牌不存在")
		}
		zap.L().Error("find brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌失败")
	}

	if req.Name != "" {
		brand.Name = req.Name
	}
	if req.Logo != "" {
		brand.Logo = req.Logo
	}

	if err := s.db.Save(&brand).Error; err != nil {
		zap.L().Error("update brand failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新品牌失败")
	}
	return &emptypb.Empty{}, nil
}
