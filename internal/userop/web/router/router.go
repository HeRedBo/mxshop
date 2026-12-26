package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	usermiddleware "github.com/HeRedBo/mxshop/internal/user/web/middleware"
	"github.com/HeRedBo/mxshop/internal/userop/web/handler"
	"github.com/HeRedBo/mxshop/pkg/metrics"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func New(h *handler.Handler, jwtKey []byte, serviceName string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())
	r.Use(tracing.GinMiddleware(serviceName))
	r.Use(metrics.GinMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", metrics.Handler())

	auth := usermiddleware.JWTAuth(jwtKey)

	userfavs := r.Group("/up/v1/userfavs")
	{
		userfavs.GET("", auth, h.UserFavList)
		userfavs.POST("", auth, h.UserFavCreate)
		userfavs.GET("/:id", auth, h.UserFavDetail)
		userfavs.DELETE("/:id", auth, h.UserFavDelete)
	}

	address := r.Group("/up/v1/address")
	{
		address.GET("", auth, h.AddressList)
		address.POST("", auth, h.AddressCreate)
		address.PUT("/:id", auth, h.AddressUpdate)
		address.DELETE("/:id", auth, h.AddressDelete)
	}

	message := r.Group("/up/v1/message")
	{
		message.GET("", auth, h.MessageList)
		message.POST("", auth, h.MessageCreate)
	}

	return r
}
