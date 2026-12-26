package handler

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/go-redsync/redsync/v4"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	inventoryv1 "github.com/HeRedBo/mxshop/api/proto/inventory/v1"
	"github.com/HeRedBo/mxshop/internal/inventory/srv/model"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

const (
	lockExpiry     = 8 * time.Second
	lockTries      = 110
	lockRetryDelay = 25 * time.Millisecond
)

type InventoryServer struct {
	inventoryv1.UnimplementedInventoryServer
	db *gorm.DB
	rs *redsync.Redsync
}

var _ inventoryv1.InventoryServer = (*InventoryServer)(nil)

func NewInventoryServer(db *gorm.DB, rs *redsync.Redsync) *InventoryServer {
	return &InventoryServer{db: db, rs: rs}
}

// SetInv 设置库存：不存在则创建，存在则覆盖。
func (s *InventoryServer) SetInv(ctx context.Context, req *inventoryv1.GoodsInvInfo) (*emptypb.Empty, error) {
	if req.GetGoodsId() <= 0 || req.GetNum() < 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}

	var stock model.Stock
	err := s.db.WithContext(ctx).Where("goods_id = ?", req.GetGoodsId()).First(&stock).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		newStock := model.Stock{GoodsID: req.GetGoodsId(), Stocks: req.GetNum()}
		if err := s.db.WithContext(ctx).Create(&newStock).Error; err != nil {
			zap.L().Error("create stock failed", zap.Int32("goods_id", req.GetGoodsId()), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "设置库存失败")
		}
	case err != nil:
		zap.L().Error("query stock failed", zap.Int32("goods_id", req.GetGoodsId()), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "设置库存失败")
	default:
		if err := s.db.WithContext(ctx).Model(&model.Stock{}).
			Where("goods_id = ?", req.GetGoodsId()).
			Update("stocks", req.GetNum()).Error; err != nil {
			zap.L().Error("update stock failed", zap.Int32("goods_id", req.GetGoodsId()), zap.Error(err), tracing.WithTraceID(ctx))
			return nil, status.Errorf(codes.Internal, "设置库存失败")
		}
	}
	return &emptypb.Empty{}, nil
}

// InvDetail 获取库存。
func (s *InventoryServer) InvDetail(ctx context.Context, req *inventoryv1.GoodsInvInfo) (*inventoryv1.GoodsInvInfo, error) {
	var stock model.Stock
	if err := s.db.WithContext(ctx).Where("goods_id = ?", req.GetGoodsId()).First(&stock).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, status.Errorf(codes.NotFound, "没有库存信息")
		}
		zap.L().Error("query stock failed", zap.Int32("goods_id", req.GetGoodsId()), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "获取库存信息失败")
	}
	return &inventoryv1.GoodsInvInfo{GoodsId: stock.GoodsID, Num: stock.Stocks}, nil
}

