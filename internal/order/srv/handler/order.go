package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	inventoryv1 "github.com/HeRedBo/mxshop/api/proto/inventory/v1"
	orderv1 "github.com/HeRedBo/mxshop/api/proto/order/v1"
	"github.com/HeRedBo/mxshop/internal/order/srv/model"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type OrderServer struct {
	orderv1.UnimplementedOrderServer
	db              *gorm.DB
	rdb             *redis.Client
	goodsClient     goodsv1.GoodsClient
	inventoryClient inventoryv1.InventoryClient
}

var _ orderv1.OrderServer = (*OrderServer)(nil)

func NewOrderServer(db *gorm.DB, rdb *redis.Client, goodsClient goodsv1.GoodsClient, inventoryClient inventoryv1.InventoryClient) *OrderServer {
	return &OrderServer{
		db:              db,
		rdb:             rdb,
		goodsClient:     goodsClient,
		inventoryClient: inventoryClient,
	}
}

type cartItem struct {
	GoodsID int32
	Nums    int32
	Checked bool
}

func cartKey(userID int32) string {
	return fmt.Sprintf("cart:%d", userID)
}

func cartCheckedKey(userID int32) string {
	return fmt.Sprintf("cart:checked:%d", userID)
}

// CartItemList 获取用户购物车列表（Redis hash + 勾选 set）。
func (s *OrderServer) CartItemList(ctx context.Context, req *orderv1.UserInfo) (*orderv1.CartItemListResponse, error) {
	userID := req.GetId()
	if userID <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	cartMap, err := s.rdb.HGetAll(ctx, cartKey(userID)).Result()
	if err != nil {
		zap.L().Error("get cart failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取购物车失败")
	}
	checkedMembers, err := s.rdb.SMembers(ctx, cartCheckedKey(userID)).Result()
	if err != nil {
		zap.L().Error("get cart checked set failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取购物车失败")
	}
	checkedSet := make(map[int32]struct{}, len(checkedMembers))
	for _, m := range checkedMembers {
		id, err := strconv.ParseInt(m, 10, 32)
		if err != nil {
			continue
		}
		checkedSet[int32(id)] = struct{}{}
	}

	items := make([]cartItem, 0, len(cartMap))
	for field, value := range cartMap {
		goodsID, err := strconv.ParseInt(field, 10, 32)
		if err != nil {
			zap.L().Error("invalid cart goods id", zap.Int32("user_id", userID), zap.String("field", field), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "获取购物车失败")
		}
		nums, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			zap.L().Error("invalid cart nums", zap.Int32("user_id", userID), zap.String("field", field), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "获取购物车失败")
		}
		_, checked := checkedSet[int32(goodsID)]
		items = append(items, cartItem{GoodsID: int32(goodsID), Nums: int32(nums), Checked: checked})
	}
	slices.SortFunc(items, func(a, b cartItem) int {
		return cmp.Compare(a.GoodsID, b.GoodsID)
	})

	data := make([]*orderv1.ShopCartInfoResponse, 0, len(items))
	for _, it := range items {
		data = append(data, &orderv1.ShopCartInfoResponse{
			Id:      0,
			UserId:  userID,
			GoodsId: it.GoodsID,
			Nums:    it.Nums,
			Checked: it.Checked,
		})
	}
	return &orderv1.CartItemListResponse{Total: int32(len(data)), Data: data}, nil
}

