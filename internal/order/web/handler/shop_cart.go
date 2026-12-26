package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	orderv1 "github.com/HeRedBo/mxshop/api/proto/order/v1"
	"github.com/HeRedBo/mxshop/internal/order/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) CartList(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	rsp, err := h.orderSrv.CartItemList(c.Request.Context(), &orderv1.UserInfo{Id: int32(claims.ID)})
	if err != nil {
		zap.L().Error("get cart list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}
	if len(rsp.Data) == 0 {
		c.JSON(http.StatusOK, gin.H{"total": 0, "data": []gin.H{}})
		return
	}

	ids := make([]int32, 0, len(rsp.Data))
	for _, item := range rsp.Data {
		ids = append(ids, item.GoodsId)
	}
	goodsRsp, err := h.goodsSrv.BatchGetGoods(c.Request.Context(), &goodsv1.BatchGoodsIdInfo{Id: ids})
	if err != nil {
		zap.L().Error("batch get goods failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	goodsMap := make(map[int32]*goodsv1.GoodsInfoResponse, len(goodsRsp.Data))
	for _, good := range goodsRsp.Data {
		goodsMap[good.Id] = good
	}

	goodsList := make([]gin.H, 0, len(rsp.Data))
	for _, item := range rsp.Data {
		good, ok := goodsMap[item.GoodsId]
		if !ok {
			continue
		}
		goodsList = append(goodsList, gin.H{
			"id":         item.Id,
			"goods_id":   item.GoodsId,
			"good_name":  good.Name,
			"good_image": good.GoodsFrontImage,
			"good_price": good.ShopPrice,
			"nums":       item.Nums,
			"checked":    item.Checked,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  goodsList,
	})
}

func (h *Handler) CartCreate(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	var form forms.CartItemForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	if _, err := h.goodsSrv.GetGoodsDetail(c.Request.Context(), &goodsv1.GoodInfoRequest{Id: form.GoodsID}); err != nil {
		zap.L().Error("get goods detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	rsp, err := h.orderSrv.CreateCartItem(c.Request.Context(), &orderv1.CartItemRequest{
		UserId:  int32(claims.ID),
		GoodsId: form.GoodsID,
		Nums:    form.Nums,
	})
	if err != nil {
		zap.L().Error("create cart item failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":       rsp.Id,
		"goods_id": rsp.GoodsId,
		"nums":     rsp.Nums,
		"checked":  rsp.Checked,
	})
}

func (h *Handler) CartUpdate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	var form forms.CartItemUpdateForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	checked := false
	if form.Checked != nil {
		checked = *form.Checked
	}

	if _, err := h.orderSrv.UpdateCartItem(c.Request.Context(), &orderv1.CartItemRequest{
		UserId:  int32(claims.ID),
		GoodsId: int32(id),
		Nums:    form.Nums,
		Checked: checked,
	}); err != nil {
		zap.L().Error("update cart item failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) CartDelete(c *gin.Context) {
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

	if _, err := h.orderSrv.DeleteCartItem(c.Request.Context(), &orderv1.CartItemRequest{
		UserId:  int32(claims.ID),
		GoodsId: int32(id),
	}); err != nil {
		zap.L().Error("delete cart item failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}
