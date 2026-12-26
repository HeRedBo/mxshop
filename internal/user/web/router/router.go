package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/user/web/controller"
	"github.com/HeRedBo/mxshop/internal/user/web/middleware"
	"github.com/HeRedBo/mxshop/pkg/metrics"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func New(ctrl *controller.Controller, jwtKey []byte, serviceName string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())
	r.Use(tracing.GinMiddleware(serviceName))
	r.Use(metrics.GinMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/metrics", metrics.Handler())

	user := r.Group("/v1/user")
	{
		user.GET("/captcha", ctrl.GetCaptcha)
		user.POST("/send_sms", ctrl.SendSms)
		user.POST("/register", ctrl.Register)
		user.POST("/pwd_login", ctrl.PassWordLogin)
		user.GET("/list", middleware.JWTAuth(jwtKey), ctrl.GetUserList)
	}

	return r
}
