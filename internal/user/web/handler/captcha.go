package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mojocn/base64Captcha"
	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/pkg/tracing"
)

var captchaStore = base64Captcha.DefaultMemStore

func (h *Handler) GetCaptcha(c *gin.Context) {
	driver := base64Captcha.NewDriverDigit(80, 240, 5, 0.7, 80)
	cp := base64Captcha.NewCaptcha(driver, captchaStore)
	id, b64s, answer, err := cp.Generate()
	if err != nil {
		zap.L().Error("generate captcha failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成验证码错误"})
		return
	}
	zap.L().Debug("captcha generated", zap.String("id", id), zap.String("answer", answer), tracing.WithTraceID(c.Request.Context()))
	c.JSON(http.StatusOK, gin.H{
		"captchaId": id,
		"picPath":   b64s,
	})
}
