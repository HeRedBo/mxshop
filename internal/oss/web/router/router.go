package router

import (
	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/oss/web/handler"
	"github.com/HeRedBo/mxshop/pkg/metrics"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func New(h *handler.Handler, serviceName string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())
	r.Use(tracing.GinMiddleware(serviceName))
	r.Use(metrics.GinMiddleware())

	r.GET("/healthz", h.Health)
	r.GET("/metrics", metrics.Handler())

	oss := r.Group("/oss/v1/oss")
	{
		oss.GET("/token", h.Token)
		oss.POST("/callback", h.Callback)
	}

	return r
}
