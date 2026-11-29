package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

type LongshineRequest struct {
	Amount        int64  `json:"amount"`
	PaymentMethod string `json:"payment_method"`
}

func optionStringValue(key string) string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[key])
}

// longshineOrderCurrency 收银台下单币种：优先独立配置，其次跟随站点展示币种。
func longshineOrderCurrency(cfg *service.LongshineConfig) string {
	if c := optionStringValue("LongshineCurrency"); c != "" {
		return strings.ToUpper(c)
	}
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeUSD:
		return "USD"
	case operation_setting.QuotaDisplayTypeCNY:
		return "CNY"
	}
	if cfg.SettlementCurrency != "" {
		return cfg.SettlementCurrency
	}
	return "USD"
}

// RequestLongshinePay Longshine 下单：返回收银台跳转地址（pay_link）。
func RequestLongshinePay(c *gin.Context) {
	cfg := service.GetLongshineConfig()
	if cfg == nil {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}

	var req LongshineRequest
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

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	payMoney := getPayMoney(req.Amount, group)
	if payMoney <= 0 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return
	}

	// 前端按钮的 type 是 longshine（我们自己的标识），不能直接当网关的 paymentMethodType 下发；
	// 空字符串表示不限制支付方式，由收银台按已开通能力展示。
	payMethod := strings.TrimSpace(req.PaymentMethod)
	if strings.EqualFold(payMethod, service.LongshineProvider) || payMethod == "*" {
		payMethod = ""
	}

	callBackAddress := service.GetCallbackAddress()
	returnURL, _ := url.Parse(callBackAddress + "/wallet")
	tradeNo := fmt.Sprintf("USR%dNO%s%d", id, common.GetRandomString(6), time.Now().Unix())

	placed, placeErr := service.PlaceLongshineOrder(cfg, &service.LongshinePlaceOrderReq{
		TradeNo:       tradeNo,
		PayMoney:      payMoney,
		Currency:      longshineOrderCurrency(cfg),
		PaymentMethod: payMethod,
		RedirectURL:   returnURL.String(),
		Description:   fmt.Sprintf("TUC%d", req.Amount),
		BuyerRef:      fmt.Sprintf("U%d", id),
	})
	if placeErr != nil {
		logger.LogError(c.Request.Context(), common.LogText("Longshine failed to start payment user_id=%d trade_no=%s error=%q", id, tradeNo, placeErr.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}

	topUp := &model.TopUp{
		UserId:          id,
		Amount:          req.Amount,
		Money:           payMoney,
		TradeNo:         tradeNo,
		PaymentMethod:   req.PaymentMethod,
		PaymentProvider: service.LongshineProvider,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	if err := topUp.Insert(); err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Longshine failed to create top-up order user_id=%d trade_no=%s error=%q", id, tradeNo, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}

	logger.LogInfo(c.Request.Context(), common.LogText("Longshine top-up order created user_id=%d trade_no=%s payment_order_id=%s status=%s money=%.2f", id, tradeNo, placed.PaymentOrderID, placed.PaymentStatus, payMoney))

	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"pay_link": placed.CheckoutURL,
			"trade_no": tradeNo,
		},
	})
}

