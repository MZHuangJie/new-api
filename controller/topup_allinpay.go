package controller

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type AllinpayRequest struct {
	Amount        int64  `json:"amount"`
	PaymentMethod string `json:"payment_method"`
}

// RequestAllinpayPay 通联扫码下单：返回二维码内容 + 自托管付款页地址。
// 前端沿用 epay 的提交方式（submitPaymentForm），会在新标签页打开付款页。
func RequestAllinpayPay(c *gin.Context) {
	cfg := service.GetallinpayConfig()
	if cfg == nil {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}

	var req AllinpayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if req.Amount < getMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getMinTopup()}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}

	paytype, ok := service.AllinpayPaytype(req.PaymentMethod)
	if !ok {
		paymentError(c, common.NewMessage("Payment method does not exist"))
		return
	}

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	payMoney := getPayMoney(req.Amount, group)
	if payMoney < 0.01 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return
	}

	callBackAddress := service.GetCallbackAddress()
	tradeNo := fmt.Sprintf("USR%dNO%s%d", id, common.GetRandomString(6), time.Now().Unix())
	notifyUrl, _ := url.Parse(callBackAddress + "/api/user/allinpay/notify")

	payinfo, err := service.AllinpayPlaceOrder(cfg, tradeNo, payMoney, paytype, notifyUrl.String(), fmt.Sprintf("TUC%d", req.Amount))
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Allinpay failed to start payment user_id=%d trade_no=%s payment_method=%s amount=%d error=%q", id, tradeNo, req.PaymentMethod, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}

	amount := req.Amount
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		// 与 epay 保持一致：按 token 展示时换算成额度
		dAmount := decimal.NewFromInt(int64(amount))
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		amount = dAmount.Div(dQuotaPerUnit).IntPart()
	}

	topUp := &model.TopUp{
		UserId:          id,
		Amount:          amount,
		Money:           payMoney,
		TradeNo:         tradeNo,
		PaymentMethod:   req.PaymentMethod,
		PaymentProvider: service.AllinpayProvider,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	if err := topUp.Insert(); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Allinpay failed to create top-up order user_id=%d trade_no=%s error=%q", id, tradeNo, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}

	logger.LogInfo(c.Request.Context(), common.LogText("Allinpay top-up order created user_id=%d trade_no=%s payment_method=%s paytype=%s amount=%d money=%.2f", id, tradeNo, req.PaymentMethod, paytype, req.Amount, payMoney))

	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"url":     callBackAddress + "/api/user/allinpay/paypage",
		"data": gin.H{
			"trade_no": tradeNo,
			"payinfo":  payinfo,
			"money":    fmt.Sprintf("%.2f", payMoney),
		},
	})
}

// AllinpayPayPage 自托管付款页：把 payinfo 渲染成二维码。
func AllinpayPayPage(c *gin.Context) {
	payinfo := c.PostForm("payinfo")
	tradeNo := c.PostForm("trade_no")
	money := c.PostForm("money")
	if payinfo == "" {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, "<html><body style=\"font-family:sans-serif;text-align:center;padding:48px\">支付参数缺失，请回充值页重试。<br/>Payment parameters missing.</body></html>")
		return
	}

	code, err := qr.Encode(payinfo, qr.M, qr.Auto)
	if err == nil {
		code, err = barcode.Scale(code, 280, 280)
	}
	if err != nil {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, "<html><body style=\"font-family:sans-serif;text-align:center;padding:48px\">二维码生成失败，请回充值页重试。</body></html>")
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, code); err != nil {
		c.String(http.StatusOK, "<html><body>二维码生成失败</body></html>")
		return
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())

	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>扫码支付</title>
