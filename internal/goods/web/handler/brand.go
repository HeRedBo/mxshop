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

func (h *Handler) BrandList(c *gin.Context) {
	pn, _ := strconv.Atoi(c.DefaultQuery("pn", "1"))
	psize, _ := strconv.Atoi(c.DefaultQuery("psize", "10"))

	rsp, err := h.goodsSrv.BrandList(c.Request.Context(), &goodsv1.BrandFilterRequest{
		Pages:       int32(pn),
		PagePerNums: int32(psize),
	})
	if err != nil {
		zap.L().Error("get brand list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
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

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  result,
	})
}

func (h *Handler) NewBrand(c *gin.Context) {
	var brandForm forms.BrandForm
	if err := c.ShouldBindJSON(&brandForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.goodsSrv.CreateBrand(c.Request.Context(), &goodsv1.BrandRequest{
		Name: brandForm.Name,
		Logo: brandForm.Logo,
	})
	if err != nil {
		zap.L().Error("create brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":   rsp.Id,
		"name": rsp.Name,
		"logo": rsp.Logo,
	})
}

func (h *Handler) DeleteBrand(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if _, err = h.goodsSrv.DeleteBrand(c.Request.Context(), &goodsv1.BrandRequest{Id: int32(id)}); err != nil {
		zap.L().Error("delete brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) UpdateBrand(c *gin.Context) {
	var brandForm forms.BrandForm
	if err := c.ShouldBindJSON(&brandForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err = h.goodsSrv.UpdateBrand(c.Request.Context(), &goodsv1.BrandRequest{
		Id:   int32(id),
		Name: brandForm.Name,
		Logo: brandForm.Logo,
	}); err != nil {
		zap.L().Error("update brand failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}
