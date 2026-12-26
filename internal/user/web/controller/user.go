package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/wire"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/HeRedBo/mxshop/internal/user/web/domain"
	"github.com/HeRedBo/mxshop/internal/user/web/middleware"
	"github.com/HeRedBo/mxshop/internal/user/web/service"
	myvalidator "github.com/HeRedBo/mxshop/internal/user/web/validator"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

type JWTKey []byte

type Controller struct {
	svc    service.UserService
	jwtKey JWTKey
}

func NewController(svc service.UserService, jwtKey JWTKey) *Controller {
	return &Controller{svc: svc, jwtKey: jwtKey}
}

var ProviderSet = wire.NewSet(NewController)

func removeTopStruct(fields map[string]string) map[string]string {
	rsp := map[string]string{}
	for field, err := range fields {
		rsp[field[strings.Index(field, ".")+1:]] = err
	}
	return rsp
}

func (c *Controller) handleValidatorError(ctx *gin.Context, err error) {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"error": removeTopStruct(ve.Translate(myvalidator.Trans)),
		})
		return
	}
	ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

func handleGrpcErrorToHttp(ctx *gin.Context, err error) {
	st, ok := status.FromError(err)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
		return
	}
	switch st.Code() {
	case codes.NotFound:
		ctx.JSON(http.StatusNotFound, gin.H{"msg": st.Message()})
	case codes.AlreadyExists:
		ctx.JSON(http.StatusConflict, gin.H{"msg": st.Message()})
	case codes.Internal:
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "内部错误"})
	case codes.InvalidArgument:
		ctx.JSON(http.StatusBadRequest, gin.H{"msg": "参数错误"})
	case codes.Unavailable:
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "用户服务不可用"})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": st.Message()})
	}
}

func (c *Controller) GetCaptcha(ctx *gin.Context) {
	result, err := c.svc.GetCaptcha(ctx.Request.Context())
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "生成验证码错误"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"captchaId": result.ID,
		"picPath":   result.PicPath,
	})
}

func (c *Controller) SendSms(ctx *gin.Context) {
	var form SendSmsForm
	if err := ctx.ShouldBind(&form); err != nil {
		c.handleValidatorError(ctx, err)
		return
	}

	if err := c.svc.SendSms(ctx.Request.Context(), domain.SendSmsDTO{
		Mobile: form.Mobile,
		Type:   strconv.FormatUint(uint64(form.Type), 10),
	}); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "发送失败"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"msg": "发送成功"})
}

func (c *Controller) Register(ctx *gin.Context) {
	var form RegisterForm
	if err := ctx.ShouldBind(&form); err != nil {
		c.handleValidatorError(ctx, err)
		return
	}

	user, err := c.svc.Register(ctx.Request.Context(), domain.RegisterDTO{
		Mobile:   form.Mobile,
		Password: form.PassWord,
		Code:     form.Code,
	})
	if err != nil {
		if errors.Is(err, domain.ErrSmsCodeInvalid) {
			ctx.JSON(http.StatusBadRequest, gin.H{"code": "验证码错误"})
			return
		}
		handleGrpcErrorToHttp(ctx, err)
		return
	}

	token, expiresAt, err := middleware.GenerateToken([]byte(c.jwtKey), uint(user.ID), user.NickName, uint(user.Role))
	if err != nil {
		zap.L().Error("generate token failed", zap.Error(err), tracing.WithTraceID(ctx.Request.Context()))
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "生成token失败"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"id":         user.ID,
		"nick_name":  user.NickName,
		"token":      token,
		"expired_at": expiresAt.UnixMilli(),
	})
}

func (c *Controller) PassWordLogin(ctx *gin.Context) {
	var form PassWordLoginForm
	if err := ctx.ShouldBind(&form); err != nil {
		c.handleValidatorError(ctx, err)
		return
	}

	user, err := c.svc.PassWordLogin(ctx.Request.Context(), domain.LoginDTO{
		Mobile:    form.Mobile,
		Password:  form.PassWord,
		Captcha:   form.Captcha,
		CaptchaID: form.CaptchaId,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrCaptchaInvalid):
			ctx.JSON(http.StatusBadRequest, gin.H{"captcha": "验证码错误"})
		case errors.Is(err, domain.ErrUserNotFound):
			ctx.JSON(http.StatusBadRequest, gin.H{"mobile": "用户不存在"})
		case errors.Is(err, domain.ErrCheckPasswordFailed):
			ctx.JSON(http.StatusInternalServerError, gin.H{"password": "登录失败"})
		case errors.Is(err, domain.ErrPasswordIncorrect):
			ctx.JSON(http.StatusBadRequest, gin.H{"msg": "登录失败"})
		default:
			handleGrpcErrorToHttp(ctx, err)
		}
		return
	}

	token, expiresAt, err := middleware.GenerateToken([]byte(c.jwtKey), uint(user.ID), user.NickName, uint(user.Role))
	if err != nil {
		zap.L().Error("generate token failed", zap.Error(err), tracing.WithTraceID(ctx.Request.Context()))
		ctx.JSON(http.StatusInternalServerError, gin.H{"msg": "生成token失败"})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"id":         user.ID,
		"nick_name":  user.NickName,
		"token":      token,
		"expired_at": expiresAt.UnixMilli(),
	})
}

func (c *Controller) GetUserList(ctx *gin.Context) {
	var userID uint
	if raw, ok := ctx.Get("claims"); ok {
		if claims, ok := raw.(*middleware.Claims); ok {
			userID = claims.ID
		}
	}

	pn, _ := strconv.Atoi(ctx.DefaultQuery("pn", "0"))
	psize, _ := strconv.Atoi(ctx.DefaultQuery("psize", "10"))

	result, err := c.svc.GetUserList(ctx.Request.Context(), domain.UserListQuery{
		Page:     pn,
		PageSize: psize,
		UserID:   userID,
	})
	if err != nil {
		handleGrpcErrorToHttp(ctx, err)
		return
	}

	data := make([]gin.H, 0, len(result.Items))
	for _, v := range result.Items {
		data = append(data, gin.H{
			"id":        v.ID,
			"nick_name": v.NickName,
			"birthday":  time.Unix(int64(v.BirthDay), 0).Format("2006-01-02"),
			"gender":    v.Gender,
			"mobile":    v.Mobile,
		})
	}

	ctx.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"data":  data,
	})
}