// Sell 扣减库存：按商品加分布式锁 + 事务原子扣减 + 按订单幂等。
func (s *InventoryServer) Sell(ctx context.Context, req *inventoryv1.SellInfo) (*emptypb.Empty, error) {
	orderSn := req.GetOrderSn()
	if orderSn == "" {
		return nil, status.Errorf(codes.InvalidArgument, "订单号不能为空")
	}
	if len(req.GetGoodsInfo()) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "参数错误")
	}
	goodsIDs := make([]int32, 0, len(req.GetGoodsInfo()))
	for _, g := range req.GetGoodsInfo() {
		if g.GetGoodsId() <= 0 || g.GetNum() <= 0 {
			return nil, status.Errorf(codes.InvalidArgument, "参数错误")
		}
		goodsIDs = append(goodsIDs, g.GetGoodsId())
	}
	goodsIDs = uniqueSortedIDs(goodsIDs)

	locks, err := s.lockGoods(ctx, goodsIDs, orderSn)
	if err != nil {
		return nil, err
	}
	defer unlockLocks(ctx, locks)

	details := make(model.GoodsDetailList, 0, len(req.GetGoodsInfo()))
	for _, g := range req.GetGoodsInfo() {
		details = append(details, model.GoodsDetail{GoodsID: g.GetGoodsId(), Num: g.GetNum()})
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record model.StockSellDetail
		err := tx.Where("order_sn = ?", orderSn).First(&record).Error
		if err == nil {
			switch record.Status {
			case 1:
				return nil
			case 2:
				return status.Errorf(codes.FailedPrecondition, "订单库存已归还，不能重复扣减")
			default:
				return status.Errorf(codes.Internal, "订单库存状态异常")
			}
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			zap.L().Error("query stock sell detail failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "查询库存扣减记录失败")
		}

		for _, g := range req.GetGoodsInfo() {
			res := tx.Model(&model.Stock{}).
				Where("goods_id = ? AND stocks >= ?", g.GetGoodsId(), g.GetNum()).
				Update("stocks", gorm.Expr("stocks - ?", g.GetNum()))
			if res.Error != nil {
				zap.L().Error("deduct stock failed", zap.String("order_sn", orderSn), zap.Int32("goods_id", g.GetGoodsId()), zap.Error(res.Error), tracing.WithTraceID(ctx))
				return status.Errorf(codes.Internal, "扣减库存失败")
			}
			if res.RowsAffected == 0 {
				var cnt int64
				if err := tx.Model(&model.Stock{}).Where("goods_id = ?", g.GetGoodsId()).Count(&cnt).Error; err != nil {
					zap.L().Error("count stock failed", zap.String("order_sn", orderSn), zap.Int32("goods_id", g.GetGoodsId()), zap.Error(err), tracing.WithTraceID(ctx))
					return status.Errorf(codes.Internal, "查询库存信息失败")
				}
				if cnt == 0 {
					return status.Errorf(codes.InvalidArgument, "没有库存信息")
				}
				return status.Errorf(codes.ResourceExhausted, "库存不足")
			}
		}

		sellDetail := model.StockSellDetail{
			OrderSn: orderSn,
			Status:  1,
			Detail:  details,
		}
		if err := tx.Create(&sellDetail).Error; err != nil {
			zap.L().Error("save stock sell detail failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "保存库存扣减记录失败")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	zap.L().Info("库存扣减成功", zap.String("order_sn", orderSn), zap.Any("detail", details), tracing.WithTraceID(ctx))
	return &emptypb.Empty{}, nil
}

// Reback 归还库存：按已扣减记录归还，按订单幂等。
func (s *InventoryServer) Reback(ctx context.Context, req *inventoryv1.SellInfo) (*emptypb.Empty, error) {
	orderSn := req.GetOrderSn()
	if orderSn == "" {
		return nil, status.Errorf(codes.InvalidArgument, "订单号不能为空")
	}

	var sellDetail model.StockSellDetail
	err := s.db.WithContext(ctx).Where("order_sn = ?", orderSn).First(&sellDetail).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Errorf(codes.FailedPrecondition, "没有库存扣减记录")
	}
	if err != nil {
		zap.L().Error("query stock sell detail failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
		return nil, status.Errorf(codes.Internal, "查询库存扣减记录失败")
	}
	if sellDetail.Status == 2 {
		return &emptypb.Empty{}, nil
	}

	goodsIDs := make([]int32, 0, len(sellDetail.Detail))
	for _, d := range sellDetail.Detail {
		goodsIDs = append(goodsIDs, d.GoodsID)
	}
	goodsIDs = uniqueSortedIDs(goodsIDs)

	locks, err := s.lockGoods(ctx, goodsIDs, orderSn)
	if err != nil {
		return nil, err
	}
	defer unlockLocks(ctx, locks)

	var rebackDetail model.GoodsDetailList
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.StockSellDetail
		err := tx.Where("order_sn = ?", orderSn).First(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return status.Errorf(codes.FailedPrecondition, "没有库存扣减记录")
		}
		if err != nil {
			zap.L().Error("query stock sell detail failed", zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "查询库存扣减记录失败")
		}
		if current.Status == 2 {
			return nil
		}

		for _, d := range current.Detail {
			res := tx.Model(&model.Stock{}).
				Where("goods_id = ?", d.GoodsID).
				Update("stocks", gorm.Expr("stocks + ?", d.Num))
			if res.Error != nil {
				zap.L().Error("reback stock failed", zap.String("order_sn", orderSn), zap.Int32("goods_id", d.GoodsID), zap.Error(res.Error), tracing.WithTraceID(ctx))
				return status.Errorf(codes.Internal, "归还库存失败")
			}
			if res.RowsAffected == 0 {
				return status.Errorf(codes.NotFound, "没有库存信息")
			}
		}

		res := tx.Model(&model.StockSellDetail{}).
			Where("order_sn = ? AND status = 1", orderSn).
			Update("status", 2)
		if res.Error != nil {
			zap.L().Error("update stock sell detail failed", zap.String("order_sn", orderSn), zap.Error(res.Error), tracing.WithTraceID(ctx))
			return status.Errorf(codes.Internal, "更新库存扣减记录失败")
		}
		rebackDetail = current.Detail
		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(rebackDetail) > 0 {
		zap.L().Info("库存归还成功", zap.String("order_sn", orderSn), zap.Any("detail", rebackDetail), tracing.WithTraceID(ctx))
	}
	return &emptypb.Empty{}, nil
}

// heldLock 记录已持有的库存锁及其 key，便于逆序释放与日志输出。
type heldLock struct {
	key   string
	mutex *redsync.Mutex
}

// lockGoods 按 goodsID 升序逐个加锁；任一步失败会逆序释放已持有的锁。
func (s *InventoryServer) lockGoods(ctx context.Context, goodsIDs []int32, orderSn string) ([]heldLock, error) {
	locks := make([]heldLock, 0, len(goodsIDs))
	for _, goodsID := range goodsIDs {
		key := lockKey(goodsID)
		zap.L().Info("抢锁开始", zap.String("lock", key), zap.String("order_sn", orderSn), tracing.WithTraceID(ctx))
		mutex := s.rs.NewMutex(key,
			redsync.WithExpiry(lockExpiry),
			redsync.WithTries(lockTries),
			redsync.WithRetryDelay(lockRetryDelay),
		)
		if err := mutex.Lock(); err != nil {
			zap.L().Warn("抢锁失败，放弃扣减", zap.String("lock", key), zap.String("order_sn", orderSn), zap.Error(err), tracing.WithTraceID(ctx))
			unlockLocks(ctx, locks)
			return nil, status.Errorf(codes.Internal, "获取库存锁失败")
		}
		zap.L().Info("抢锁成功", zap.String("lock", key), zap.String("order_sn", orderSn), tracing.WithTraceID(ctx))
		locks = append(locks, heldLock{key: key, mutex: mutex})
	}
	return locks, nil
}

// unlockLocks 逆序释放已持有的锁，仅失败时记录 Warn 日志。
func unlockLocks(ctx context.Context, locks []heldLock) {
	for i := len(locks) - 1; i >= 0; i-- {
		ok, err := locks[i].mutex.Unlock()
		if !ok || err != nil {
			zap.L().Warn("释放锁失败", zap.String("lock", locks[i].key), zap.Bool("ok", ok), zap.Error(err), tracing.WithTraceID(ctx))
		}
	}
}

func lockKey(goodsID int32) string {
	return fmt.Sprintf("inventory:goods:%d", goodsID)
}

func uniqueSortedIDs(ids []int32) []int32 {
	seen := make(map[int32]struct{}, len(ids))
	out := make([]int32, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}
