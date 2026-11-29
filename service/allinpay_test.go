package service

import (
	"strings"
	"testing"
)

// 与 Rust 版单元测试相同的密钥对，用于验证签名实现一致。
const testPriv = `-----BEGIN PRIVATE KEY-----
MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQCdG7nxPvNOKQs0
apuODiSOhXv1stgO2xO6LJpJMjIXXy9OWJEqCL+mCYeQAyE8iB8hr0A7np5a2+Vq
pgbMBXGTFswABMCIeuE4uhNDMHuqgTr7BiKnDhsLXI+/zLh8R6QMii4bUPbcnBir
Kw81vxOhwbfJNJa3GS386MM3IdYEed/uuMl+HbJKFTuIEn0GHkj/JdvrCe096oFX
Xn3QDMl2d62WpeJpSzvR+UJFKoqqo234ahXLNRn1xz2cquXNkEHYR6hl1NZUfCKm
R6c2LljMR55GxhOs/tnucEHfjIaPnnkZXi5Idic+wAawwdVdThvbzFcTCdUCNBbl
AhhF9iRVAgMBAAECggEAAkbJe+DgXU4eOFryYVwH1KsJZyhiRFwdCZxOY6gKuiLh
USXaqnP86MECO3/NM6vjF5iWrpfutsKxT8lk0aNGMR+eiGUsJE4iEJpdSFzd2YLS
mT1ObciJofc9kxcusBQmCaqpGLyY3941Wx5SnHZl+eGEiYMcSz4vbyKOHrDB6mqq
aBVRoXLyoHGFpixRbb1aNBLejsVR4T4g0dtKBIcgZooj1Cksws0Q0Vi1heAJR/pt
aGAjn6ZT/D2AvUnMsqQDWiYcBJ8eiXrH/oZxtL05PeIFJT4Q120cVn4wn6y1253d
qHIFdWOLVyh0n6vY3VGOumJjPUzq/RiUTUSXtsIIeQKBgQDSWCiEm+jaliW1Gicr
3b13Pzx0e4irGW94HAS3HSubTifKG+G9/KKu4S9xgqJkiMSIGwK8D9/aGWAvZ3KR
ebMkhXoiauNauYXUJs+WFqRxPvzHMTwT7yl3n9p3gv65MLOFaprRrdeIH0wK0Q7D
Yy71mI894SSefsECj/sW5S33twKBgQC/NX3qvGhihww47COYKdWJdjMZD6qlllaA
+iH7ruUlLgxMCxY8vevZ+jqCYEeUdXgVx7bzDi39V8L8mDrhwuKCDXI23uUQZbh+
q2oVqBYKZYuBp9A2oIk7Gsg4CtTA4c+A5/Nr2/qeyVdrJn7sBSJSos8p2IAeALLc
pPkdZJ/MUwKBgGJLtFOUEFLly6VAHYIQU1QAhx3gBNQAROkaHtH7nb8r3MhEE1AX
WWbj8KnY5E6a40y/Yp3DxVZEeYBtlUqKVr8AaTzgOnLRM8saf/OhjSMmzjW/ulWO
dBBk8VDcNHESYzI7yTGnTYtdJMoBPCbumKlIq9e8+MHgdg3efvYKD1stAoGAbSk1
zNhpY66j3K97lrhzb3nqrCkUjFpq4lFrK0vrCDHk1VkTBfSLfLNtydb7ppb1ysFt
AhAbU2JSMHEcVJ01QXg5t3fDIHxiOvbTpq+CfccBQTE0HqvCDNs6aTxNwBxqobZK
c05wI0zhOowMs+Qudyz5xnMSmY5ejrckfZJf5H8CgYEAmvfVgF3m+u8BrwXrDv4l
Tkvtm6Me5QIgAbJ60wjjLIIsfwUojPJ/hfVThGVqXDNl8I+3veXbpMxdYYO8hTay
fPQUON+gpqr3IWM23J5iZJBbh8/U87UcDX0hRHZ3LZhzN3jo4dsk+A98+0Y1fmnF
azvZ+oPgn5H95SZ6pEvLV5o=
-----END PRIVATE KEY-----`