// CreateCartItem 添加商品到购物车：已存在则累加数量，新商品默认未勾选。
func (s *OrderServer) CreateCartItem(ctx context.Context, req *orderv1.CartItemRequest) (*orderv1.ShopCartInfoResponse, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	nums := req.GetNums()
	if userID <= 0 || goodsID <= 0 || nums <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	field := strconv.Itoa(int(goodsID))
	newNums, err := s.rdb.HIncrBy(ctx, cartKey(userID), field, int64(nums)).Result()
	if err != nil {
		zap.L().Error("add cart failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "添加购物车失败")
	}
	checked, err := s.rdb.SIsMember(ctx, cartCheckedKey(userID), field).Result()
	if err != nil {
		zap.L().Error("query cart checked failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "添加购物车失败")
	}

	return &orderv1.ShopCartInfoResponse{
		Id:      0,
		UserId:  userID,
		GoodsId: goodsID,
		Nums:    int32(newNums),
		Checked: checked,
	}, nil
}

// UpdateCartItem 修改购物车勾选状态与数量（数量 <= 0 时保持原数量）。
func (s *OrderServer) UpdateCartItem(ctx context.Context, req *orderv1.CartItemRequest) (*emptypb.Empty, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	if userID <= 0 || goodsID <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	field := strconv.Itoa(int(goodsID))
	exists, err := s.rdb.HExists(ctx, cartKey(userID), field).Result()
	if err != nil {
		zap.L().Error("check cart exists failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "更新购物车失败")
	}
	if !exists {
		return nil, status.Errorf(codes.NotFound, "购物车记录不存在")
	}

	if req.GetChecked() {
		if err := s.rdb.SAdd(ctx, cartCheckedKey(userID), field).Err(); err != nil {
			zap.L().Error("add cart checked failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "更新购物车失败")
		}
	} else {
		if err := s.rdb.SRem(ctx, cartCheckedKey(userID), field).Err(); err != nil {
			zap.L().Error("remove cart checked failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "更新购物车失败")
		}
	}

	if req.GetNums() > 0 {
		if err := s.rdb.HSet(ctx, cartKey(userID), field, req.GetNums()).Err(); err != nil {
			zap.L().Error("update cart nums failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "更新购物车失败")
		}
	}

	return &emptypb.Empty{}, nil
}

// DeleteCartItem 删除购物车条目。
func (s *OrderServer) DeleteCartItem(ctx context.Context, req *orderv1.CartItemRequest) (*emptypb.Empty, error) {
	userID := req.GetUserId()
	goodsID := req.GetGoodsId()
	if userID <= 0 || goodsID <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	field := strconv.Itoa(int(goodsID))
	removed, err := s.rdb.HDel(ctx, cartKey(userID), field).Result()
	if err != nil {
		zap.L().Error("delete cart failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "删除购物车记录失败")
	}
	if removed == 0 {
		return nil, status.Errorf(codes.NotFound, "购物车记录不存在")
	}
	if err := s.rdb.SRem(ctx, cartCheckedKey(userID), field).Err(); err != nil {
		zap.L().Error("remove cart checked failed", zap.Int32("user_id", userID), zap.Int32("goods_id", goodsID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "删除购物车记录失败")
	}

	return &emptypb.Empty{}, nil
}

// CreateOrder 创建订单：只结算勾选商品，扣库存后落库，并清理已结算的购物车条目。
func (s *OrderServer) CreateOrder(ctx context.Context, req *orderv1.OrderRequest) (*orderv1.OrderInfoResponse, error) {
	userID := req.GetUserId()
	if userID <= 0 || req.GetAddress() == "" || req.GetName() == "" || req.GetMobile() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	selected, err := s.selectedCartItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "没有选中结算的商品")
	}

	orderSn, err := s.generateOrderSn(ctx, userID)
	if err != nil {
		return nil, err
	}

	goodsIDs := make([]int32, 0, len(selected))
	for _, it := range selected {
		goodsIDs = append(goodsIDs, it.GoodsID)
	}
	goodsResp, err := s.goodsClient.BatchGetGoods(ctx, &goodsv1.BatchGoodsIdInfo{Id: goodsIDs})
	if err != nil {
		zap.L().Error("batch get goods failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "批量查询商品信息失败")
	}
	if len(goodsResp.GetData()) < len(goodsIDs) {
		return nil, status.Errorf(codes.InvalidArgument, "商品不存在")
	}
	goodsMap := make(map[int32]*goodsv1.GoodsInfoResponse, len(goodsResp.GetData()))
	for _, g := range goodsResp.GetData() {
		goodsMap[g.GetId()] = g
	}

	var total int64
	orderGoods := make([]*model.OrderGoods, 0, len(selected))
	invGoods := make([]*inventoryv1.GoodsInvInfo, 0, len(selected))
	for _, it := range selected {
		good, ok := goodsMap[it.GoodsID]
		if !ok {
			return nil, status.Errorf(codes.InvalidArgument, "商品不存在")
		}
		total += good.GetShopPrice() * int64(it.Nums)
		orderGoods = append(orderGoods, &model.OrderGoods{
			GoodsID:    good.GetId(),
			GoodsName:  good.GetName(),
			GoodsImage: good.GetGoodsFrontImage(),
			GoodsPrice: good.GetShopPrice(),
			Nums:       it.Nums,
		})
		invGoods = append(invGoods, &inventoryv1.GoodsInvInfo{GoodsId: good.GetId(), Num: it.Nums})
	}

	if _, err := s.inventoryClient.Sell(ctx, &inventoryv1.SellInfo{OrderSn: orderSn, GoodsInfo: invGoods}); err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		zap.L().Error("deduct inventory failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "扣减库存失败")
	}

	orderInfo := model.OrderInfo{
		User:         userID,
		OrderSn:      orderSn,
		Status:       "WAIT_BUYER_PAY",
		OrderMount:   total,
		Address:      req.GetAddress(),
		SignerName:   req.GetName(),
		SignerMobile: req.GetMobile(),
		Post:         req.GetPost(),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&orderInfo).Error; err != nil {
			zap.L().Error("create order failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "创建订单失败")
		}
		for _, og := range orderGoods {
			og.OrderID = orderInfo.ID
		}
		if err := tx.CreateInBatches(orderGoods, 100).Error; err != nil {
			zap.L().Error("create order goods failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "创建订单失败")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	fields := make([]string, 0, len(selected))
	members := make([]any, 0, len(selected))
	for _, it := range selected {
		field := strconv.Itoa(int(it.GoodsID))
		fields = append(fields, field)
		members = append(members, field)
	}
	pipe := s.rdb.Pipeline()
	pipe.HDel(ctx, cartKey(userID), fields...)
	pipe.SRem(ctx, cartCheckedKey(userID), members...)
	if _, err := pipe.Exec(ctx); err != nil {
		zap.L().Error("clean cart failed", zap.Int32("user_id", userID), zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
	}

	zap.L().Info("创建订单成功",
		zap.String("order_sn", orderSn),
		zap.Int32("user_id", userID),
		zap.Int64("total", total),
		zap.Int("goods_count", len(orderGoods)),
		tracing.WithTraceID(ctx),
	)

	return &orderv1.OrderInfoResponse{
		Id:      orderInfo.ID,
		UserId:  userID,
		OrderSn: orderSn,
		PayType: orderInfo.PayType,
		Status:  orderInfo.Status,
		Post:    orderInfo.Post,
		Total:   total,
		Address: orderInfo.Address,
		Name:    orderInfo.SignerName,
		Mobile:  orderInfo.SignerMobile,
		AddTime: orderInfo.CreatedAt.Format("2006-01-02 15:04:05"),
	}, nil
}

// OrderList 订单列表，支持按用户过滤与分页。
func (s *OrderServer) OrderList(ctx context.Context, req *orderv1.OrderFilterRequest) (*orderv1.OrderListResponse, error) {
	pages := req.GetPages()
	if pages <= 0 {
		pages = 1
	}
	pagePerNums := req.GetPagePerNums()
	if pagePerNums <= 0 {
		pagePerNums = 10
	}
	if pagePerNums > 100 {
		pagePerNums = 100
	}

	base := s.db.WithContext(ctx).Model(&model.OrderInfo{})
	if req.GetUserId() > 0 {
		base = base.Where("user = ?", req.GetUserId())
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		zap.L().Error("count orders failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取订单列表失败")
	}

	var orders []model.OrderInfo
	offset := int64(pages-1) * int64(pagePerNums)
	if err := base.Order("id DESC").Offset(int(offset)).Limit(int(pagePerNums)).Find(&orders).Error; err != nil {
		zap.L().Error("find orders failed", zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取订单列表失败")
	}

	data := make([]*orderv1.OrderInfoResponse, 0, len(orders))
	for i := range orders {
		data = append(data, orderToResponse(&orders[i]))
	}
	return &orderv1.OrderListResponse{Total: int32(total), Data: data}, nil
}

// OrderDetail 订单详情（含订单商品明细）。
func (s *OrderServer) OrderDetail(ctx context.Context, req *orderv1.OrderRequest) (*orderv1.OrderInfoDetailResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	q := s.db.WithContext(ctx).Where("id = ?", req.GetId())
	if req.GetUserId() > 0 {
		q = q.Where("user = ?", req.GetUserId())
	}
	var order model.OrderInfo
	if err := q.First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Errorf(codes.NotFound, "订单不存在")
		}
		zap.L().Error("query order failed", zap.Int32("id", req.GetId()), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取订单详情失败")
	}

	var orderGoods []model.OrderGoods
	if err := s.db.WithContext(ctx).Where("order_id = ?", order.ID).Find(&orderGoods).Error; err != nil {
		zap.L().Error("query order goods failed", zap.Int32("order_id", order.ID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取订单详情失败")
	}

	goods := make([]*orderv1.OrderItemResponse, 0, len(orderGoods))
	for _, g := range orderGoods {
		goods = append(goods, &orderv1.OrderItemResponse{
			Id:         g.ID,
			OrderId:    g.OrderID,
			GoodsId:    g.GoodsID,
			GoodsName:  g.GoodsName,
			GoodsImage: g.GoodsImage,
			GoodsPrice: g.GoodsPrice,
			Nums:       g.Nums,
		})
	}

	return &orderv1.OrderInfoDetailResponse{
		OrderInfo: orderToResponse(&order),
		Goods:     goods,
	}, nil
}

// UpdateOrderStatus 按订单号更新订单状态。
func (s *OrderServer) UpdateOrderStatus(ctx context.Context, req *orderv1.OrderStatus) (*emptypb.Empty, error) {
	orderSn := req.GetOrderSn()
	if orderSn == "" {
		return nil, status.Errorf(codes.InvalidArgument, "订单号不能为空")
	}
	if req.GetStatus() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "状态不能为空")
	}

	var cnt int64
	if err := s.db.WithContext(ctx).Model(&model.OrderInfo{}).Where("order_sn = ?", orderSn).Count(&cnt).Error; err != nil {
		zap.L().Error("count order failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "更新订单状态失败")
	}
	if cnt == 0 {
		return nil, status.Errorf(codes.NotFound, "订单不存在")
	}

	if err := s.db.WithContext(ctx).Model(&model.OrderInfo{}).
		Where("order_sn = ?", orderSn).
		Update("status", req.GetStatus()).Error; err != nil {
		zap.L().Error("update order status failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "更新订单状态失败")
	}

	zap.L().Info("订单状态更新成功", zap.String("order_sn", orderSn), zap.String("status", req.GetStatus()), tracing.WithTraceID(ctx))
	return &emptypb.Empty{}, nil
}

// selectedCartItems 取购物车中已在勾选集合里的商品，按 goodsId 升序返回。
func (s *OrderServer) selectedCartItems(ctx context.Context, userID int32) ([]cartItem, error) {
	cartMap, err := s.rdb.HGetAll(ctx, cartKey(userID)).Result()
	if err != nil {
		zap.L().Error("get cart failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取购物车失败")
	}
	checkedMembers, err := s.rdb.SMembers(ctx, cartCheckedKey(userID)).Result()
	if err != nil {
		zap.L().Error("get cart checked set failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取购物车失败")
	}

	selected := make([]cartItem, 0, len(checkedMembers))
	for _, member := range checkedMembers {
		numsStr, ok := cartMap[member]
		if !ok {
			continue
		}
		goodsID, err := strconv.ParseInt(member, 10, 32)
		if err != nil {
			continue
		}
		nums, err := strconv.ParseInt(numsStr, 10, 32)
		if err != nil || nums <= 0 {
			continue
		}
		selected = append(selected, cartItem{GoodsID: int32(goodsID), Nums: int32(nums), Checked: true})
	}
	slices.SortFunc(selected, func(a, b cartItem) int {
		return cmp.Compare(a.GoodsID, b.GoodsID)
	})
	return selected, nil
}

// generateOrderSn 生成订单号：年月日时分秒 + userId + 当天自增序号（6 位，Redis INCR）。
func (s *OrderServer) generateOrderSn(ctx context.Context, userID int32) (string, error) {
	now := time.Now()
	seqKey := "order:seq:" + now.Format("20060102")
	seq, err := s.rdb.Incr(ctx, seqKey).Result()
	if err != nil {
		zap.L().Error("incr order seq failed", zap.Int32("user_id", userID), zap.Error(err), tracing.WithTraceID(ctx))
		return "", status.Errorf(codes.Internal, "生成订单号失败")
	}
	if seq == 1 {
		if err := s.rdb.Expire(ctx, seqKey, 48*time.Hour).Err(); err != nil {
			zap.L().Error("expire order seq failed", zap.String("key", seqKey), zap.Error(err), tracing.WithTraceID(ctx))
		}
	}
	return now.Format("20060102150405") + strconv.Itoa(int(userID)) + fmt.Sprintf("%06d", seq), nil
}

func orderToResponse(order *model.OrderInfo) *orderv1.OrderInfoResponse {
	return &orderv1.OrderInfoResponse{
		Id:      order.ID,
		UserId:  order.User,
		OrderSn: order.OrderSn,
		PayType: order.PayType,
		Status:  order.Status,
		Post:    order.Post,
		Total:   order.OrderMount,
		Address: order.Address,
		Name:    order.SignerName,
		Mobile:  order.SignerMobile,
		AddTime: order.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}
