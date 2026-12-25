package router

import (
	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/oss/web/handler"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
)

func New(h *handler.Handler) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())

	r.GET("/healthz", h.Health)

	oss := r.Group("/oss/v1/oss")
	{
		oss.GET("/token", h.Token)
		oss.POST("/callback", h.Callback)
	}

	return r
}