// LongshineNotify 回调：先按原始字节验签，再解析；探测与退款通知走不同分支。
func LongshineNotify(c *gin.Context) {
	respond := func(status int, msg string) { c.String(status, msg) }

	verifyCfg := service.GetLongshineVerifyConfig()
	if verifyCfg == nil {
		logger.LogError(c.Request.Context(), common.LogText("Longshine webhook arrived but LongshinePublicKey is not configured"))
		respond(http.StatusServiceUnavailable, "public key not configured")
		return
	}

	rawBody, err := c.GetRawData()
	if err != nil {
		respond(http.StatusBadRequest, "invalid body")
		return
	}

	eventID := c.GetHeader("X-LS-Event-Id")
	timestamp := c.GetHeader("X-LS-Timestamp")
	nonce := c.GetHeader("X-LS-Nonce")
	signature := c.GetHeader("X-LS-Signature")
	keyID := c.GetHeader("X-LS-Key-Id")

	if keyID != "" && verifyCfg.KeyID != "" && keyID != verifyCfg.KeyID {
		logger.LogWarn(c.Request.Context(), common.LogText("Longshine webhook keyId mismatch incoming=%s expected=%s", keyID, verifyCfg.KeyID))
	}

	if !service.VerifyLongshineCallback(verifyCfg.LongshinePublicKey, eventID, timestamp, nonce, rawBody, signature) {
		preview := string(rawBody)
		if len(preview) > 320 {
			preview = preview[:320]
		}
		logger.LogWarn(c.Request.Context(), common.LogText("Longshine webhook signature verification failed event_id=%s body_preview=%q", eventID, preview))
		respond(http.StatusUnauthorized, "invalid signature")
		return
	}

	var body map[string]any
	if err := json.Unmarshal(rawBody, &body); err != nil {
		respond(http.StatusBadRequest, "invalid json")
		return
	}

	eventType, _ := body["eventType"].(string)
	switch eventType {
	case service.LongshineEventProbe:
		respond(http.StatusOK, "ok")
		return
	case service.LongshineEventRefund:
		// Go 版暂未实现退款流程，签收避免上游无限重投。
		refundID, _ := body["refundId"].(string)
		logger.LogWarn(c.Request.Context(), common.LogText("Longshine refund notify acknowledged without local refund flow refund_id=%s", refundID))
		respond(http.StatusOK, "ok")
		return
	case service.LongshineEventPayment:
		if !service.LongshineShouldCredit(body) {
			paymentStatus, _ := body["paymentStatus"].(string)
			logger.LogInfo(c.Request.Context(), common.LogText("Longshine payment notify ignored status=%s", paymentStatus))
			respond(http.StatusOK, "ok")
			return
		}
		tradeNo, _ := body["merchantOrderId"].(string)
		tradeNo = strings.TrimSpace(tradeNo)
		if tradeNo == "" {
			respond(http.StatusBadRequest, "missing merchantOrderId")
			return
		}
		if _, ok := service.LongshineNotifyMoney(body); !ok {
			respond(http.StatusBadRequest, "invalid amount")
			return
		}
		LockOrder(tradeNo)
		defer UnlockOrder(tradeNo)
		alreadyDone, err := model.RechargeByProvider(tradeNo, "", c.ClientIP(), service.LongshineProvider)
		if err != nil {
			switch {
			case errors.Is(err, model.ErrTopUpNotFound):
				logger.LogWarn(c.Request.Context(), common.LogText("Longshine callback order not found trade_no=%s", tradeNo))
				respond(http.StatusBadRequest, "order not found")
			case errors.Is(err, model.ErrPaymentMethodMismatch):
				logger.LogWarn(c.Request.Context(), common.LogText("Longshine order payment gateway mismatch trade_no=%s", tradeNo))
				respond(http.StatusBadRequest, "provider mismatch")
			case errors.Is(err, model.ErrTopUpStatusInvalid):
				logger.LogWarn(c.Request.Context(), common.LogText("Longshine order status invalid trade_no=%s", tradeNo))
				respond(http.StatusOK, "ok")
			default:
				logger.LogError(c.Request.Context(), common.LogText("Longshine top-up processing failed trade_no=%s error=%q", tradeNo, err.Error()))
				respond(http.StatusServiceUnavailable, "credit failed")
			}
			return
		}
		if alreadyDone {
			logger.LogInfo(c.Request.Context(), common.LogText("Longshine duplicate callback ignored trade_no=%s", tradeNo))
		} else {
			logger.LogInfo(c.Request.Context(), common.LogText("Longshine top-up succeeded trade_no=%s", tradeNo))
		}
		respond(http.StatusOK, "ok")
		return
	default:
		respond(http.StatusBadRequest, "unknown eventType")
	}
}