const testPub = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAnRu58T7zTikLNGqbjg4k
joV79bLYDtsTuiyaSTIyF18vTliRKgi/pgmHkAMhPIgfIa9AO56eWtvlaqYGzAVx
kxbMAATAiHrhOLoTQzB7qoE6+wYipw4bC1yPv8y4fEekDIouG1D23JwYqysPNb8T
ocG3yTSWtxkt/OjDNyHWBHnf7rjJfh2yShU7iBJ9Bh5I/yXb6wntPeqBV1590AzJ
dnetlqXiaUs70flCRSqKqqNt+GoVyzUZ9cc9nKrlzZBB2EeoZdTWVHwipkenNi5Y
zEeeRsYTrP7Z7nBB34yGj555GV4uSHYnPsAGsMHVXU4b28xXEwnVAjQW5QIYRfYk
VQIDAQAB
-----END PUBLIC KEY-----`

func TestAllinpaySignString(t *testing.T) {
	params := map[string]string{
		"signtype": "RSA",
		"reqsn":    "123456",
		"proid":    "900000001",
		"empty":    "",
		"sign":     "should-skip",
	}
	got := AllinpaySignString(params)
	want := "proid=900000001&reqsn=123456&signtype=RSA"
	if got != want {
		t.Fatalf("sign string mismatch: got %q want %q", got, want)
	}
}

func TestAllinpaySignVerifyRoundtrip(t *testing.T) {
	params := map[string]string{
		"appid":     "00000051",
		"cusid":     "990581007426001",
		"randomstr": "82712208",
		"signtype":  "RSA",
		"version":   "11",
	}
	sig, err := AllinpaySign(params, testPriv)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	params["sign"] = sig
	if err := AllinpayVerify(params, testPub); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	params["reqsn"] = "tampered"
	if err := AllinpayVerify(params, testPub); err == nil {
		t.Fatal("verify should fail on tampered params")
	}
}

func TestAllinpayYuanFen(t *testing.T) {
	if got := YuanToFen(10.0); got != "1000" {
		t.Fatalf("YuanToFen(10)=%q", got)
	}
	if got := YuanToFen(0.01); got != "1" {
		t.Fatalf("YuanToFen(0.01)=%q", got)
	}
	if v, ok := FenToYuan("1000"); !ok || v != 10 {
		t.Fatalf("FenToYuan(1000)=%v,%v", v, ok)
	}
	if _, ok := FenToYuan("x"); ok {
		t.Fatal("FenToYuan(x) should fail")
	}
}

func TestAllinpayPaytype(t *testing.T) {
	cases := map[string]string{
		"allinpay_wxpay": "W01",
		"allinpay_alipay": "A01",
		"W01":            "W01",
		"A01":            "A01",
		"U01":            "U01",
	}
	for in, want := range cases {
		got, ok := AllinpayPaytype(in)
		if !ok || got != want {
			t.Fatalf("paytype(%q)=%q,%v want %q", in, got, ok, want)
		}
	}
	if _, ok := AllinpayPaytype("CARD"); ok {
		t.Fatal("paytype(CARD) should be unsupported")
	}
}

func TestAllinpayShouldCredit(t *testing.T) {
	if !AllinpayShouldCredit(map[string]string{"trxstatus": "0000"}) {
		t.Fatal("0000 should credit")
	}
	if AllinpayShouldCredit(map[string]string{"trxstatus": "2008"}) {
		t.Fatal("2008 should not credit")
	}
	if AllinpayShouldCredit(map[string]string{}) {
		t.Fatal("empty should not credit")
	}
}

// 旧版 Rust 站点把密钥存成「纯 base64 正文、没有 PEM 头」，解析器必须两种都能吃。
func stripPemHeaders(pem string) string {
	var b strings.Builder
	for _, line := range strings.Split(pem, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "-----") {
			continue
		}
		b.WriteString(l)
	}
	return b.String()
}

func TestAllinpayKeysAcceptRawBase64(t *testing.T) {
	params := map[string]string{
		"appid":   "00000051",
		"cusid":   "990581007426001",
		"version": "11",
	}
	sigPem, err := AllinpaySign(params, testPriv)
	if err != nil {
		t.Fatalf("sign with PEM failed: %v", err)
	}
	sigRaw, err := AllinpaySign(params, stripPemHeaders(testPriv))
	if err != nil {
		t.Fatalf("sign with raw base64 failed: %v", err)
	}
	if sigPem != sigRaw {
		t.Fatal("PEM and raw base64 must produce identical signatures")
	}
	params["sign"] = sigPem
	if err := AllinpayVerify(params, stripPemHeaders(testPub)); err != nil {
		t.Fatalf("verify with raw base64 public key failed: %v", err)
	}
}
