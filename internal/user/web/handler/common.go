package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	myvalidator "github.com/HeRedBo/mxshop/internal/user/web/validator"
)

type Handler struct {
	userSrv userv1.UserClient
	rdb     *redis.Client
	jwtKey  []byte
}

func New(userSrv userv1.UserClient, rdb *redis.Client, jwtKey []byte) *Handler {
	return &Handler{userSrv: userSrv, rdb: rdb, jwtKey: jwtKey}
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
			"error": removeTopStruct(ve.Translate(myvalidator.Trans)),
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
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "用户服务不可用"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"msg": st.Message()})
	}
}
