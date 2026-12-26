//go:build wireinject
// +build wireinject

package main

import (
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
	"github.com/google/wire"
	"github.com/hashicorp/consul/api"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/srv/controller"
	"github.com/HeRedBo/mxshop/internal/user/srv/data"
	"github.com/HeRedBo/mxshop/internal/user/srv/domain"
	"github.com/HeRedBo/mxshop/internal/user/srv/service"
	"github.com/HeRedBo/mxshop/pkg/app"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type consulRegistration struct {
	client    *api.Client
	serviceID string
}

func provideDB(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.MySQL.User, cfg.MySQL.Password, cfg.MySQL.Host, cfg.MySQL.Port, cfg.MySQL.DB)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&domain.User{}); err != nil {
		return nil, err
	}
	return db, nil
}

func provideGRPCServer(cfg *config.Config, srv userv1.UserServer) (*app.GRPCServer, error) {
	lis, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port))
	if err != nil {
		return nil, err
	}
	s := grpc.NewServer(tracing.GRPCServerOption())
	userv1.RegisterUserServer(s, srv)
	return app.NewGRPCServer("grpc", s, lis), nil
}

func provideConsul(cfg *config.Config) (*consulRegistration, error) {
	serviceID := uuid.NewString()
	client, err := registry.Register(cfg.Consul.Address, registry.Service{
		Name:    cfg.Name,
		ID:      serviceID,
		Address: cfg.Server.AdvertiseAddr,
		Port:    cfg.Server.Port,
		Tags:    []string{"mxshop", "user", "srv"},
	})
	if err != nil {
		return nil, err
	}
	return &consulRegistration{client: client, serviceID: serviceID}, nil
}

func provideApp(cfg *config.Config, db *gorm.DB, grpcSrv *app.GRPCServer, reg *consulRegistration, shutdownTracing func(context.Context) error) (*app.App, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	return app.New(cfg.Name,
		app.WithEnv(cfg.Env),
		app.WithServer(grpcSrv),
		app.WithPreStop(func(ctx context.Context) error { return registry.Deregister(reg.client, reg.serviceID) }),
		app.WithPostStop(func(ctx context.Context) error { return sqlDB.Close() }),
		app.WithPostStop(shutdownTracing),
		app.WithLogFields(zap.String("registry", fmt.Sprintf("%s:%d", cfg.Server.AdvertiseAddr, cfg.Server.Port))),
	), nil
}

func initApp(cfg *config.Config, shutdownTracing func(context.Context) error) (*app.App, error) {
	wire.Build(
		data.ProviderSet,
		service.ProviderSet,
		controller.ProviderSet,
		provideDB,
		provideGRPCServer,
		provideConsul,
		provideApp,
	)
	return nil, nil
}
