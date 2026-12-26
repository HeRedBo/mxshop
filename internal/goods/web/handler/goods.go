package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

// firstQuery 按 keys 顺序返回第一个存在且值非空的 query 参数，短名放前面以保证短名优先。
func firstQuery(c *gin.Context, keys ...string) string {
	for _, key := range keys {
		if v := c.Query(key); v != "" {
			return v
		}
	}
	return ""
}

func parseFlag(v string) bool {
	return v == "1" || strings.EqualFold(v, "true")
}

func (h *Handler) GoodsList(c *gin.Context) {
	req := &goodsv1.GoodsFilterRequest{}

	priceMin, _ := strconv.ParseInt(firstQuery(c, "pmin", "price_min"), 10, 64)
	req.PriceMin = priceMin

	priceMax, _ := strconv.ParseInt(firstQuery(c, "pmax", "price_max"), 10, 64)
	req.PriceMax = priceMax

	req.IsHot = parseFlag(firstQuery(c, "ih", "is_hot"))
	req.IsNew = parseFlag(firstQuery(c, "in", "is_new"))
	req.IsTab = parseFlag(firstQuery(c, "it", "is_tab"))

	topCategory, _ := strconv.Atoi(firstQuery(c, "c", "top_category"))
	req.TopCategory = int32(topCategory)

	pages, _ := strconv.Atoi(firstQuery(c, "p", "pages"))
	req.Pages = int32(pages)

	pagePerNums, _ := strconv.Atoi(firstQuery(c, "pnum", "page_per_nums"))
	req.PagePerNums = int32(pagePerNums)

	req.KeyWords = firstQuery(c, "q", "keywords")

	brand, _ := strconv.Atoi(firstQuery(c, "b", "brand"))
	req.Brand = int32(brand)

	rsp, err := h.goodsSrv.GoodsList(c.Request.Context(), req)
	if err != nil {
		zap.L().Error("get goods list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	goodsList := make([]gin.H, 0, len(rsp.Data))
	for _, value := range rsp.Data {
		goodsList = append(goodsList, gin.H{
			"id":          value.Id,
			"name":        value.Name,
			"goods_brief": value.GoodsBrief,
			"desc":        value.GoodsDesc,
			"ship_free":   value.ShipFree,
			"images":      value.Images,
			"desc_images": value.DescImages,
			"front_image": value.GoodsFrontImage,
			"shop_price":  value.ShopPrice,
			"category":    categoryBrief(value.Category),
			"brand":       brandBrief(value.Brand),
			"is_hot":      value.IsHot,
			"is_new":      value.IsNew,
			"on_sale":     value.OnSale,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  goodsList,
	})
}

func (h *Handler) GoodsCreate(c *gin.Context) {
	var goodsForm forms.GoodsForm
	if err := c.ShouldBindJSON(&goodsForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.goodsSrv.CreateGoods(c.Request.Context(), &goodsv1.CreateGoodsInfo{
		Name:            goodsForm.Name,
		GoodsSn:         goodsForm.GoodsSn,
		Stocks:          goodsForm.Stocks,
		MarketPrice:     goodsForm.MarketPrice,
		ShopPrice:       goodsForm.ShopPrice,
		GoodsBrief:      goodsForm.GoodsBrief,
		ShipFree:        *goodsForm.ShipFree,
		Images:          goodsForm.Images,
		DescImages:      goodsForm.DescImages,
		GoodsFrontImage: goodsForm.FrontImage,
		CategoryId:      goodsForm.CategoryId,
		BrandId:         goodsForm.Brand,
	})
	if err != nil {
		zap.L().Error("create goods failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, rsp)
}

func (h *Handler) GoodsDetail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	r, err := h.goodsSrv.GetGoodsDetail(c.Request.Context(), &goodsv1.GoodInfoRequest{Id: int32(id)})
	if err != nil {
		zap.L().Error("get goods detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":          r.Id,
		"name":        r.Name,
		"goods_brief": r.GoodsBrief,
		"desc":        r.GoodsDesc,
		"ship_free":   r.ShipFree,
		"images":      r.Images,
		"desc_images": r.DescImages,
		"front_image": r.GoodsFrontImage,
		"shop_price":  r.ShopPrice,
		"category":    categoryBrief(r.Category),
		"brand":       brandBrief(r.Brand),
		"is_hot":      r.IsHot,
		"is_new":      r.IsNew,
		"on_sale":     r.OnSale,
	})
}

func (h *Handler) GoodsDelete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if _, err = h.goodsSrv.DeleteGoods(c.Request.Context(), &goodsv1.DeleteGoodsInfo{Id: int32(id)}); err != nil {
		zap.L().Error("delete goods failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) GoodsStocks(c *gin.Context) {
	if _, err := strconv.ParseInt(c.Param("id"), 10, 32); err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	// TODO 商品的库存，P3 接入 inventory-srv
	c.Status(http.StatusOK)
}

func (h *Handler) GoodsUpdateStatus(c *gin.Context) {
	var goodsStatusForm forms.GoodsStatusForm
	if err := c.ShouldBindJSON(&goodsStatusForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	// srv 的 UpdateGoods 为整体覆盖写，需先取当前商品并合并状态字段后再全量提交。
	detail, err := h.goodsSrv.GetGoodsDetail(c.Request.Context(), &goodsv1.GoodInfoRequest{Id: int32(id)})
	if err != nil {
		zap.L().Error("get goods detail failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	var brandID int32
	if detail.Brand != nil {
		brandID = detail.Brand.Id
	}

	if _, err = h.goodsSrv.UpdateGoods(c.Request.Context(), &goodsv1.CreateGoodsInfo{
		Id:              int32(id),
		Name:            detail.Name,
		GoodsSn:         detail.GoodsSn,
		MarketPrice:     detail.MarketPrice,
		ShopPrice:       detail.ShopPrice,
		GoodsBrief:      detail.GoodsBrief,
		GoodsDesc:       detail.GoodsDesc,
		ShipFree:        detail.ShipFree,
		Images:          detail.Images,
		DescImages:      detail.DescImages,
		GoodsFrontImage: detail.GoodsFrontImage,
		CategoryId:      detail.CategoryId,
		BrandId:         brandID,
		IsHot:           *goodsStatusForm.IsHot,
		IsNew:           *goodsStatusForm.IsNew,
		OnSale:          *goodsStatusForm.OnSale,
	}); err != nil {
		zap.L().Error("update goods status failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg": "修改成功",
	})
}

func (h *Handler) GoodsUpdate(c *gin.Context) {
	var goodsForm forms.GoodsForm
	if err := c.ShouldBindJSON(&goodsForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err = h.goodsSrv.UpdateGoods(c.Request.Context(), &goodsv1.CreateGoodsInfo{
		Id:              int32(id),
		Name:            goodsForm.Name,
		GoodsSn:         goodsForm.GoodsSn,
		Stocks:          goodsForm.Stocks,
		MarketPrice:     goodsForm.MarketPrice,
		ShopPrice:       goodsForm.ShopPrice,
		GoodsBrief:      goodsForm.GoodsBrief,
		ShipFree:        *goodsForm.ShipFree,
		Images:          goodsForm.Images,
		DescImages:      goodsForm.DescImages,
		GoodsFrontImage: goodsForm.FrontImage,
		CategoryId:      goodsForm.CategoryId,
		BrandId:         goodsForm.Brand,
	}); err != nil {
		zap.L().Error("update goods failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg": "更新成功",
	})
}
