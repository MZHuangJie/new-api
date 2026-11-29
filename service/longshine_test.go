package service

import "testing"

// 官方文档《固定签名校验样例》v1.6 的测试向量（公开虚构值，仅用于离线校验）。
const (
	vecTime  = "1790568000000"
	vecNonce = "0123456789abcdef0123456789abcdef"
	vecPath  = "/api/v1/merchants/MERCHANT-DEMO/payments"
	vecBody  = `{"region":"SG","merchantOrderId":"ORDER-VECTOR-001","requestId":"PAY-VECTOR-001","currency":"SGD","amountValue":"1000","orderDescription":"测试订单","returnUrl":"https://merchant.example/checkout/return"}`
	vecSig   = "C2PZNV/8Fa6pcH+ucgM3hqWWDntO8XbWDHknE0VoB/Co2akv7/eFua2uHS0INnVwlV8VMPRQT9Ndm3RC9id50pkPOlvLx8SaFdKeZNumiFLkcrBcSoYJ+HcevdFxcSMIFSNRAR0ebFsDoDsqRngxS1NWw98gBWQHRkX7kt2Dh5DmukNJz4ON+7asdZt5UIEG1MNhQ2XoZuGyBrloMzZLm4iMm/TLFMxyMbP6tkRZyHTYXCDSuWPP5z3HD+qyuigYBZrM8vqn1P437HPtC0/f3pOcp434W/3DK6o1dYLN4kCWEAbpkg1hF7+MDvr47RGic6N2g0LSEhG8nn0S/XhVLg=="

	vecCbEvent = "11112222333344445555666677778888"
	vecCbBody  = `{"eventId":"11112222333344445555666677778888","eventType":"CONNECTIVITY_PROBE","occurredAt":"2026-09-28T04:00:00Z","traceId":"TRACE-VECTOR-001"}`
	vecCbSig   = "Yq5Ye4pHAtYqgydMSlzsrLlqN23BnFM+Nt3Id0G2pw3r5eCI4rHHSn9YNrhKf/aw76uGfKCtyiov2ptSo74j3wHErtrJb/qGLoacGj8ShEOgtdyhwyjOF5RclmKhod3paMooYWGt7Z4FiRWXjuPWV3kfyy6V/nB+LCfClFM7+dYagpiqJJHOuc8ukRMkyukGow8DMeCuYoOox6CdDx2Ao5jqEQF79IfNUIbOLai0ss+jbopXNqQKaHQhZ39mkhaAjtrm3BqwGeMxZxaSHpDuL35nzGMxeOFGM3yrG5fs8nCWSaciEvtb6BxDaedIbSnZQl1/lcP4kXOm+RRATU3teg=="
)

const vecPrivateKey = `-----BEGIN PRIVATE KEY-----
MIIEugIBADANBgkqhkiG9w0BAQEFAASCBKQwggSgAgEAAoIBAQCl4akWhn7aGJ3y
Jhqs4LqafXxtVsbJ3quXnKYLgEPUOLZu6usa9lsnF5V7z8VSR7WulwVfvWafEUxc
oW2KxuVN6A6s4S2NHdj0iHxI/V79lUahrq5LXtZYHvtMsPrRvPiwsUj6h3vm3pfn
FpgurGmTS4nW1UZ6/YzB58239T86++oGhL/chOYfL4JRZUEDN+Hzm/ZS1RUgHuu3
LsFvz9NKafFwlSzqWKhhTk/izdAosn60MehgA9oSCmfyvM7MQ4OhzNJvQVp8+YBA
/Y1YMGNo+u60OgufUPzAeRLxAMo2SkMBFRVCk/cdCLT6tnyj0tWT/0rtYvFQlb65
9GeNgvNFAgMBAAECgf8EbYGV7avKe927bkjyqbemvV1qOGbAp1uX2xaTjVjs0UFi
tI08qwFuibKecMKo75Zp5/NncCbNGCkcT91yAYfIDJRXs6sDmUhb6Ui9VLC0aXJO
iTBzJ+o7b+2annQTenfTlOfdyBVb6ZUka0tPSPWIePu06vx2oU313w90BEKBJdfs
w2nXJCZaKdJPDd1L057N/lMYBbPB4+1siN7b6KiDgv5VrRaYh2PlMYlHcWpZ08n6
P/TUd/kjj7H0e5f9CvGAAhNdhRMD15h0ncdJhJFPxvPuGu/Srig5XFIOpY9nBqmt
jTIm17Uk7+LA+G9ZgVIuCTcuPw/jQiAKFxKU10MCgYEA1Rlkiqo/OJXOL99LkPr6
fYUy+S9B+syjw7CI8i2a+DDOOFLnDnr2++hM3iIv1LcEDhfvIv/gbxc3iThhnlGg
d6//V5DRWIOeuqyGP+I+4Mn2mwDVv2vvVELYPCU6g16NpVwjdLjtpOozl1SGXAEN
rYzbeOQSNvykz8bpfEeZDmMCgYEAx0bIm3ToYttOU30AdzMIUwY+rvEd3eXeYO8X
p4jpSCX5HIe3P/Rb8/88NFc/R9j6XvI4wmLymObMmW8B8x4cPEsJFXb1ZJJWoXON
wXdUm73OthUeW2DyA3z2lTDnV7uIOFg7CVADAYTT/YYckYXLQFEt+98JMi72sdg+
6xc0dDcCgYB+MoJ7J+U2wmiPqyIaIreS+/262gSt3OCis/n1yZI7ptOJQXc5+RIp
DmHvLrm6tAN/wSbKSFQGFe66oZwV4Osx1hVWKxn+3Dt0+1SpondwMcqL8suih+38
rXVW8Qkc4TLrGYyZxCZgAp444UKMW8dY3tDeX9p1m9qSfY6qHdCDVwKBgF8NKEre
bKoaqTWxfjNdKC9R3zxazkA1kOjzonjLGVrMohI1ufbLe8DakcD1jL2chXAcYW52
+/hqvlTBWlC4oAcyU1blsw8Rrji8gXUykiznUF4RnLVBfK6lQIjRFsgGL2eQzjgW
7hgfX26iNaZEBzraffCR5jUFqa4S05AXNXHpAoGAB8iWAyKzSAqIn1r8xZR6NWJX
KU32Mh+8Zu2pbpFGW/jR5tgJm2EDY0SKqwnGIDo+S+5aei3oEnxtnmZz+owgHZsT
ZGVfZdXNkxMtSzuZP/8NOLy/ugZptWsQ+tkm5YOiFQ+WPJO+PgOPj2P6o3pK0sOi
qBoUSpCOvaQysofl0I4=
-----END PRIVATE KEY-----`

