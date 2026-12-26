package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	"github.com/HeRedBo/mxshop/internal/userop/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) UserFavList(c *gin.Context) {
	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	rsp, err := h.useropSrv.GetFavList(c.Request.Context(), &useropv1.UserFavRequest{UserId: int32(claims.ID)})
	if err != nil {
		zap.L().Error("get user fav list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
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

	list := make([]gin.H, 0, len(rsp.Data))
	for _, fav := range rsp.Data {
		item := gin.H{"id": fav.GoodsId}
		if good, ok := goodsMap[fav.GoodsId]; ok {
			item["name"] = good.Name
			item["shop_price"] = good.ShopPrice
		}
		list = append(list, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  list,
	})
}

func (h *Handler) UserFavCreate(c *gin.Context) {
	var form forms.UserFavForm
	if err := c.ShouldBindJSON(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	claims, ok := getClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"msg": "请登录"})
		return
	}

	if _, err := h.goodsSrv.GetGoodsDetail(c.Request.Context(), &goodsv1.GoodInfoRequest{Id: form.GoodsID}); err != nil {
		zap.L().Error("get goods detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	if _, err := h.useropSrv.AddUserFav(c.Request.Context(), &useropv1.UserFavRequest{
		UserId:  int32(claims.ID),
		GoodsId: form.GoodsID,
	}); err != nil {
		zap.L().Error("add user fav failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{})
}

func (h *Handler) UserFavDetail(c *gin.Context) {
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

	if _, err := h.useropSrv.GetUserFavDetail(c.Request.Context(), &useropv1.UserFavRequest{
		UserId:  int32(claims.ID),
		GoodsId: int32(id),
	}); err != nil {
		zap.L().Error("get user fav detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) UserFavDelete(c *gin.Context) {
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

	if _, err := h.useropSrv.DeleteUserFav(c.Request.Context(), &useropv1.UserFavRequest{
		UserId:  int32(claims.ID),
		GoodsId: int32(id),
	}); err != nil {
		zap.L().Error("delete user fav failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"msg": "删除成功"})
}
