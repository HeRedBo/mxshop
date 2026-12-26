package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	inventoryv1 "github.com/HeRedBo/mxshop/api/proto/inventory/v1"
	orderv1 "github.com/HeRedBo/mxshop/api/proto/order/v1"
	"github.com/HeRedBo/mxshop/internal/order/srv/handler"
	"github.com/HeRedBo/mxshop/internal/order/srv/model"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func main() {
	cfg, err := config.Load("order-srv")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := logger.Init(cfg.Env); err != nil {
		log.Fatalf("init logger: %v", err)
	}

	shutdownTracing, err := tracing.Init(cfg.Name, cfg.Tracing)
	if err != nil {
		zap.L().Fatal("init tracing failed", zap.Error(err))
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.MySQL.User, cfg.MySQL.Password, cfg.MySQL.Host, cfg.MySQL.Port, cfg.MySQL.DB)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		zap.L().Fatal("connect mysql failed", zap.Error(err))
	}
	if err := db.AutoMigrate(&model.OrderInfo{}, &model.OrderGoods{}); err != nil {
		zap.L().Fatal("auto migrate failed", zap.Error(err))
	}

	redisAddr := fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)
	rdb := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer pingCancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		zap.L().Fatal("connect redis failed", zap.String("addr", redisAddr), zap.Error(err))
	}

	goodsAddr, err := registry.Discover(cfg.Consul.Address, cfg.GoodsSrv.Name)
	if err != nil {
		zap.L().Fatal("discover goods-srv failed", zap.String("service", cfg.GoodsSrv.Name), zap.Error(err))
	}
	goodsConn, err := grpc.NewClient(goodsAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		zap.L().Fatal("connect goods-srv failed", zap.String("addr", goodsAddr), zap.Error(err))
	}
	goodsClient := goodsv1.NewGoodsClient(goodsConn)

	inventoryAddr, err := registry.Discover(cfg.Consul.Address, cfg.InventorySrv.Name)
	if err != nil {
		zap.L().Fatal("discover inventory-srv failed", zap.String("service", cfg.InventorySrv.Name), zap.Error(err))
	}
	inventoryConn, err := grpc.NewClient(inventoryAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		zap.L().Fatal("connect inventory-srv failed", zap.String("addr", inventoryAddr), zap.Error(err))
	}
	inventoryClient := inventoryv1.NewInventoryClient(inventoryConn)

	listenAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		zap.L().Fatal("listen failed", zap.String("addr", listenAddr), zap.Error(err))
	}

	s := grpc.NewServer(tracing.GRPCServerOption())
	orderv1.RegisterOrderServer(s, handler.NewOrderServer(db, rdb, goodsClient, inventoryClient))

	hs := health.NewServer()
	grpc_health_v1.RegisterHealthServer(s, hs)
	hs.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	reflection.Register(s)

	serviceID := uuid.NewString()
	client, err := registry.Register(cfg.Consul.Address, registry.Service{
		Name:    cfg.Name,
		ID:      serviceID,
		Address: cfg.Server.AdvertiseAddr,
		Port:    cfg.Server.Port,
		Tags:    []string{"mxshop", "order", "srv"},
	})
	if err != nil {
		zap.L().Fatal("register consul failed", zap.Error(err))
	}

	zap.L().Info("order-srv started",
		zap.String("listen", listenAddr),
		zap.String("registry", fmt.Sprintf("%s:%d", cfg.Server.AdvertiseAddr, cfg.Server.Port)),
		zap.String("redis", redisAddr),
		zap.String("goods_srv", goodsAddr),
		zap.String("inventory_srv", inventoryAddr),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := s.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			zap.L().Error("grpc serve failed", zap.Error(err))
		}
	}()

	<-ctx.Done()
	zap.L().Info("收到退出信号")
	if err := registry.Deregister(client, serviceID); err != nil {
		zap.L().Error("deregister consul failed", zap.Error(err))
	}
	hs.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	s.GracefulStop()
	if err := goodsConn.Close(); err != nil {
		zap.L().Error("close goods-srv conn failed", zap.Error(err))
	}
	if err := inventoryConn.Close(); err != nil {
		zap.L().Error("close inventory-srv conn failed", zap.Error(err))
	}
	if err := rdb.Close(); err != nil {
		zap.L().Error("close redis failed", zap.Error(err))
	}
	traceCtx, traceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer traceCancel()
	if err := shutdownTracing(traceCtx); err != nil {
		zap.L().Error("shutdown tracing failed", zap.Error(err))
	}
	zap.L().Info("order-srv 已退出")
}
