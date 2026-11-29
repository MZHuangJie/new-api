package service

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// 通联收银宝扫码支付：RSA(SHA1WithRSA) 签名、统一下单、异步通知。
// 下单 POST {gateway}/apiweb/unitorder/pay；回调由 controller 处理。

const (
	AllinpayProvider       = "allinpay"
	allinpayPayPath        = "/apiweb/unitorder/pay"
	allinpayDefaultGateway = "https://vsp.allinpay.com"
	allinpaySignType       = "RSA"
	allinpayVersion        = "11"
	allinpayValidMinutes   = "30"
	allinpayTrxOK          = "0000"
)

// AllinpayConfig 通联配置，全部来自 options（沿用旧版键名，迁移后的数据可直接复用）。
type AllinpayConfig struct {
	Cusid      string
	Appid      string
	PrivateKey string
	PublicKey  string
	Gateway    string
}

func allinpayOption(key string) string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[key])
}

// GetallinpayConfig 配置不完整时返回 nil，表示通联未启用。
func GetallinpayConfig() *AllinpayConfig {
	cusid := allinpayOption("AllinpayCusid")
	appid := allinpayOption("AllinpayAppid")
	priv := allinpayOption("AllinpayPrivateKey")
	pub := allinpayOption("AllinpayPublicKey")
	if cusid == "" || appid == "" || priv == "" || pub == "" {
		return nil
	}
	gateway := allinpayOption("AllinpayGateway")
	if gateway == "" {
		gateway = allinpayDefaultGateway
	}
	return &AllinpayConfig{
		Cusid:      cusid,
		Appid:      appid,
		PrivateKey: priv,
		PublicKey:  pub,
		Gateway:    strings.TrimRight(gateway, "/"),
	}
}

// YuanToFen 元转分，四舍五入。
func YuanToFen(yuan float64) string {
	return fmt.Sprintf("%d", int64(yuan*100+0.5))
}

// FenToYuan 分转元。
func FenToYuan(fen string) (float64, bool) {
	var n int64
	if _, err := fmt.Sscan(strings.TrimSpace(fen), &n); err != nil {
		return 0, false
	}
	return float64(n) / 100.0, true
}

// AllinpaySignString 按 key 升序拼接 k=v，跳过空值和 sign。
func AllinpaySignString(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return strings.Join(parts, "&")
}

func pemBytes(raw string) ([]byte, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(raw)))
	if block == nil {
		return nil, errors.New("invalid PEM data")
	}
	return block.Bytes, nil
}

// decodeKeyBytes 兼容「纯 base64 正文、没有 PEM 头」的密钥存储形式
// （旧版 Rust 站点就是这么存的，直接当 PEM 解析会失败）。
func decodeKeyBytes(raw string) ([]byte, error) {
	compact := strings.Join(strings.Fields(raw), "")
	der, err := base64.StdEncoding.DecodeString(compact)
	if err != nil {
		return nil, errors.New("密钥不是合法 Base64")
	}
	return der, nil
}

func parseAllinpayPrivateKey(raw string) (*rsa.PrivateKey, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "BEGIN") {
		der, err := pemBytes(raw)
		if err != nil {
			return nil, err
		}
		return parseRSAPrivateDER(der)
	}
	der, err := decodeKeyBytes(raw)
	if err != nil {
		return nil, err
	}
	return parseRSAPrivateDER(der)
}

func parseRSAPrivateDER(der []byte) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("private key is not RSA")
	}
	return x509.ParsePKCS1PrivateKey(der)
}

func parseAllinpayPublicKey(raw string) (*rsa.PublicKey, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "BEGIN RSA PUBLIC KEY") {
		der, err := pemBytes(raw)
		if err != nil {
			return nil, err
		}
		return x509.ParsePKCS1PublicKey(der)
	}
	if strings.Contains(raw, "BEGIN") {
		der, err := pemBytes(raw)
		if err != nil {
			return nil, err
		}
		return parseRSAPublicDER(der)
	}
	der, err := decodeKeyBytes(raw)
	if err != nil {
		return nil, err
	}
	return parseRSAPublicDER(der)
}

