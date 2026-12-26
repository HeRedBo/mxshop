package ratelimit

import (
	"net/http"

	"github.com/alibaba/sentinel-golang/api"
	"github.com/alibaba/sentinel-golang/core/base"
	"github.com/alibaba/sentinel-golang/core/config"
	"github.com/alibaba/sentinel-golang/core/flow"
	"github.com/gin-gonic/gin"
)

// Init 初始化 Sentinel 并加载默认限流规则（goods-list 5 次/秒）。
func Init(appName string) error {
	conf := config.NewDefaultConfig()
	conf.Sentinel.App.Name = appName
	conf.Sentinel.Log.Dir = "tmp/sentinel/log"
	if err := api.InitWithConfig(conf); err != nil {
		return err
	}
	_, err := flow.LoadRules([]*flow.Rule{
		{
			Resource:               "goods-list",
			TokenCalculateStrategy: flow.Direct,
			ControlBehavior:        flow.Reject,
			Threshold:              5,
			StatIntervalInMs:       1000,
		},
	})
	return err
}

// GinMiddleware 返回按 resource 限流的 gin 中间件，触发限流时返回 429。
func GinMiddleware(resource string) gin.HandlerFunc {
	return func(c *gin.Context) {
		entry, blockErr := api.Entry(resource, api.WithTrafficType(base.Inbound), api.WithResourceType(base.ResTypeWeb))
		if blockErr != nil {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"msg": "请求过于频繁，请稍后重试"})
			return
		}
		defer entry.Exit()
		c.Next()
	}
}
