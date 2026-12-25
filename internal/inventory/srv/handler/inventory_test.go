package handler

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-redsync/redsync/v4"
	goredisv9 "github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	inventoryv1 "github.com/HeRedBo/mxshop/api/proto/inventory/v1"
	"github.com/HeRedBo/mxshop/internal/inventory/srv/model"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
)

const (
	testGoodsID     int32 = 990001
	lockTestGoodsID int32 = 999002
	testOrderSnLike       = "TEST-CONC-%"
	testCleanupSQL        = "DELETE FROM stocks WHERE goods_id IN (990001, 999002)"
)

var (
	testDB  *gorm.DB
	testRDB *redis.Client
	testSrv *InventoryServer
)

func TestMain(m *testing.M) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		log.Fatalf("resolve repo root: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		log.Fatalf("chdir repo root: %v", err)
	}

	cfg, err := config.Load("inventory-srv")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := logger.Init("dev"); err != nil {
		log.Fatalf("init logger: %v", err)
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.MySQL.User, cfg.MySQL.Password, cfg.MySQL.Host, cfg.MySQL.Port, cfg.MySQL.DB)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect mysql: %v", err)
	}
	if err := db.AutoMigrate(&model.Stock{}, &model.StockSellDetail{}); err != nil {
		log.Fatalf("auto migrate: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		log.Fatalf("connect redis: %v", err)
	}

	rs := redsync.New(goredisv9.NewPool(rdb))
	testDB = db
	testRDB = rdb
	testSrv = NewInventoryServer(db, rs)

	code := m.Run()

	cleanupTestData()
	_ = rdb.Close()
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
	os.Exit(code)
}

func cleanupTestData() {
	if err := testDB.Exec("DELETE FROM stockselldetails WHERE order_sn LIKE ?", testOrderSnLike).Error; err != nil {
		log.Printf("clean stockselldetails failed: %v", err)
	}
	if err := testDB.Exec(testCleanupSQL).Error; err != nil {
		log.Printf("clean stocks failed: %v", err)
	}
}

func cleanTestData(t *testing.T) {
	t.Helper()
	if err := testDB.Exec("DELETE FROM stockselldetails WHERE order_sn LIKE ?", testOrderSnLike).Error; err != nil {
		t.Fatalf("clean stockselldetails: %v", err)
	}
	if err := testDB.Exec(testCleanupSQL).Error; err != nil {
		t.Fatalf("clean stocks: %v", err)
	}
}

func TestSellConcurrent(t *testing.T) {
	cleanTestData(t)
	defer cleanupTestData()

	const (
		initialStock = int32(50)
		workers      = 100
	)
	mustSetInv(t, testGoodsID, initialStock)

	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			_, err := testSrv.Sell(context.Background(), sellReq(fmt.Sprintf("TEST-CONC-%d", idx), testGoodsID, 1))
			errs[idx] = err
		}(i)
	}
	wg.Wait()

	var success, insufficient, lockFailed, other int
	otherMsgs := make([]string, 0)
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		st, ok := status.FromError(err)
		if !ok {
			other++
			otherMsgs = append(otherMsgs, err.Error())
			continue
		}
		switch st.Code() {
		case codes.ResourceExhausted:
			insufficient++
		case codes.Internal:
			if strings.Contains(st.Message(), "获取库存锁失败") {
				lockFailed++
			} else {
				other++
				otherMsgs = append(otherMsgs, st.Message())
			}
		default:
			other++
			otherMsgs = append(otherMsgs, fmt.Sprintf("%s: %s", st.Code(), st.Message()))
		}
	}

	t.Logf("并发 Sell 统计: 总数=%d 成功=%d 库存不足=%d 锁失败=%d 其他=%d",
		workers, success, insufficient, lockFailed, other)
	if other > 0 {
		t.Logf("其他错误: %v", otherMsgs)
	}

	if success+insufficient+lockFailed+other != workers {
		t.Fatalf("分类计数之和 %d != %d", success+insufficient+lockFailed+other, workers)
	}
	if success > int(initialStock) {
		t.Fatalf("成功扣减数 %d 超过初始库存 %d", success, initialStock)
	}
	if other != 0 {
		t.Fatalf("存在 %d 个未预期错误: %v", other, otherMsgs)
	}

	wantStock := initialStock - int32(success)
	detail := mustInvDetail(t, testGoodsID)
	if detail.GetNum() != wantStock {
		t.Fatalf("InvDetail 最终库存 = %d, want %d", detail.GetNum(), wantStock)
	}
	if detail.GetNum() < 0 {
		t.Fatalf("最终库存为负数: %d", detail.GetNum())
	}
	dbFinal := dbStock(t, testGoodsID)
	if dbFinal != wantStock || dbFinal < 0 {
		t.Fatalf("DB 最终库存 = %d, want %d (且不为负)", dbFinal, wantStock)
	}
	t.Logf("最终库存: InvDetail=%d DB=%d (期望 %d)", detail.GetNum(), dbFinal, wantStock)
}

