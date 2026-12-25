package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	goodsv1 "github.com/HeRedBo/mxshop/api/proto/goods/v1"
	uservalidator "github.com/HeRedBo/mxshop/internal/user/web/validator"
)

type Handler struct {
	goodsSrv goodsv1.GoodsClient
	jwtKey   []byte
}

func New(goodsSrv goodsv1.GoodsClient, jwtKey []byte) *Handler {
	return &Handler{goodsSrv: goodsSrv, jwtKey: jwtKey}
}

func removeTopStruct(fields map[string]string) map[string]string {
	rsp := map[string]string{}
	for field, err := range fields {
		rsp[field[strings.Index(field, ".")+1:]] = err
	}
	return rsp
}

func (h *Handler) handleValidatorError(c *gin.Context, err error) {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": removeTopStruct(ve.Translate(uservalidator.Trans)),
		})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

func handleGrpcErrorToHttp(c *gin.Context, err error) {
	st, ok := status.FromError(err)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
		return
	}
	switch st.Code() {
	case codes.NotFound:
		c.JSON(http.StatusNotFound, gin.H{"msg": st.Message()})
	case codes.AlreadyExists:
		c.JSON(http.StatusConflict, gin.H{"msg": st.Message()})
	case codes.Internal:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
	case codes.InvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"msg": "参数错误"})
	case codes.Unavailable:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "商品服务不可用"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": st.Message()})
	}
}

func categoryBrief(item *goodsv1.CategoryBriefInfoResponse) gin.H {
	if item == nil {
		return gin.H{"id": 0, "name": ""}
	}
	return gin.H{"id": item.Id, "name": item.Name}
}

func categoryInfoBrief(item *goodsv1.CategoryInfoResponse) gin.H {
	if item == nil {
		return gin.H{"id": 0, "name": ""}
	}
	return gin.H{"id": item.Id, "name": item.Name}
}

func brandBrief(item *goodsv1.BrandInfoResponse) gin.H {
	if item == nil {
		return gin.H{"id": 0, "name": "", "logo": ""}
	}
	return gin.H{"id": item.Id, "name": item.Name, "logo": item.Logo}
}
