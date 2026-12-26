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

	"github.com/HeRedBo/mxshop/internal/oss/web/handler"
	"github.com/HeRedBo/mxshop/internal/oss/web/provider"
	"github.com/HeRedBo/mxshop/internal/oss/web/router"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

const defaultProviderName = "aliyun"

func main() {
	cfg, err := config.Load("oss-web")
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

	defaultProvider := cfg.OSS.Provider
	if defaultProvider == "" {
		defaultProvider = defaultProviderName
	}

	provider.Register(provider.NewAliyun())

	signers := make(map[string]provider.Signer)
	creds := make(map[string]provider.Credentials, len(cfg.OSS.Providers))
	for name, p := range cfg.OSS.Providers {
		if p.AccessKeyID == "" || p.AccessKeySecret == "" || p.Host == "" {
			zap.L().Warn("oss provider config incomplete", zap.String("provider", name))
		}
		signer, ok := provider.Get(name)
		if !ok {
			zap.L().Warn("oss provider not supported", zap.String("provider", name))
			continue
		}
		signers[name] = signer
		creds[name] = provider.Credentials{
			AccessKeyID:     p.AccessKeyID,
			AccessKeySecret: p.AccessKeySecret,
			Host:            p.Host,
			UploadDir:       p.UploadDir,
			CallbackURL:     p.CallbackURL,
			ExpireSeconds:   p.ExpireSeconds,
		}
	}
	if _, ok := signers[defaultProvider]; !ok {
		if signer, ok := provider.Get(defaultProvider); ok {
			signers[defaultProvider] = signer
		}
	}
	if _, ok := creds[defaultProvider]; !ok {
		zap.L().Warn("default oss provider config not found", zap.String("provider", defaultProvider))
	}

	h := handler.New(signers, creds, defaultProvider)
	r := router.New(h, cfg.Name)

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

	zap.L().Info("oss-web started", zap.String("listen", srv.Addr), zap.String("default_provider", defaultProvider))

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
	traceCtx, traceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer traceCancel()
	if err := shutdownTracing(traceCtx); err != nil {
		zap.L().Error("shutdown tracing failed", zap.Error(err))
	}
	zap.L().Info("oss-web 已退出")
}
