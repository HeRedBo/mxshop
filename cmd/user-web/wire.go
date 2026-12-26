//go:build wireinject
// +build wireinject

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/google/wire"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/web/controller"
	"github.com/HeRedBo/mxshop/internal/user/web/data"
	"github.com/HeRedBo/mxshop/internal/user/web/router"
	"github.com/HeRedBo/mxshop/internal/user/web/service"
	"github.com/HeRedBo/mxshop/pkg/app"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func provideRedis(cfg *config.Config) (*redis.Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     net.JoinHostPort(cfg.Redis.Host, strconv.Itoa(cfg.Redis.Port)),
		Password: cfg.Redis.Password,
	})
	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	err := rdb.Ping(pingCtx).Err()
	cancel()
	if err != nil {
		return nil, err
	}
	return rdb, nil
}

type userConn struct {
	conn *grpc.ClientConn
	addr string
}

func provideUserConn(cfg *config.Config) (*userConn, error) {
	addr, err := registry.Discover(cfg.Consul.Address, cfg.UserSrv.Name)
	if err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		return nil, err
	}
	return &userConn{conn: conn, addr: addr}, nil
}

func provideUserClient(uc *userConn) userv1.UserClient {
	return userv1.NewUserClient(uc.conn)
}

func provideJWTKey(cfg *config.Config) controller.JWTKey {
	return controller.JWTKey(cfg.JWT.Key)
}

func provideHTTPServer(cfg *config.Config, ctrl *controller.Controller, key controller.JWTKey) *app.HTTPServer {
	r := router.New(ctrl, []byte(key), cfg.Name)
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return app.NewHTTPServer("http", srv, cfg.Env)
}

func provideApp(cfg *config.Config, srv *app.HTTPServer, uc *userConn, rdb *redis.Client, shutdownTracing func(context.Context) error) *app.App {
	return app.New(cfg.Name,
		app.WithEnv(cfg.Env),
		app.WithServer(srv),
		app.WithPostStop(func(ctx context.Context) error { return uc.conn.Close() }),
		app.WithPostStop(func(ctx context.Context) error { return rdb.Close() }),
		app.WithPostStop(shutdownTracing),
		app.WithLogFields(zap.String("user_srv", uc.addr)),
	)
}

func initApp(cfg *config.Config, shutdownTracing func(context.Context) error) (*app.App, error) {
	wire.Build(
		data.ProviderSet,
		service.ProviderSet,
		controller.ProviderSet,
		provideRedis,
		provideUserConn,
		provideUserClient,
		provideJWTKey,
		provideHTTPServer,
		provideApp,
	)
	return nil, nil
}
