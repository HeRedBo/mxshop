package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/order/web/handler"
	usermiddleware "github.com/HeRedBo/mxshop/internal/user/web/middleware"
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

	shopcarts := r.Group("/o/v1/shopcarts")
	{
		shopcarts.GET("", auth, h.CartList)
		shopcarts.POST("", auth, h.CartCreate)
		shopcarts.PATCH("/:id", auth, h.CartUpdate)
		shopcarts.DELETE("/:id", auth, h.CartDelete)
	}

	orders := r.Group("/o/v1/orders")
	{
		orders.GET("", auth, h.OrderList)
		orders.POST("", auth, h.OrderCreate)
		orders.GET("/:id", auth, h.OrderDetail)
	}

	r.POST("/o/v1/pay/alipay/notify", h.AlipayNotify)

	return r
}
