package service

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Longshine（朗新跨境收银台，背后是 Antom Hosted Checkout）：
// 请求用商户 RSA 私钥 SHA256withRSA 加签（5 个 X-LS-* 头），
// 回调用朗新公钥按 LS-CALLBACK 签名串验签。

const (
	LongshineProvider      = "longshine"
	LongshineDefaultRegion = "SG"
	LongshineEventProbe    = "CONNECTIVITY_PROBE"
	LongshineEventPayment  = "PAYMENT_RESULT"
	LongshineEventRefund   = "REFUND_RESULT"
)

type LongshineConfig struct {
	BaseURL            string
	MerchantID         string
	Region             string
	KeyID              string
	MerchantPrivateKey string
	SettlementCurrency string
}

// LongshineVerifyConfig 收通知只需朗新公钥：连通性探测往往早于商户拿到下单凭据。
type LongshineVerifyConfig struct {
	KeyID              string
	LongshinePublicKey string
}

func GetLongshineVerifyConfig() *LongshineVerifyConfig {
	pub := allinpayOption("LongshinePublicKey")
	if pub == "" {
		return nil
	}
	return &LongshineVerifyConfig{
		KeyID:              allinpayOption("LongshineKeyId"),
		LongshinePublicKey: pub,
	}
}

func isSafePathSegment(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func GetLongshineConfig() *LongshineConfig {
	baseURL := strings.TrimRight(allinpayOption("LongshineBaseUrl"), "/")
	merchantID := allinpayOption("LongshineMerchantId")
	keyID := allinpayOption("LongshineKeyId")
	priv := allinpayOption("LongshineMerchantPrivateKey")
	if allinpayOption("LongshinePublicKey") == "" {
		return nil
	}
	if baseURL == "" || merchantID == "" || keyID == "" || priv == "" || !isSafePathSegment(merchantID) {
		return nil
	}
	region := strings.ToUpper(allinpayOption("LongshineRegion"))
	if region == "" {
		region = LongshineDefaultRegion
	}
	return &LongshineConfig{
		BaseURL:            baseURL,
		MerchantID:         merchantID,
		Region:             region,
		KeyID:              keyID,
		MerchantPrivateKey: priv,
		SettlementCurrency: strings.ToUpper(allinpayOption("LongshineSettlementCurrency")),
	}
}

// ---------- 金额 ----------

func longshineCurrencyExponent(currency string) int {
	switch strings.ToUpper(currency) {
	case "JPY", "KRW", "VND", "CLP", "ISK", "UGX":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	}
	return 2
}

func ToMinorUnits(major float64, currency string) string {
	scale := math.Pow(10, float64(longshineCurrencyExponent(currency)))
	return strconv.FormatInt(int64(math.Round(major*scale)), 10)
}

func FromMinorUnits(value string, currency string) (float64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, false
	}
	scale := math.Pow(10, float64(longshineCurrencyExponent(currency)))
	return float64(n) / scale, true
}

// ---------- 签名 ----------

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func NewLongshineNonce() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func BuildLongshineRequestString(method, path, timestamp, nonce string, body []byte) string {
	return strings.Join([]string{
		"LS-REQUEST",
		strings.ToUpper(method),
		path,
		timestamp,
		nonce,
		sha256Hex(body),
	}, "\n")
}

func BuildLongshineCallbackString(eventID, timestamp, nonce string, body []byte) string {
	return strings.Join([]string{
		"LS-CALLBACK",
		eventID,
		timestamp,
		nonce,
		sha256Hex(body),
	}, "\n")
}

func rsaSHA256Sign(privatePEM, content string) ([]byte, error) {
	key, err := parseAllinpayPrivateKey(privatePEM)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(content))
	return rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
}

func rsaSHA256Verify(publicPEM, content string, sig []byte) error {
	key, err := parseAllinpayPublicKey(publicPEM)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(content))
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig)
}

