package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) BannerList(c *gin.Context) {
	rsp, err := h.goodsSrv.BannerList(c.Request.Context(), &emptypb.Empty{})
	if err != nil {
		zap.L().Error("get banner list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	result := make([]gin.H, 0, len(rsp.Data))
	for _, value := range rsp.Data {
		result = append(result, gin.H{
			"id":    value.Id,
			"index": value.Index,
			"image": value.Image,
			"url":   value.Url,
		})
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) BannerCreate(c *gin.Context) {
	var bannerForm forms.BannerForm
	if err := c.ShouldBindJSON(&bannerForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.goodsSrv.CreateBanner(c.Request.Context(), &goodsv1.BannerRequest{
		Index: int32(bannerForm.Index),
		Image: bannerForm.Image,
		Url:   bannerForm.Url,
	})
	if err != nil {
		zap.L().Error("create banner failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":    rsp.Id,
		"index": rsp.Index,
		"image": rsp.Image,
		"url":   rsp.Url,
	})
}

func (h *Handler) BannerUpdate(c *gin.Context) {
	var bannerForm forms.BannerForm
	if err := c.ShouldBindJSON(&bannerForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err = h.goodsSrv.UpdateBanner(c.Request.Context(), &goodsv1.BannerRequest{
		Id:    int32(id),
		Index: int32(bannerForm.Index),
		Image: bannerForm.Image,
		Url:   bannerForm.Url,
	}); err != nil {
		zap.L().Error("update banner failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) BannerDelete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if _, err = h.goodsSrv.DeleteBanner(c.Request.Context(), &goodsv1.BannerRequest{Id: int32(id)}); err != nil {
		zap.L().Error("delete banner failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, "")
}
