package handler

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/HeRedBo/mxshop/internal/oss/web/provider"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

// Handler 处理 OSS 直传签名与回调验签。
type Handler struct {
	providers       map[string]provider.Signer
	creds           map[string]provider.Credentials
	defaultProvider string
}

// New 创建 OSS handler。
func New(providers map[string]provider.Signer, creds map[string]provider.Credentials, defaultProvider string) *Handler {
	return &Handler{
		providers:       providers,
		creds:           creds,
		defaultProvider: defaultProvider,
	}
}

func (h *Handler) providerName(c *gin.Context) string {
	if name := c.Query("provider"); name != "" {
		return name
	}
	return h.defaultProvider
}

// Token 生成对象存储 PostObject 直传所需的签名信息。
func (h *Handler) Token(c *gin.Context) {
	name := h.providerName(c)
	signer, ok := h.providers[name]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "不支持的存储服务商"})
		return
	}
	cred, ok := h.creds[name]
	if !ok {
		zap.L().Error("oss provider credentials not configured", zap.String("provider", name), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成上传签名失败"})
		return
	}
	token, err := signer.PolicyToken(cred)
	if err != nil {
		zap.L().Error("generate policy token failed", zap.String("provider", name), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成上传签名失败"})
		return
	}
	c.JSON(http.StatusOK, token)
}

// Callback 校验 OSS 回调签名并返回文件访问地址。
func (h *Handler) Callback(c *gin.Context) {
	name := h.providerName(c)
	signer, ok := h.providers[name]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "不支持的存储服务商"})
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		zap.L().Warn("read oss callback body failed", zap.String("provider", name), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "读取回调请求失败"})
		return
	}

	req := &provider.CallbackRequest{
		Headers:  c.Request.Header,
		Body:     body,
		URLPath:  c.Request.URL.Path,
		RawQuery: c.Request.URL.RawQuery,
	}
	if err := signer.VerifyCallback(req); err != nil {
		zap.L().Warn("verify oss callback failed", zap.String("provider", name), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "回调验签失败"})
		return
	}

	values, err := url.ParseQuery(string(body))
	if err != nil {
		zap.L().Warn("parse oss callback body failed", zap.String("provider", name), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "解析回调参数失败"})
		return
	}
	filename := values.Get("filename")
	if filename == "" {
		zap.L().Warn("oss callback missing filename", zap.String("provider", name), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "缺少 filename 参数"})
		return
	}

	cred, ok := h.creds[name]
	if !ok {
		zap.L().Error("oss provider credentials not configured", zap.String("provider", name), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "回调处理失败"})
		return
	}
	fileURL := strings.TrimRight(cred.Host, "/") + "/" + filename

	zap.L().Info("oss callback verified",
		zap.String("provider", name),
		zap.String("filename", filename),
		zap.String("size", values.Get("size")),
		zap.String("mimeType", values.Get("mimeType")),
		zap.String("height", values.Get("height")),
		zap.String("width", values.Get("width")),
		tracing.WithTraceID(c.Request.Context()),
	)
	c.JSON(http.StatusOK, gin.H{"url": fileURL})
}

// Health 健康检查。
func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
