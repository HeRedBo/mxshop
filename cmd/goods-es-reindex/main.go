package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/HeRedBo/mxshop/internal/goods/srv/search"
	"github.com/HeRedBo/mxshop/pkg/config"
	"github.com/HeRedBo/mxshop/pkg/logger"
)

func main() {
	cfg, err := config.Load("goods-srv")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := logger.Init(cfg.Env); err != nil {
		log.Fatalf("init logger: %v", err)
	}
	defer func() {
		_ = zap.L().Sync()
	}()

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.MySQL.User, cfg.MySQL.Password, cfg.MySQL.Host, cfg.MySQL.Port, cfg.MySQL.DB)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		zap.L().Fatal("connect mysql failed", zap.Error(err))
	}

	esClient, err := search.New(cfg.Es)
	if err != nil {
		zap.L().Fatal("init elasticsearch failed", zap.Error(err))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := esClient.EnsureIndex(ctx); err != nil {
		zap.L().Fatal("ensure elasticsearch index failed", zap.Error(err))
	}

	indexed, failed, err := esClient.ReindexAll(ctx, db)
	if err != nil {
		zap.L().Fatal("ES 全量导入失败",
			zap.String("index", esClient.Index()),
			zap.Int("indexed", indexed),
			zap.Int("failed", failed),
			zap.Error(err),
		)
	}
	zap.L().Info("ES 全量导入完成",
		zap.String("index", esClient.Index()),
		zap.Int("indexed", indexed),
		zap.Int("failed", failed),
	)
	if failed > 0 {
		zap.L().Fatal("ES 全量导入存在失败项",
			zap.String("index", esClient.Index()),
			zap.Int("indexed", indexed),
			zap.Int("failed", failed),
		)
	}
}
