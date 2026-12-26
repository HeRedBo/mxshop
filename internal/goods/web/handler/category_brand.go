package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) CategoryBrandList(c *gin.Context) {
	pn, _ := strconv.Atoi(c.DefaultQuery("pn", "1"))
	psize, _ := strconv.Atoi(c.DefaultQuery("psize", "10"))

	rsp, err := h.goodsSrv.CategoryBrandList(c.Request.Context(), &goodsv1.CategoryBrandFilterRequest{
		Pages:       int32(pn),
		PagePerNums: int32(psize),
	})
	if err != nil {
		zap.L().Error("get category brand list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	result := make([]gin.H, 0, len(rsp.Data))
	for _, value := range rsp.Data {
		result = append(result, gin.H{
			"id":       value.Id,
			"category": categoryInfoBrief(value.Category),
			"brand":    brandBrief(value.Brand),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  result,
	})
}

func (h *Handler) GetCategoryBrandList(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	rsp, err := h.goodsSrv.GetCategoryBrandList(c.Request.Context(), &goodsv1.CategoryInfoRequest{Id: int32(id)})
	if err != nil {
		zap.L().Error("get category brands failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	result := make([]gin.H, 0, len(rsp.Data))
	for _, value := range rsp.Data {
		result = append(result, gin.H{
			"id":   value.Id,
			"name": value.Name,
			"logo": value.Logo,
		})
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) NewCategoryBrand(c *gin.Context) {
	var categoryBrandForm forms.CategoryBrandForm
	if err := c.ShouldBindJSON(&categoryBrandForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.goodsSrv.CreateCategoryBrand(c.Request.Context(), &goodsv1.CategoryBrandRequest{
		CategoryId: int32(categoryBrandForm.CategoryId),
		BrandId:    int32(categoryBrandForm.BrandId),
	})
	if err != nil {
		zap.L().Error("create category brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id": rsp.Id,
	})
}

func (h *Handler) UpdateCategoryBrand(c *gin.Context) {
	var categoryBrandForm forms.CategoryBrandForm
	if err := c.ShouldBindJSON(&categoryBrandForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err = h.goodsSrv.UpdateCategoryBrand(c.Request.Context(), &goodsv1.CategoryBrandRequest{
		Id:         int32(id),
		CategoryId: int32(categoryBrandForm.CategoryId),
		BrandId:    int32(categoryBrandForm.BrandId),
	}); err != nil {
		zap.L().Error("update category brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) DeleteCategoryBrand(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if _, err = h.goodsSrv.DeleteCategoryBrand(c.Request.Context(), &goodsv1.CategoryBrandRequest{Id: int32(id)}); err != nil {
		zap.L().Error("delete category brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, "")
}
