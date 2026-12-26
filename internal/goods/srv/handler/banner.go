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

func (s *GoodsServer) BannerList(ctx context.Context, req *emptypb.Empty) (*goodsv1.BannerListResponse, error) {
	var banners []model.Banner
	if err := s.db.Order("`index` ASC").Find(&banners).Error; err != nil {
		zap.L().Error("find banners failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "查询轮播图列表失败")
	}

	rsp := &goodsv1.BannerListResponse{Total: int32(len(banners))}
	for _, banner := range banners {
		rsp.Data = append(rsp.Data, &goodsv1.BannerResponse{
			Id:    banner.ID,
			Image: banner.Image,
			Index: banner.Index,
			Url:   banner.Url,
		})
	}
	return rsp, nil
}

func (s *GoodsServer) CreateBanner(ctx context.Context, req *goodsv1.BannerRequest) (*goodsv1.BannerResponse, error) {
	banner := model.Banner{
		Image: req.Image,
		Url:   req.Url,
		Index: req.Index,
	}
	if err := s.db.Create(&banner).Error; err != nil {
		zap.L().Error("create banner failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "创建轮播图失败")
	}
	return &goodsv1.BannerResponse{
		Id:    banner.ID,
		Image: banner.Image,
		Index: banner.Index,
		Url:   banner.Url,
	}, nil
}

func (s *GoodsServer) DeleteBanner(ctx context.Context, req *goodsv1.BannerRequest) (*emptypb.Empty, error) {
	if req.Id <= 0 {
		return nil, status.Error(codes.NotFound, "轮播图不存在")
	}
	result := s.db.Delete(&model.Banner{}, req.Id)
	if result.Error != nil {
		zap.L().Error("delete banner failed", zap.Error(result.Error), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "删除轮播图失败")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "轮播图不存在")
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateBanner(ctx context.Context, req *goodsv1.BannerRequest) (*emptypb.Empty, error) {
	var banner model.Banner
	if err := s.db.First(&banner, req.Id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "轮播图不存在")
		}
		zap.L().Error("find banner failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新轮播图失败")
	}

	if req.Image != "" {
		banner.Image = req.Image
	}
	if req.Url != "" {
		banner.Url = req.Url
	}
	if req.Index != 0 {
		banner.Index = req.Index
	}

	if err := s.db.Save(&banner).Error; err != nil {
		zap.L().Error("update banner failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "更新轮播图失败")
	}
	return &emptypb.Empty{}, nil
}
