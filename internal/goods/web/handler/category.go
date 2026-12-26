package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	"github.com/HeRedBo/mxshop/internal/goods/web/forms"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) CategoryList(c *gin.Context) {
	rsp, err := h.goodsSrv.GetAllCategorysList(c.Request.Context(), &emptypb.Empty{})
	if err != nil {
		zap.L().Error("get all categorys failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	data := make([]any, 0)
	if rsp.JsonData != "" {
		if err := json.Unmarshal([]byte(rsp.JsonData), &data); err != nil {
			zap.L().Error("unmarshal category jsonData failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		}
	}
	if data == nil {
		data = make([]any, 0)
	}

	c.JSON(http.StatusOK, data)
}

func (h *Handler) CategoryDetail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	rsp, err := h.goodsSrv.GetSubCategory(c.Request.Context(), &goodsv1.CategoryListRequest{Id: int32(id)})
	if err != nil {
		zap.L().Error("get sub category failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	subCategorys := make([]gin.H, 0, len(rsp.SubCategorys))
	for _, value := range rsp.SubCategorys {
		subCategorys = append(subCategorys, gin.H{
			"id":              value.Id,
			"name":            value.Name,
			"level":           value.Level,
			"parent_category": value.ParentCategory,
			"is_tab":          value.IsTab,
		})
	}

	info := rsp.Info
	if info == nil {
		info = &goodsv1.CategoryInfoResponse{}
	}
	c.JSON(http.StatusOK, gin.H{
		"id":              info.Id,
		"name":            info.Name,
		"level":           info.Level,
		"parent_category": info.ParentCategory,
		"is_tab":          info.IsTab,
		"sub_categorys":   subCategorys,
	})
}

func (h *Handler) CategoryCreate(c *gin.Context) {
	var categoryForm forms.CategoryForm
	if err := c.ShouldBindJSON(&categoryForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	rsp, err := h.goodsSrv.CreateCategory(c.Request.Context(), &goodsv1.CategoryInfoRequest{
		Name:           categoryForm.Name,
		IsTab:          *categoryForm.IsTab,
		Level:          categoryForm.Level,
		ParentCategory: categoryForm.ParentCategory,
	})
	if err != nil {
		zap.L().Error("create category failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     rsp.Id,
		"name":   rsp.Name,
		"parent": rsp.ParentCategory,
		"level":  rsp.Level,
		"is_tab": rsp.IsTab,
	})
}

func (h *Handler) CategoryDelete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err = h.goodsSrv.DeleteCategory(c.Request.Context(), &goodsv1.DeleteCategoryRequest{Id: int32(id)}); err != nil {
		zap.L().Error("delete category failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}

func (h *Handler) CategoryUpdate(c *gin.Context) {
	var categoryForm forms.UpdateCategoryForm
	if err := c.ShouldBindJSON(&categoryForm); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	req := &goodsv1.CategoryInfoRequest{
		Id:   int32(id),
		Name: categoryForm.Name,
	}
	if categoryForm.IsTab != nil {
		req.IsTab = *categoryForm.IsTab
	}
	if _, err = h.goodsSrv.UpdateCategory(c.Request.Context(), req); err != nil {
		zap.L().Error("update category failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	c.Status(http.StatusOK)
}
