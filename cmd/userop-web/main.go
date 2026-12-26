package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	uservalidator "github.com/HeRedBo/mxshop/internal/user/web/validator"
	"github.com/HeRedBo/mxshop/internal/userop/web/handler"
	"github.com/HeRedBo/mxshop/internal/userop/web/router"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
	"github.com/HeRedBo/mxshop/pkg/registry"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func main() {
	cfg, err := config.Load("userop-web")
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

	if err := uservalidator.Init(); err != nil {
		zap.L().Fatal("init validator failed", zap.Error(err))
	}

	useropAddr, err := registry.Discover(cfg.Consul.Address, cfg.UseropSrv.Name)
	if err != nil {
		zap.L().Fatal("discover userop-srv failed", zap.Error(err))
	}
	useropConn, err := grpc.NewClient(useropAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		zap.L().Fatal("connect userop-srv failed", zap.Error(err))
	}
	useropClient := useropv1.NewUserOpClient(useropConn)

	goodsAddr, err := registry.Discover(cfg.Consul.Address, cfg.GoodsSrv.Name)
	if err != nil {
		zap.L().Fatal("discover goods-srv failed", zap.Error(err))
	}
	goodsConn, err := grpc.NewClient(goodsAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), tracing.GRPCClientOption())
	if err != nil {
		zap.L().Fatal("connect goods-srv failed", zap.Error(err))
	}
	goodsClient := goodsv1.NewGoodsClient(goodsConn)

	h := handler.New(useropClient, goodsClient)
	r := router.New(h, []byte(cfg.JWT.Key), cfg.Name)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	zap.L().Info("userop-web started",
		zap.String("listen", srv.Addr),
		zap.String("userop_srv", useropAddr),
		zap.String("goods_srv", goodsAddr),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		zap.L().Fatal("http server failed", zap.Error(err))
	case <-ctx.Done():
	}

	zap.L().Info("收到退出信号")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		zap.L().Error("shutdown server failed", zap.Error(err))
	}
	if err := useropConn.Close(); err != nil {
		zap.L().Error("close userop-srv conn failed", zap.Error(err))
	}
	if err := goodsConn.Close(); err != nil {
		zap.L().Error("close goods-srv conn failed", zap.Error(err))
	}
	traceCtx, traceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer traceCancel()
	if err := shutdownTracing(traceCtx); err != nil {
		zap.L().Error("shutdown tracing failed", zap.Error(err))
	}
	zap.L().Info("userop-web 已退出")
}
