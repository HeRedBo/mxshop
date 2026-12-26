package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	orderv1 "github.com/HeRedBo/mxshop/api/proto/order/v1"
	"github.com/HeRedBo/mxshop/internal/order/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) OrderList(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	pages, _ := strconv.Atoi(c.DefaultQuery("p", "0"))
	pagePerNums, _ := strconv.Atoi(c.DefaultQuery("pnum", "0"))
	req := &orderv1.OrderFilterRequest{
		Pages:       int32(pages),
		PagePerNums: int32(pagePerNums),
	}
	if !isAdmin(claims) {
		req.UserId = int32(claims.ID)
	}

	rsp, err := h.orderSrv.OrderList(c.Request.Context(), req)
	if err != nil {
		zap.L().Error("get order list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	data := make([]gin.H, 0, len(rsp.Data))
	for _, item := range rsp.Data {
		data = append(data, gin.H{
			"id":       item.Id,
			"status":   item.Status,
			"pay_type": item.PayType,
			"user":     item.UserId,
			"post":     item.Post,
			"total":    item.Total,
			"address":  item.Address,
			"name":     item.Name,
			"mobile":   item.Mobile,
			"order_sn": item.OrderSn,
			"add_time": item.AddTime,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  data,
	})
}

func (h *Handler) OrderCreate(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	var form forms.CreateOrderForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.orderSrv.CreateOrder(c.Request.Context(), &orderv1.OrderRequest{
		UserId:  int32(claims.ID),
		Address: form.Address,
		Name:    form.Name,
		Mobile:  form.Mobile,
		Post:    form.Post,
	})
	if err != nil {
		zap.L().Error("create order failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         rsp.Id,
		"order_sn":   rsp.OrderSn,
		"total":      rsp.Total,
		"status":     rsp.Status,
		"alipay_url": h.buildAlipayURL(c.Request.Context(), rsp.OrderSn, rsp.Total),
	})
}

func (h *Handler) OrderDetail(c *gin.Context) {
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

	req := &orderv1.OrderRequest{Id: int32(id)}
	if !isAdmin(claims) {
		req.UserId = int32(claims.ID)
	}

	rsp, err := h.orderSrv.OrderDetail(c.Request.Context(), req)
	if err != nil {
		zap.L().Error("get order detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	info := rsp.GetOrderInfo()
	goodsList := make([]gin.H, 0, len(rsp.GetGoods()))
	for _, item := range rsp.GetGoods() {
		goodsList = append(goodsList, gin.H{
			"id":    item.GoodsId,
			"name":  item.GoodsName,
			"image": item.GoodsImage,
			"price": item.GoodsPrice,
			"nums":  item.Nums,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         info.Id,
		"status":     info.Status,
		"user":       info.UserId,
		"post":       info.Post,
		"total":      info.Total,
		"address":    info.Address,
		"name":       info.Name,
		"mobile":     info.Mobile,
		"pay_type":   info.PayType,
		"order_sn":   info.OrderSn,
		"add_time":   info.AddTime,
		"goods":      goodsList,
		"alipay_url": h.buildAlipayURL(c.Request.Context(), info.OrderSn, info.Total),
	})
}
