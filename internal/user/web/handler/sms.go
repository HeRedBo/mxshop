package handler

import (
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/internal/user/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

const smsCodeTTL = 5 * time.Minute

func (h *Handler) SendSms(c *gin.Context) {
	var form forms.SendSmsForm
	if err := c.ShouldBind(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	code := make([]byte, 6)
	for i := range code {
		code[i] = byte('0' + rand.IntN(10))
	}

	if err := h.rdb.Set(c.Request.Context(), form.Mobile, string(code), smsCodeTTL).Err(); err != nil {
		zap.L().Error("save sms code failed", zap.String("mobile", form.Mobile), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "发送失败"})
		return
	}

	zap.L().Info("mock sms code", zap.String("mobile", form.Mobile), zap.String("code", string(code)), tracing.WithTraceID(c.Request.Context()))
	c.JSON(http.StatusOK, gin.H{"msg": "发送成功"})
}
