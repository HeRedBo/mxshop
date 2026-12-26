package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/smartwalle/alipay/v3"
	"go.uber.org/zap"

	orderv1 "github.com/HeRedBo/mxshop/api/proto/order/v1"
	"github.com/HeRedBo/mxshop/pkg/tracing"
)

// buildAlipayURL 生成支付宝电脑网站支付链接；未配置或密钥不可用时降级返回空串。
func (h *Handler) buildAlipayURL(ctx context.Context, orderSn string, totalCents int64) string {
	if h.aliPay.AppID == "" || h.aliPay.PrivateKey == "" {
		return ""
	}

	client, err := alipay.New(h.aliPay.AppID, h.aliPay.PrivateKey, false)
	if err != nil {
		zap.L().Warn("init alipay client failed, skip alipay_url", zap.Error(err), tracing.WithTraceID(ctx))
		return ""
	}
	if h.aliPay.AliPublicKey != "" {
		if err := client.LoadAliPayPublicKey(h.aliPay.AliPublicKey); err != nil {
			zap.L().Warn("load alipay public key failed, skip alipay_url", zap.Error(err), tracing.WithTraceID(ctx))
			return ""
		}
	}

	p := alipay.TradePagePay{}
	p.NotifyURL = h.aliPay.NotifyURL
	p.ReturnURL = h.aliPay.ReturnURL
	p.Subject = "慕学生鲜订单-" + orderSn
	p.OutTradeNo = orderSn
	p.TotalAmount = strconv.FormatFloat(float64(totalCents)/100, 'f', 2, 64)
	p.ProductCode = "FAST_INSTANT_TRADE_PAY"

	u, err := client.TradePagePay(p)
	if err != nil {
		zap.L().Warn("trade page pay failed, skip alipay_url", zap.Error(err), tracing.WithTraceID(ctx))
		return ""
	}
	return u.String()
}

// AlipayNotify 处理支付宝异步回调通知。
func (h *Handler) AlipayNotify(c *gin.Context) {
	if h.aliPay.AppID == "" || h.aliPay.AliPublicKey == "" {
		zap.L().Warn("alipay not configured, reject notify", tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "支付宝未配置"})
		return
	}

	client, err := alipay.New(h.aliPay.AppID, h.aliPay.PrivateKey, false)
	if err != nil {
		zap.L().Error("init alipay client failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "支付宝回调验签失败"})
		return
	}
	if err := client.LoadAliPayPublicKey(h.aliPay.AliPublicKey); err != nil {
		zap.L().Error("load alipay public key failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "支付宝回调验签失败"})
		return
	}

	noti, err := client.GetTradeNotification(c.Request)
	if err != nil {
		zap.L().Warn("alipay notify verify failed", zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		c.JSON(http.StatusBadRequest, gin.H{"msg": "支付宝回调验签失败"})
		return
	}

	if _, err := h.orderSrv.UpdateOrderStatus(c.Request.Context(), &orderv1.OrderStatus{
		OrderSn: noti.OutTradeNo,
		Status:  string(noti.TradeStatus),
	}); err != nil {
		zap.L().Error("update order status failed", zap.String("out_trade_no", noti.OutTradeNo), zap.Error(err), tracing.WithTraceID(c.Request.Context()))
		handleGrpcErrorToHttp(c, err)
		return
	}

	zap.L().Info("支付宝回调处理成功",
		zap.String("out_trade_no", noti.OutTradeNo),
		zap.String("trade_status", string(noti.TradeStatus)),
		tracing.WithTraceID(c.Request.Context()),
	)
	c.String(http.StatusOK, "success")
}