func SignLongshineRequest(privatePEM, method, path, timestamp, nonce string, body []byte) (string, error) {
	content := BuildLongshineRequestString(method, path, timestamp, nonce, body)
	raw, err := rsaSHA256Sign(privatePEM, content)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func VerifyLongshineCallback(publicPEM, eventID, timestamp, nonce string, body []byte, signature string) bool {
	if publicPEM == "" || timestamp == "" || nonce == "" || signature == "" {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	content := BuildLongshineCallbackString(eventID, timestamp, nonce, body)
	return rsaSHA256Verify(publicPEM, content, raw) == nil
}

// ---------- 下单 ----------

type LongshinePlaceOrderReq struct {
	TradeNo       string
	PayMoney      float64
	Currency      string
	PaymentMethod string
	RedirectURL   string
	Description   string
	BuyerRef      string
}

type LongshinePlacedOrder struct {
	CheckoutURL    string
	PaymentOrderID string
	PaymentStatus  string
}

func longshinePaymentsPath(cfg *LongshineConfig) string {
	return fmt.Sprintf("/api/v1/merchants/%s/payments", cfg.MerchantID)
}

func buildLongshinePayBody(cfg *LongshineConfig, req *LongshinePlaceOrderReq) map[string]any {
	body := map[string]any{
		"region":           cfg.Region,
		"merchantOrderId":  req.TradeNo,
		"requestId":        req.TradeNo,
		"currency":         req.Currency,
		"amountValue":      ToMinorUnits(req.PayMoney, req.Currency),
		"orderDescription": req.Description,
		"returnUrl":        req.RedirectURL,
	}
	if cfg.SettlementCurrency != "" {
		body["settlementCurrency"] = cfg.SettlementCurrency
	}
	method := strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	if method != "" && method != "*" && method != "AUTO" {
		body["availablePaymentMethods"] = []map[string]any{
			{"paymentMethodType": method, "paymentMethodOrder": 1},
		}
	}
	if buyer := strings.TrimSpace(req.BuyerRef); buyer != "" {
		body["buyer"] = map[string]any{"referenceBuyerId": buyer}
	}
	return body
}

func longshineCall(cfg *LongshineConfig, httpMethod, path string, body any) (map[string]any, error) {
	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("serialize failed: %w", err)
		}
	}
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nonce := NewLongshineNonce()
	signature, err := SignLongshineRequest(cfg.MerchantPrivateKey, httpMethod, path, timestamp, nonce, bodyBytes)
	if err != nil {
		return nil, fmt.Errorf("sign failed: %w", err)
	}

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequest(httpMethod, cfg.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-LS-Merchant-Id", cfg.MerchantID)
	req.Header.Set("X-LS-Key-Id", cfg.KeyID)
	req.Header.Set("X-LS-Timestamp", timestamp)
	req.Header.Set("X-LS-Nonce", nonce)
	req.Header.Set("X-LS-Signature", signature)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request longshine failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read longshine response failed: %w", err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		preview := string(raw)
		if len(preview) > 160 {
			preview = preview[:160]
		}
		return nil, fmt.Errorf("支付网关返回了无法解析的内容: %s", preview)
	}
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	if success, exists := value["success"]; exists {
		if b, isBool := success.(bool); isBool && !b {
			ok = false
		}
	}
	if !ok {
		code, _ := value["errorCode"].(string)
		msg, _ := value["errorMessage"].(string)
		trace, _ := value["traceId"].(string)
		if msg == "" {
			msg = "支付网关返回失败"
		}
		detail := code + ": " + msg
		if trace != "" {
			detail += "（traceId=" + trace + "）"
		}
		return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, detail)
	}
	return value, nil
}

func extractLongshineCheckoutURL(value map[string]any) (string, error) {
	if success, exists := value["success"]; exists {
		if b, isBool := success.(bool); isBool && !b {
			code, _ := value["errorCode"].(string)
			msg, _ := value["errorMessage"].(string)
			if msg == "" {
				msg = "下单失败"
			}
			return "", fmt.Errorf("%s: %s", code, msg)
		}
	}
	if url, ok := value["checkoutUrl"].(string); ok && strings.TrimSpace(url) != "" {
		return strings.TrimSpace(url), nil
	}
	if data, ok := value["data"].(map[string]any); ok {
		if url, ok := data["checkoutUrl"].(string); ok && strings.TrimSpace(url) != "" {
			return strings.TrimSpace(url), nil
		}
	}
	return "", errors.New("未返回收银台地址")
}

func PlaceLongshineOrder(cfg *LongshineConfig, req *LongshinePlaceOrderReq) (*LongshinePlacedOrder, error) {
	path := longshinePaymentsPath(cfg)
	value, err := longshineCall(cfg, http.MethodPost, path, buildLongshinePayBody(cfg, req))
	if err != nil {
		return nil, err
	}
	paymentOrderID, _ := value["paymentOrderId"].(string)
	paymentStatus, _ := value["paymentStatus"].(string)
	checkoutURL, urlErr := extractLongshineCheckoutURL(value)
	if urlErr != nil {
		detail := urlErr.Error()
		if paymentStatus != "" {
			detail += "（paymentStatus=" + paymentStatus + "）"
		}
		return nil, errors.New(detail)
	}
	return &LongshinePlacedOrder{
		CheckoutURL:    checkoutURL,
		PaymentOrderID: paymentOrderID,
		PaymentStatus:  paymentStatus,
	}, nil
}

// LongshineShouldCredit 只有支付成功终态才入账；探测与退款通知不入账。
func LongshineShouldCredit(body map[string]any) bool {
	eventType, _ := body["eventType"].(string)
	paymentStatus, _ := body["paymentStatus"].(string)
	return eventType == LongshineEventPayment && paymentStatus == "SUCCESS"
}

// LongshineNotifyMoney 通知金额（最小单位 + 币种）换算成主单位字符串。
func LongshineNotifyMoney(body map[string]any) (string, bool) {
	amount, ok := body["amount"].(map[string]any)
	if !ok {
		return "", false
	}
	currency, _ := amount["currency"].(string)
	value, _ := amount["value"].(string)
	major, ok := FromMinorUnits(value, currency)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%.4f", major), true
}
