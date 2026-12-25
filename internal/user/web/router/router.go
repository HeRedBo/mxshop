package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/HeRedBo/mxshop/internal/user/web/handler"
	"github.com/HeRedBo/mxshop/internal/user/web/middleware"
	pkgmiddleware "github.com/HeRedBo/mxshop/pkg/middleware"
)

func New(h *handler.Handler, jwtKey []byte) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(pkgmiddleware.Cors())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	user := r.Group("/v1/user")
	{
		user.GET("/captcha", h.GetCaptcha)
		user.POST("/send_sms", h.SendSms)
		user.POST("/register", h.Register)
		user.POST("/pwd_login", h.PassWordLogin)
		user.GET("/list", middleware.JWTAuth(jwtKey), h.GetUserList)
	}

	return r
}