func parseRSAPublicDER(der []byte) (*rsa.PublicKey, error) {
	if key, err := x509.ParsePKIXPublicKey(der); err == nil {
		if rsaKey, ok := key.(*rsa.PublicKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("public key is not RSA")
	}
	return x509.ParsePKCS1PublicKey(der)
}

// AllinpaySign 对参数签名（SHA1WithRSA，base64）。
func AllinpaySign(params map[string]string, privatePEM string) (string, error) {
	key, err := parseAllinpayPrivateKey(privatePEM)
	if err != nil {
		return "", err
	}
	digest := sha1.Sum([]byte(AllinpaySignString(params)))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// AllinpayVerify 校验报文的 sign 字段。
func AllinpayVerify(params map[string]string, publicPEM string) error {
	sigB64 := strings.TrimSpace(params["sign"])
	if sigB64 == "" {
		return errors.New("missing sign")
	}
	key, err := parseAllinpayPublicKey(publicPEM)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return err
	}
	digest := sha1.Sum([]byte(AllinpaySignString(params)))
	return rsa.VerifyPKCS1v15(key, crypto.SHA1, digest[:], sig)
}

// AllinpayPaytype 充值页通道码映射为通联 paytype。
func AllinpayPaytype(method string) (string, bool) {
	switch method {
	case "allinpay_wxpay", "W01", "WECHATPAY", "WECHATPAY_HK", "wxpay":
		return "W01", true
	case "allinpay_alipay", "A01", "ALIPAY_CN", "ALIPAY_HK", "alipay":
		return "A01", true
	case "allinpay_union", "U01":
		return "U01", true
	}
	return "", false
}

// AllinpayPlaceOrder 统一下单，成功返回二维码内容（payinfo）。
func AllinpayPlaceOrder(cfg *AllinpayConfig, tradeNo string, payMoney float64, paytype string, notifyURL string, body string) (string, error) {
	params := map[string]string{
		"cusid":      cfg.Cusid,
		"appid":      cfg.Appid,
		"version":    allinpayVersion,
		"trxamt":     YuanToFen(payMoney),
		"reqsn":      tradeNo,
		"paytype":    paytype,
		"randomstr":  common.GetRandomString(16),
		"body":       body,
		"notify_url": notifyURL,
		"validtime":  allinpayValidMinutes,
		"signtype":   allinpaySignType,
	}
	sign, err := AllinpaySign(params, cfg.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("sign failed: %w", err)
	}
	params["sign"] = sign

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.PostForm(cfg.Gateway+allinpayPayPath, form)
	if err != nil {
		return "", fmt.Errorf("request allinpay failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read allinpay response failed: %w", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", errors.New("支付网关返回了无法解析的内容")
	}
	result := make(map[string]string, len(parsed))
	for k, v := range parsed {
		if s, ok := v.(string); ok && s != "" {
			result[k] = s
		}
	}
	if _, hasSign := result["sign"]; hasSign {
		if err := AllinpayVerify(result, cfg.PublicKey); err != nil {
			return "", errors.New("支付网关响应签名无效")
		}
	}
	if result["retcode"] != "SUCCESS" {
		msg := result["retmsg"]
		if msg == "" {
			msg = result["errmsg"]
		}
		if msg == "" {
			msg = "下单失败"
		}
		return "", errors.New(msg)
	}
	payinfo := strings.TrimSpace(result["payinfo"])
	if payinfo == "" {
		return "", errors.New("未返回支付二维码")
	}
	return payinfo, nil
}

// CurrentPaymentProvider 站点级支付通道开关：allinpay / longshine / 空（沿用 Epay）。
func CurrentPaymentProvider() string {
	return strings.ToLower(allinpayOption("PaymentProvider"))
}

// AllinpayShouldCredit 只有交易成功状态才入账。
func AllinpayShouldCredit(params map[string]string) bool {
	return strings.TrimSpace(params["trxstatus"]) == allinpayTrxOK
}
