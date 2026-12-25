package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "github.com/HeRedBo/mxshop/api/proto/user/v1"
	"github.com/HeRedBo/mxshop/internal/user/web/forms"
	"github.com/HeRedBo/mxshop/internal/user/web/middleware"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

func (h *Handler) Register(c *gin.Context) {
	var form forms.RegisterForm
	if err := c.ShouldBind(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	ctx := c.Request.Context()
	value, err := h.rdb.Get(ctx, form.Mobile).Result()
	if errors.Is(err, redis.Nil) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "验证码错误"})
		return
	}
	if err != nil {
		zap.L().Error("get sms code failed", zap.String("mobile", form.Mobile), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
		return
	}
	if value != form.Code {
		c.JSON(http.StatusBadRequest, gin.H{"code": "验证码错误"})
		return
	}

	user, err := h.userSrv.CreateUser(ctx, &userv1.CreateUserInfo{
		Mobile:   form.Mobile,
		PassWord: form.PassWord,
		NickName: form.Mobile,
	})
	if err != nil {
		zap.L().Error("create user failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	token, expiresAt, err := middleware.GenerateToken(h.jwtKey, uint(user.Id), user.NickName, uint(user.Role))
	if err != nil {
		zap.L().Error("generate token failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成token失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         user.Id,
		"nick_name":  user.NickName,
		"token":      token,
		"expired_at": expiresAt.UnixMilli(),
	})
}

func (h *Handler) PassWordLogin(c *gin.Context) {
	var form forms.PassWordLoginForm
	if err := c.ShouldBind(&form); err != nil {
		h.handleValidatorError(c, err)
		return
	}

	if !captchaStore.Verify(form.CaptchaId, form.Captcha, false) {
		c.JSON(http.StatusBadRequest, gin.H{"captcha": "验证码错误"})
		return
	}

	ctx := c.Request.Context()
	rsp, err := h.userSrv.GetUserByMobile(ctx, &userv1.MobileRequest{Mobile: form.Mobile})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			c.JSON(http.StatusBadRequest, gin.H{"mobile": "用户不存在"})
			return
		}
		zap.L().Error("get user by mobile failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	passRsp, err := h.userSrv.CheckPassWord(ctx, &userv1.PasswordCheckInfo{
		Password:          form.PassWord,
		EncryptedPassword: rsp.PassWord,
	})
	if err != nil {
		zap.L().Error("check password failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"password": "登录失败"})
		return
	}
	if !passRsp.Success {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "登录失败"})
		return
	}

	token, expiresAt, err := middleware.GenerateToken(h.jwtKey, uint(rsp.Id), rsp.NickName, uint(rsp.Role))
	if err != nil {
		zap.L().Error("generate token failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成token失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         rsp.Id,
		"nick_name":  rsp.NickName,
		"token":      token,
		"expired_at": expiresAt.UnixMilli(),
	})
}

func (h *Handler) GetUserList(c *gin.Context) {
	if raw, ok := c.Get("claims"); ok {
		if claims, ok := raw.(*middleware.Claims); ok {
			zap.L().Info("get user list", zap.Uint("user_id", claims.ID), tracing.WithTraceID(c.Request.Context()))
		}
	}

	pn, _ := strconv.Atoi(c.DefaultQuery("pn", "0"))
	psize, _ := strconv.Atoi(c.DefaultQuery("psize", "10"))

	rsp, err := h.userSrv.GetUserList(c.Request.Context(), &userv1.PageInfo{
		Pn:    uint32(pn),
		PSize: uint32(psize),
	})
	if err != nil {
		zap.L().Error("get user list failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	data := make([]gin.H, 0, len(rsp.Data))
	for _, v := range rsp.Data {
		data = append(data, gin.H{
			"id":        v.Id,
			"nick_name": v.NickName,
			"birthday":  time.Unix(int64(v.BirthDay), 0).Format("2006-01-02"),
			"gender":    v.Gender,
			"mobile":    v.Mobile,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": rsp.Total,
		"data":  data,
	})
}
