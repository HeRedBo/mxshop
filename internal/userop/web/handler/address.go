package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	"github.com/HeRedBo/mxshop/internal/userop/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) AddressList(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	userID := int32(claims.ID)
	if isAdmin(claims) {
		userID = 0
	}

	rsp, err := h.useropSrv.GetAddressList(c.Request.Context(), &useropv1.AddressRequest{UserId: userID})
	if err != nil {
		zap.L().Error("get address list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	data := make([]gin.H, 0, len(rsp.Data))
	for _, item := range rsp.Data {
		data = append(data, gin.H{
			"id":            item.Id,
			"user_id":       item.UserId,
			"province":      item.Province,
			"city":          item.City,
			"district":      item.District,
			"address":       item.Address,
			"signer_name":   item.SignerName,
			"signer_mobile": item.SignerMobile,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  data,
	})
}

func (h *Handler) AddressCreate(c *gin.Context) {
	var form forms.AddressForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	rsp, err := h.useropSrv.CreateAddress(c.Request.Context(), &useropv1.AddressRequest{
		UserId:       int32(claims.ID),
		Province:     form.Province,
		City:         form.City,
		District:     form.District,
		Address:      form.Address,
		SignerName:   form.SignerName,
		SignerMobile: form.SignerMobile,
	})
	if err != nil {
		zap.L().Error("create address failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": rsp.Id})
}

func (h *Handler) AddressUpdate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	var form forms.AddressForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	if _, err := h.useropSrv.UpdateAddress(c.Request.Context(), &useropv1.AddressRequest{
		Id:           int32(id),
		UserId:       int32(claims.ID),
		Province:     form.Province,
		City:         form.City,
		District:     form.District,
		Address:      form.Address,
		SignerName:   form.SignerName,
		SignerMobile: form.SignerMobile,
	}); err != nil {
		zap.L().Error("update address failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{})
}

func (h *Handler) AddressDelete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	if _, err := h.useropSrv.DeleteAddress(c.Request.Context(), &useropv1.AddressRequest{
		Id:     int32(id),
		UserId: int32(claims.ID),
	}); err != nil {
		zap.L().Error("delete address failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"msg": "删除成功"})
}
