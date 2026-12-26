package handler

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	"github.com/HeRedBo/mxshop/internal/userop/srv/model"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type UserOpServer struct {
	useropv1.UnimplementedUserOpServer
	db *gorm.DB
}

var _ useropv1.UserOpServer = (*UserOpServer)(nil)

func NewUserOpServer(db *gorm.DB) *UserOpServer {
	return &UserOpServer{db: db}
}

// GetFavList 获取收藏列表：按用户过滤，goodsId > 0 时再按商品过滤。
func (s *UserOpServer) GetFavList(ctx context.Context, req *useropv1.UserFavRequest) (*useropv1.UserFavListResponse, error) {
	q := s.db.WithContext(ctx).Where("user = ?", req.GetUserId())
	if req.GetGoodsId() > 0 {
		q = q.Where("goods = ?", req.GetGoodsId())
	}

	var favs []model.UserFav
	if err := q.Order("id ASC").Find(&favs).Error; err != nil {
		zap.L().Error("query user fav list failed",
			zap.Int32("user_id", req.GetUserId()),
			zap.Int32("goods_id", req.GetGoodsId()),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}

	data := make([]*useropv1.UserFavResponse, 0, len(favs))
	for _, fav := range favs {
		data = append(data, &useropv1.UserFavResponse{
			UserId:  fav.User,
			GoodsId: fav.Goods,
		})
	}
	return &useropv1.UserFavListResponse{Total: int32(len(favs)), Data: data}, nil
}

// AddUserFav 添加收藏：幂等，已存在或唯一键冲突视为成功。
func (s *UserOpServer) AddUserFav(ctx context.Context, req *useropv1.UserFavRequest) (*emptypb.Empty, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	if userID <= 0 || goodsID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	var count int64
	if err := s.db.WithContext(ctx).Model(&model.UserFav{}).
		Where("user = ? AND goods = ?", userID, goodsID).
		Count(&count).Error; err != nil {
		zap.L().Error("count user fav failed",
			zap.Int32("user_id", userID),
			zap.Int32("goods_id", goodsID),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	if count > 0 {
		return &emptypb.Empty{}, nil
	}

	fav := model.UserFav{User: userID, Goods: goodsID}
	if err := s.db.WithContext(ctx).Create(&fav).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "Duplicate entry") {
			return &emptypb.Empty{}, nil
		}
		var exists int64
		if requeryErr := s.db.WithContext(ctx).Model(&model.UserFav{}).
			Where("user = ? AND goods = ?", userID, goodsID).
			Count(&exists).Error; requeryErr == nil && exists > 0 {
			return &emptypb.Empty{}, nil
		}
		zap.L().Error("create user fav failed",
			zap.Int32("user_id", userID),
			zap.Int32("goods_id", goodsID),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	return &emptypb.Empty{}, nil
}

// DeleteUserFav 删除收藏：硬删除，避免软删记录占用联合唯一索引。
func (s *UserOpServer) DeleteUserFav(ctx context.Context, req *useropv1.UserFavRequest) (*emptypb.Empty, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	if userID <= 0 || goodsID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	result := s.db.WithContext(ctx).Unscoped().
		Where("goods = ? AND user = ?", goodsID, userID).
		Delete(&model.UserFav{})
	if result.Error != nil {
		zap.L().Error("delete user fav failed",
			zap.Int32("user_id", userID),
			zap.Int32("goods_id", goodsID),
			zap.Error(result.Error),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "收藏记录不存在")
	}
	return &emptypb.Empty{}, nil
}

// GetUserFavDetail 查询收藏详情：存在返回 Empty，不存在返回 NotFound。
func (s *UserOpServer) GetUserFavDetail(ctx context.Context, req *useropv1.UserFavRequest) (*emptypb.Empty, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	if userID <= 0 || goodsID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	var fav model.UserFav
	if err := s.db.WithContext(ctx).
		Where("goods = ? AND user = ?", goodsID, userID).
		First(&fav).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "收藏记录不存在")
		}
		zap.L().Error("query user fav detail failed",
			zap.Int32("user_id", userID),
			zap.Int32("goods_id", goodsID),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	return &emptypb.Empty{}, nil
}

// GetAddressList 获取收货地址列表：userId > 0 按用户过滤，否则返回全部（管理员）。
func (s *UserOpServer) GetAddressList(ctx context.Context, req *useropv1.AddressRequest) (*useropv1.AddressListResponse, error) {
	q := s.db.WithContext(ctx)
	if req.GetUserId() > 0 {
		q = q.Where("user = ?", req.GetUserId())
	}

	var addresses []model.Address
	if err := q.Order("id ASC").Find(&addresses).Error; err != nil {
		zap.L().Error("query address list failed",
			zap.Int32("user_id", req.GetUserId()),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}

	data := make([]*useropv1.AddressResponse, 0, len(addresses))
	for _, addr := range addresses {
		data = append(data, &useropv1.AddressResponse{
			Id:           addr.ID,
			UserId:       addr.User,
			Province:     addr.Province,
			City:         addr.City,
			District:     addr.District,
			Address:      addr.Address,
			SignerName:   addr.SignerName,
			SignerMobile: addr.SignerMobile,
		})
	}
	return &useropv1.AddressListResponse{Total: int32(len(addresses)), Data: data}, nil
}

// CreateAddress 新增收货地址：必填项校验通过后落库并返回主键。
func (s *UserOpServer) CreateAddress(ctx context.Context, req *useropv1.AddressRequest) (*useropv1.AddressResponse, error) {
	userID := req.GetUserId()
	if userID <= 0 ||
		req.GetProvince() == "" || req.GetCity() == "" || req.GetDistrict() == "" ||
		req.GetAddress() == "" || req.GetSignerName() == "" || req.GetSignerMobile() == "" {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	addr := model.Address{
		User:         userID,
		Province:     req.GetProvince(),
		City:         req.GetCity(),
		District:     req.GetDistrict(),
		Address:      req.GetAddress(),
		SignerName:   req.GetSignerName(),
		SignerMobile: req.GetSignerMobile(),
	}
	if err := s.db.WithContext(ctx).Create(&addr).Error; err != nil {
		zap.L().Error("create address failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	return &useropv1.AddressResponse{Id: addr.ID}, nil
}

// UpdateAddress 修改收货地址：仅覆盖非空字段，且只能修改本人地址。
func (s *UserOpServer) UpdateAddress(ctx context.Context, req *useropv1.AddressRequest) (*emptypb.Empty, error) {
	id := req.GetId()
	userID := req.GetUserId()
	if id <= 0 || userID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	var addr model.Address
	if err := s.db.WithContext(ctx).
		Where("id = ? AND user = ?", id, userID).
		First(&addr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Error(codes.NotFound, "收货地址不存在")
		}
		zap.L().Error("query address failed",
			zap.Int32("id", id),
			zap.Int32("user_id", userID),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}

	if req.GetProvince() != "" {
		addr.Province = req.GetProvince()
	}
	if req.GetCity() != "" {
		addr.City = req.GetCity()
	}
	if req.GetDistrict() != "" {
		addr.District = req.GetDistrict()
	}
	if req.GetAddress() != "" {
		addr.Address = req.GetAddress()
	}
	if req.GetSignerName() != "" {
		addr.SignerName = req.GetSignerName()
	}
	if req.GetSignerMobile() != "" {
		addr.SignerMobile = req.GetSignerMobile()
	}

	if err := s.db.WithContext(ctx).Save(&addr).Error; err != nil {
		zap.L().Error("update address failed",
			zap.Int32("id", id),
			zap.Int32("user_id", userID),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	return &emptypb.Empty{}, nil
}

// DeleteAddress 删除收货地址：只能删除本人地址。
func (s *UserOpServer) DeleteAddress(ctx context.Context, req *useropv1.AddressRequest) (*emptypb.Empty, error) {
	id := req.GetId()
	userID := req.GetUserId()
	if id <= 0 || userID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	result := s.db.WithContext(ctx).
		Where("id = ? AND user = ?", id, userID).
		Delete(&model.Address{})
	if result.Error != nil {
		zap.L().Error("delete address failed",
			zap.Int32("id", id),
			zap.Int32("user_id", userID),
			zap.Error(result.Error),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	if result.RowsAffected == 0 {
		return nil, status.Error(codes.NotFound, "收货地址不存在")
	}
	return &emptypb.Empty{}, nil
}

// MessageList 获取留言列表：userId > 0 按用户过滤，否则返回全部（管理员）。
func (s *UserOpServer) MessageList(ctx context.Context, req *useropv1.MessageRequest) (*useropv1.MessageListResponse, error) {
	q := s.db.WithContext(ctx)
	if req.GetUserId() > 0 {
		q = q.Where("user = ?", req.GetUserId())
	}

	var messages []model.LeavingMessages
	if err := q.Order("id ASC").Find(&messages).Error; err != nil {
		zap.L().Error("query message list failed",
			zap.Int32("user_id", req.GetUserId()),
			zap.Error(err),
			tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}

	data := make([]*useropv1.MessageResponse, 0, len(messages))
	for _, msg := range messages {
		data = append(data, &useropv1.MessageResponse{
			Id:          msg.ID,
			UserId:      msg.User,
			MessageType: msg.MessageType,
			Subject:     msg.Subject,
			Message:     msg.Message,
			File:        msg.File,
		})
	}
	return &useropv1.MessageListResponse{Total: int32(len(messages)), Data: data}, nil
}

// CreateMessage 新增留言：类型限定 1~5，必填项校验通过后落库并返回主键。
func (s *UserOpServer) CreateMessage(ctx context.Context, req *useropv1.MessageRequest) (*useropv1.MessageResponse, error) {
	userID := req.GetUserId()
	messageType := req.GetMessageType()
	if userID <= 0 || messageType < 1 || messageType > 5 ||
		req.GetSubject() == "" || req.GetMessage() == "" || req.GetFile() == "" {
		return nil, status.Error(codes.InvalidArgument, "参数错误")
	}

	msg := model.LeavingMessages{
		User:        userID,
		MessageType: messageType,
		Subject:     req.GetSubject(),
		Message:     req.GetMessage(),
		File:        req.GetFile(),
	}
	if err := s.db.WithContext(ctx).Create(&msg).Error; err != nil {
		zap.L().Error("create message failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Error(codes.Internal, "内部错误")
	}
	return &useropv1.MessageResponse{Id: msg.ID}, nil
}
