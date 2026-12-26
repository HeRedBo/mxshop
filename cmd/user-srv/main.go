package main

import (
	"log"

	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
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

	a, err := initApp(cfg, shutdownTracing)
	if err != nil {
		zap.L().Fatal("init user-srv failed", zap.Error(err))
	}
	if err := a.Run(); err != nil {
		zap.L().Fatal("run user-srv failed", zap.Error(err))
	}
}
