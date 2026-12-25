package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	usermiddleware "github.com/HeRedBo/mxshop/internal/user/web/middleware"
)

// IsAdminAuth 校验当前登录用户是否为管理员（AuthorityId == 2）。
func IsAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := c.Get("claims")
		if !ok {
			c.JSON(http.StatusForbidden, gin.H{"msg": "无权限"})
			c.Abort()
			return
		}
		claims, ok := raw.(*usermiddleware.Claims)
		if !ok || claims == nil || claims.AuthorityId != 2 {
			c.JSON(http.StatusForbidden, gin.H{"msg": "无权限"})
			c.Abort()
			return
		}
		c.Next()
	}
}
