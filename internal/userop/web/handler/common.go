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
	useropv1 "github.com/HeRedBo/mxshop/api/proto/userop/v1"
	usermiddleware "github.com/HeRedBo/mxshop/internal/user/web/middleware"
	uservalidator "github.com/HeRedBo/mxshop/internal/user/web/validator"
)

type Handler struct {
	useropSrv useropv1.UserOpClient
	goodsSrv  goodsv1.GoodsClient
}

func New(useropSrv useropv1.UserOpClient, goodsSrv goodsv1.GoodsClient) *Handler {
	return &Handler{useropSrv: useropSrv, goodsSrv: goodsSrv}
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
	case codes.InvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"msg": st.Message()})
	case codes.ResourceExhausted:
		c.JSON(http.StatusConflict, gin.H{"msg": st.Message()})
	case codes.AlreadyExists:
		c.JSON(http.StatusConflict, gin.H{"msg": st.Message()})
	case codes.FailedPrecondition:
		c.JSON(http.StatusBadRequest, gin.H{"msg": st.Message()})
	case codes.Internal:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
	case codes.Unavailable:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "服务不可用"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": st.Message()})
	}
}

func getClaims(c *gin.Context) (*usermiddleware.Claims, bool) {
	raw, ok := c.Get("claims")
	if !ok {
		return nil, false
	}
	claims, ok := raw.(*usermiddleware.Claims)
	if !ok || claims == nil {
		return nil, false
	}
	return claims, true
}

func isAdmin(claims *usermiddleware.Claims) bool {
	return claims.AuthorityId == 2
}