const vecPublicKey = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEApeGpFoZ+2hid8iYarOC6
mn18bVbGyd6rl5ymC4BD1Di2burrGvZbJxeVe8/FUke1rpcFX71mnxFMXKFtisbl
TegOrOEtjR3Y9Ih8SP1e/ZVGoa6uS17WWB77TLD60bz4sLFI+od75t6X5xaYLqxp
k0uJ1tVGev2MwefNt/U/OvvqBoS/3ITmHy+CUWVBAzfh85v2UtUVIB7rty7Bb8/T
SmnxcJUs6lioYU5P4s3QKLJ+tDHoYAPaEgpn8rzOzEODoczSb0FafPmAQP2NWDBj
aPrutDoLn1D8wHkS8QDKNkpDARUVQpP3HQi0+rZ8o9LVk/9K7WLxUJW+ufRnjYLz
RQIDAQAB
-----END PUBLIC KEY-----`

func TestLongshineRequestSignatureMatchesDocVector(t *testing.T) {
	if got := sha256Hex([]byte(vecBody)); got != "e7cd081ff6006b641a18fd78ea1f7e514fd603eb3e26f85904dcd1ef9a6c47bf" {
		t.Fatalf("body sha256 mismatch: %s", got)
	}
	sig, err := SignLongshineRequest(vecPrivateKey, "POST", vecPath, vecTime, vecNonce, []byte(vecBody))
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	if sig != vecSig {
		t.Fatalf("request signature mismatch\n got: %s\nwant: %s", sig, vecSig)
	}
	// 方法大小写不影响签名串（内部统一转大写）
	sig2, err := SignLongshineRequest(vecPrivateKey, "post", vecPath, vecTime, vecNonce, []byte(vecBody))
	if err != nil || sig2 != sig {
		t.Fatalf("lowercase method should sign identically: %v", err)
	}
}

func TestLongshineCallbackSignatureMatchesDocVector(t *testing.T) {
	if !VerifyLongshineCallback(vecPublicKey, vecCbEvent, vecTime, vecNonce, []byte(vecCbBody), vecCbSig) {
		t.Fatal("callback vector verification failed")
	}
	// 篡改事件 ID 必须失败
	if VerifyLongshineCallback(vecPublicKey, "tampered", vecTime, vecNonce, []byte(vecCbBody), vecCbSig) {
		t.Fatal("tampered event id must not verify")
	}
}

func TestLongshineMinorUnits(t *testing.T) {
	if got := ToMinorUnits(10, "SGD"); got != "1000" {
		t.Fatalf("ToMinorUnits(10,SGD)=%s", got)
	}
	if got := ToMinorUnits(1200, "JPY"); got != "1200" {
		t.Fatalf("ToMinorUnits(1200,JPY)=%s", got)
	}
	if got := ToMinorUnits(1.5, "KWD"); got != "1500" {
		t.Fatalf("ToMinorUnits(1.5,KWD)=%s", got)
	}
	if v, ok := FromMinorUnits("1000", "SGD"); !ok || v != 10 {
		t.Fatalf("FromMinorUnits(1000,SGD)=%v,%v", v, ok)
	}
}

func TestLongshineShouldCredit(t *testing.T) {
	ok := map[string]any{"eventType": LongshineEventPayment, "paymentStatus": "SUCCESS"}
	if !LongshineShouldCredit(ok) {
		t.Fatal("payment SUCCESS should credit")
	}
	pending := map[string]any{"eventType": LongshineEventPayment, "paymentStatus": "PENDING"}
	if LongshineShouldCredit(pending) {
		t.Fatal("pending should not credit")
	}
	probe := map[string]any{"eventType": LongshineEventProbe}
	if LongshineShouldCredit(probe) {
		t.Fatal("probe should not credit")
	}
}

func TestLongshineNonce(t *testing.T) {
	n := NewLongshineNonce()
	if len(n) != 32 {
		t.Fatalf("nonce should be 32 hex chars, got %d", len(n))
	}
	if NewLongshineNonce() == n {
		t.Fatal("nonce should differ between calls")
	}
}
