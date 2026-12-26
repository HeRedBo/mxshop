package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/web/handler"
	"github.com/HeRedBo/mxshop/internal/user/web/router"
	"github.com/HeRedBo/mxshop/internal/user/web/validator"
	"github.com/HeRedBo/mxshop/pkg/app"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func main() {
	cfg, err := config.Load("user-web")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := logger.Init(cfg.Env); err != nil {
		log.Fatalf("init logger: %v", err)
	}
	defer zap.L().Sync()

	shutdownTracing, err := tracing.Init(cfg.Name, cfg.Tracing)
	if err != nil {
		zap.L().Fatal("init tracing failed", zap.Error(err))
	}

	if err := validator.Init(); err != nil {
		zap.L().Fatal("init validator failed", zap.Error(err))
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:     net.JoinHostPort(cfg.Redis.Host, strconv.Itoa(cfg.Redis.Port)),
		Password: cfg.Redis.Password,
	})
	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	err = rdb.Ping(pingCtx).Err()
	cancel()
	if err != nil {
		zap.L().Fatal("connect redis failed", zap.Error(err))
	}

	addr, err := registry.Discover(cfg.Consul.Address, cfg.UserSrv.Name)
	if err != nil {
		zap.L().Fatal("discover user-srv failed", zap.Error(err))
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		zap.L().Fatal("connect user-srv failed", zap.Error(err))
	}
	userClient := userv1.NewUserClient(conn)

	h := handler.New(userClient, rdb, []byte(cfg.JWT.Key))
	r := router.New(h, []byte(cfg.JWT.Key), cfg.Name)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	a := app.New(cfg.Name,
		app.WithEnv(cfg.Env),
		app.WithServer(app.NewHTTPServer("http", srv, cfg.Env)),
		app.WithPostStop(func(ctx context.Context) error { return conn.Close() }),
		app.WithPostStop(func(ctx context.Context) error { return rdb.Close() }),
		app.WithPostStop(shutdownTracing),
		app.WithLogFields(zap.String("user_srv", addr)),
	)
	if err := a.Run(); err != nil {
		zap.L().Fatal("run user-web failed", zap.Error(err))
	}
}
