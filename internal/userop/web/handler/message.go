package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	"github.com/HeRedBo/mxshop/internal/userop/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) MessageList(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	userID := int32(claims.ID)
	if isAdmin(claims) {
		userID = 0
	}

	rsp, err := h.useropSrv.MessageList(c.Request.Context(), &useropv1.MessageRequest{UserId: userID})
	if err != nil {
		zap.L().Error("get message list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	data := make([]gin.H, 0, len(rsp.Data))
	for _, item := range rsp.Data {
		data = append(data, gin.H{
			"id":      item.Id,
			"user_id": item.UserId,
			"type":    item.MessageType,
			"subject": item.Subject,
			"message": item.Message,
			"file":    item.File,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  data,
	})
}

func (h *Handler) MessageCreate(c *gin.Context) {
	var form forms.MessageForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	rsp, err := h.useropSrv.CreateMessage(c.Request.Context(), &useropv1.MessageRequest{
		UserId:      int32(claims.ID),
		MessageType: form.MessageType,
		Subject:     form.Subject,
		Message:     form.Message,
		File:        form.File,
	})
	if err != nil {
		zap.L().Error("create message failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": rsp.Id})
}