func TestSellIdempotent(t *testing.T) {
	cleanTestData(t)
	defer cleanupTestData()

	mustSetInv(t, testGoodsID, 10)

	// 首次扣减 3，库存 10 -> 7
	if _, err := testSrv.Sell(context.Background(), sellReq("TEST-CONC-IDEM-1", testGoodsID, 3)); err != nil {
		t.Fatalf("Sell IDEM-1 首次: %v", err)
	}
	assertStock(t, testGoodsID, 7)

	// 同 orderSn 重复扣减：幂等成功，库存不变
	if _, err := testSrv.Sell(context.Background(), sellReq("TEST-CONC-IDEM-1", testGoodsID, 3)); err != nil {
		t.Fatalf("Sell IDEM-1 幂等重复: %v", err)
	}
	assertStock(t, testGoodsID, 7)

	// 归还：库存 7 -> 10
	if _, err := testSrv.Reback(context.Background(), &inventoryv1.SellInfo{OrderSn: "TEST-CONC-IDEM-1"}); err != nil {
		t.Fatalf("Reback IDEM-1: %v", err)
	}
	assertStock(t, testGoodsID, 10)

	// 重复归还：幂等成功，库存不变
	if _, err := testSrv.Reback(context.Background(), &inventoryv1.SellInfo{OrderSn: "TEST-CONC-IDEM-1"}); err != nil {
		t.Fatalf("Reback IDEM-1 幂等重复: %v", err)
	}
	assertStock(t, testGoodsID, 10)

	// 归还未扣减过的订单：FailedPrecondition，库存不变
	if _, err := testSrv.Reback(context.Background(), &inventoryv1.SellInfo{OrderSn: "TEST-CONC-NOPE"}); err == nil {
		t.Fatalf("Reback NOPE 应该失败")
	} else if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Reback NOPE code = %v, want %v", status.Code(err), codes.FailedPrecondition)
	}
	assertStock(t, testGoodsID, 10)

	// 扣 5 -> 归还 -> 同订单再扣：FailedPrecondition
	if _, err := testSrv.Sell(context.Background(), sellReq("TEST-CONC-IDEM-2", testGoodsID, 5)); err != nil {
		t.Fatalf("Sell IDEM-2: %v", err)
	}
	assertStock(t, testGoodsID, 5)
	if _, err := testSrv.Reback(context.Background(), &inventoryv1.SellInfo{OrderSn: "TEST-CONC-IDEM-2"}); err != nil {
		t.Fatalf("Reback IDEM-2: %v", err)
	}
	assertStock(t, testGoodsID, 10)
	if _, err := testSrv.Sell(context.Background(), sellReq("TEST-CONC-IDEM-2", testGoodsID, 5)); err == nil {
		t.Fatalf("Sell IDEM-2 归还后重复扣减应该失败")
	} else if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Sell IDEM-2 code = %v, want %v", status.Code(err), codes.FailedPrecondition)
	}
	assertStock(t, testGoodsID, 10)
}

func TestSellLockGiveUp(t *testing.T) {
	cleanTestData(t)
	defer cleanupTestData()

	mustSetInv(t, lockTestGoodsID, 5)

	key := lockKey(lockTestGoodsID)
	otherRS := redsync.New(goredisv9.NewPool(testRDB))
	external := otherRS.NewMutex(key, redsync.WithExpiry(10*time.Second))
	if err := external.Lock(); err != nil {
		t.Fatalf("外部实例加锁失败: %v", err)
	}
	released := false
	defer func() {
		if !released {
			_, _ = external.Unlock()
		}
	}()

	start := time.Now()
	_, err := testSrv.Sell(context.Background(), sellReq("TEST-CONC-LOCK-1", lockTestGoodsID, 1))
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("外部实例持有锁时 Sell 应该失败")
	}
	if status.Code(err) != codes.Internal || !strings.Contains(status.Convert(err).Message(), "获取库存锁失败") {
		t.Fatalf("Sell 错误 = %v, want Internal 且消息含「获取库存锁失败」", err)
	}
	t.Logf("锁被占用时 Sell 约 %v 后放弃: %v", elapsed, err)

	ok, unlockErr := external.Unlock()
	if !ok || unlockErr != nil {
		t.Fatalf("释放外部锁失败: ok=%v err=%v", ok, unlockErr)
	}
	released = true

	assertStock(t, lockTestGoodsID, 5)
	t.Logf("释放外部锁后库存仍为 5（未扣减）")
}

func mustSetInv(t *testing.T, goodsID, num int32) {
	t.Helper()
	if _, err := testSrv.SetInv(context.Background(), &inventoryv1.GoodsInvInfo{GoodsId: goodsID, Num: num}); err != nil {
		t.Fatalf("SetInv(%d, %d): %v", goodsID, num, err)
	}
}

func mustInvDetail(t *testing.T, goodsID int32) *inventoryv1.GoodsInvInfo {
	t.Helper()
	detail, err := testSrv.InvDetail(context.Background(), &inventoryv1.GoodsInvInfo{GoodsId: goodsID})
	if err != nil {
		t.Fatalf("InvDetail(%d): %v", goodsID, err)
	}
	return detail
}

func assertStock(t *testing.T, goodsID, want int32) {
	t.Helper()
	got := mustInvDetail(t, goodsID).GetNum()
	if got != want {
		t.Fatalf("库存 goods_id=%d = %d, want %d", goodsID, got, want)
	}
}

func dbStock(t *testing.T, goodsID int32) int32 {
	t.Helper()
	var stocks int32
	row := testDB.Raw("SELECT stocks FROM stocks WHERE goods_id = ?", goodsID).Row()
	if err := row.Scan(&stocks); err != nil {
		t.Fatalf("查询 DB 库存失败: %v", err)
	}
	return stocks
}

func sellReq(orderSn string, goodsID, num int32) *inventoryv1.SellInfo {
	return &inventoryv1.SellInfo{
		OrderSn: orderSn,
		GoodsInfo: []*inventoryv1.GoodsInvInfo{
			{GoodsId: goodsID, Num: num},
		},
	}
}
