package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/web/forms"
)

func (h *Handler) GoodsList(c *gin.Context) {
	req := &goodsv1.GoodsFilterRequest{}

	priceMin, _ := strconv.ParseInt(c.DefaultQuery("pmin", "0"), 10, 64)
	req.PriceMin = priceMin

	priceMax, _ := strconv.ParseInt(c.DefaultQuery("pmax", "0"), 10, 64)
	req.PriceMax = priceMax

	if c.DefaultQuery("ih", "0") == "1" {
		req.IsHot = true
	}
	if c.DefaultQuery("in", "0") == "1" {
		req.IsNew = true
	}
	if c.DefaultQuery("it", "0") == "1" {
		req.IsTab = true
	}

	topCategory, _ := strconv.Atoi(c.DefaultQuery("c", "0"))
	req.TopCategory = int32(topCategory)

	pages, _ := strconv.Atoi(c.DefaultQuery("p", "0"))
	req.Pages = int32(pages)

	pagePerNums, _ := strconv.Atoi(c.DefaultQuery("pnum", "0"))
	req.PagePerNums = int32(pagePerNums)

	req.KeyWords = c.DefaultQuery("q", "")

	brand, _ := strconv.Atoi(c.DefaultQuery("b", "0"))
	req.Brand = int32(brand)

	rsp, err := h.goodsSrv.GoodsList(c.Request.Context(), req)
	if err != nil {
		zap.L().Error("get goods list failed", zap.Error(err))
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
		zap.L().Error("create goods failed", zap.Error(err))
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
		zap.L().Error("get goods detail failed", zap.Error(err))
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
		zap.L().Error("delete goods failed", zap.Error(err))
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
		zap.L().Error("get goods detail failed", zap.Error(err))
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
		zap.L().Error("update goods status failed", zap.Error(err))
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
		zap.L().Error("update goods failed", zap.Error(err))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg": "更新成功",
	})
}
