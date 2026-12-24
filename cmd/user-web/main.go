package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
)

func main() {
	cfg, err := config.Load("user-web")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	if err := logger.Init(cfg.Env); err != nil {
		log.Fatalf("init logger: %v", err)
	}

	r := gin.New()
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	zap.L().Info("user-web started", zap.Int("port", cfg.Server.Port))
	if err := r.Run(fmt.Sprintf(":%d", cfg.Server.Port)); err != nil {
		zap.L().Fatal("server exited", zap.Error(err))
	}
}