<style>
  body{margin:0;padding:40px 16px;background:#f7f7f7;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,"PingFang SC","Microsoft YaHei",sans-serif;color:#222;}
  .card{max-width:420px;margin:0 auto;background:#fff;border:1px solid #eee;border-radius:16px;padding:28px 24px;text-align:center;box-shadow:0 2px 16px rgba(0,0,0,.05);}
  h1{font-size:19px;margin:0 0 6px;font-weight:700;}
  .amount{font-size:30px;font-weight:800;color:#F29800;margin:14px 0 4px;}
  .tip{color:#888;font-size:13px;line-height:1.7;margin-top:14px;}
  .no{color:#aaa;font-size:12px;margin-top:18px;word-break:break-all;}
  img{width:280px;height:280px;image-rendering:pixelated;}
</style></head>
<body><div class="card">
  <h1 id="title">请使用手机扫码支付</h1>
  <div class="amount">¥%s</div>
  <div id="qr"><img src="%s" alt="payment qrcode"></div>
  <div class="tip" id="tip">支付完成后本页会自动提示，无需手动刷新。<br/>This page will update automatically after payment.</div>
  <div class="no">订单号 / Order: %s</div>
</div>
<script>
(function(){
  var tn = %q;
  var done = false;
  function markPaid(){
    if (done) return;
    done = true;
    document.getElementById("title").textContent = "支付成功";
    document.getElementById("qr").innerHTML = '<div style="height:280px;display:flex;align-items:center;justify-content:center;font-size:72px;color:#22c55e">\u2713</div>';
    document.getElementById("tip").innerHTML = "余额已到账，本页即将自动关闭。";
    try { if (window.opener && !window.opener.closed) window.opener.location.reload(); } catch (e) {}
    setTimeout(function(){ window.close(); }, 1800);
  }
  function poll(){
    if (done) return;
    fetch("/api/user/allinpay/status?trade_no=" + encodeURIComponent(tn), {cache:"no-store"})
      .then(function(r){ return r.json(); })
      .then(function(d){ if (d && d.data && d.data.paid) markPaid(); })
      .catch(function(){});
  }
  poll();
  setInterval(poll, 2000);
})();
</script>
</body></html>`, html.EscapeString(money), dataURI, html.EscapeString(tradeNo), tradeNo)

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, page)
}

// AllinpayPayStatus 付款页轮询用：按订单号查询支付状态。
// 公开路由：订单号随机不可猜，且只返回状态，不泄露用户与金额。
func AllinpayPayStatus(c *gin.Context) {
	tradeNo := strings.TrimSpace(c.Query("trade_no"))
	if tradeNo == "" {
		tradeNo = strings.TrimSpace(c.PostForm("trade_no"))
	}
	if tradeNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "missing trade_no"})
		return
	}
	var topUp model.TopUp
	if err := model.DB.Where("trade_no = ?", tradeNo).First(&topUp).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "order not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"status": topUp.Status,
			"paid":   topUp.Status == common.TopUpStatusSuccess,
		},
	})
}

// AllinpayNotify 通联异步通知：验签 → 校验交易状态 → 入账。
func AllinpayNotify(c *gin.Context) {
	respond := func(msg string) { _, _ = c.Writer.Write([]byte(msg)) }

	if err := c.Request.ParseForm(); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Allinpay webhook failed to parse form client_ip=%s error=%q", c.ClientIP(), err.Error()))
		respond("fail")
		return
	}
	params := map[string]string{}
	for k := range c.Request.PostForm {
		params[k] = c.Request.PostForm.Get(k)
	}

	cfg := service.GetallinpayConfig()
	if cfg == nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Allinpay webhook rejected: provider not configured client_ip=%s", c.ClientIP()))
		respond("fail")
		return
	}
	if err := service.AllinpayVerify(params, cfg.PublicKey); err != nil {
		logger.LogWarn(c.Request.Context(), common.LogText("Allinpay webhook signature verification failed client_ip=%s error=%q", c.ClientIP(), err.Error()))
		respond("fail")
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Allinpay webhook received reqsn=%s trxstatus=%s client_ip=%s", params["reqsn"], params["trxstatus"], c.ClientIP()))

	if !service.AllinpayShouldCredit(params) {
		respond("success")
		return
	}

	tradeNo := params["reqsn"]
	if tradeNo == "" {
		tradeNo = params["cusorderid"]
	}
	if tradeNo == "" {
		respond("fail")
		return
	}

	LockOrder(tradeNo)
	defer UnlockOrder(tradeNo)
	alreadyDone, err := model.RechargeByProvider(tradeNo, params["paytype"], c.ClientIP(), service.AllinpayProvider)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrTopUpNotFound):
			logger.LogWarn(c.Request.Context(), common.LogText("Allinpay callback order not found trade_no=%s", tradeNo))
		case errors.Is(err, model.ErrPaymentMethodMismatch):
			logger.LogWarn(c.Request.Context(), common.LogText("Allinpay order payment gateway mismatch trade_no=%s", tradeNo))
		case errors.Is(err, model.ErrTopUpStatusInvalid):
			logger.LogWarn(c.Request.Context(), common.LogText("Allinpay order status invalid trade_no=%s", tradeNo))
		default:
			logger.LogError(c.Request.Context(), common.LogText("Allinpay top-up processing failed trade_no=%s error=%q", tradeNo, err.Error()))
		}
		respond("fail")
		return
	}
	if alreadyDone {
		logger.LogInfo(c.Request.Context(), common.LogText("Allinpay duplicate callback ignored trade_no=%s", tradeNo))
	} else {
		logger.LogInfo(c.Request.Context(), common.LogText("Allinpay top-up succeeded trade_no=%s", tradeNo))
	}
	respond("success")
}

