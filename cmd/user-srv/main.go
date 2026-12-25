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
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/srv/handler"
	"github.com/HeRedBo/mxshop/internal/user/srv/model"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func main() {
	cfg, err := config.Load("user-srv")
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
	if err := db.AutoMigrate(&model.User{}); err != nil {
		zap.L().Fatal("auto migrate failed", zap.Error(err))
	}

	listenAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		zap.L().Fatal("listen failed", zap.String("addr", listenAddr), zap.Error(err))
	}

	s := grpc.NewServer(tracing.GRPCServerOption())
	userv1.RegisterUserServer(s, handler.NewUserServer(db))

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
		Tags:    []string{"mxshop", "user", "srv"},
	})
	if err != nil {
		zap.L().Fatal("register consul failed", zap.Error(err))
	}

	zap.L().Info("user-srv started",
		zap.String("listen", listenAddr),
		zap.String("registry", fmt.Sprintf("%s:%d", cfg.Server.AdvertiseAddr, cfg.Server.Port)),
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
	traceCtx, traceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer traceCancel()
	if err := shutdownTracing(traceCtx); err != nil {
		zap.L().Error("shutdown tracing failed", zap.Error(err))
	}
	zap.L().Info("user-srv 已退出")
}
