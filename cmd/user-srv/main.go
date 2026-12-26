package main

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/srv/handler"
	"github.com/HeRedBo/mxshop/internal/user/srv/model"
	"github.com/HeRedBo/mxshop/pkg/app"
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

	a := app.New(cfg.Name,
		app.WithEnv(cfg.Env),
		app.WithServer(app.NewGRPCServer("grpc", s, lis)),
		app.WithPreStop(func(ctx context.Context) error { return registry.Deregister(client, serviceID) }),
		app.WithPostStop(func(ctx context.Context) error {
			sqlDB, err := db.DB()
			if err != nil {
				return err
			}
			return sqlDB.Close()
		}),
		app.WithPostStop(shutdownTracing),
		app.WithLogFields(zap.String("registry", fmt.Sprintf("%s:%d", cfg.Server.AdvertiseAddr, cfg.Server.Port))),
	)
	if err := a.Run(); err != nil {
		zap.L().Fatal("run user-srv failed", zap.Error(err))
	}
}
