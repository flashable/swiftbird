package service

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func genRSA(t *testing.T) (*rsa.PrivateKey, string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(priv)
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	pkixB, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkixB}))
	return priv, privPEM, pubPEM
}

func TestPaymentSettingsAndAllRealProtocols(t *testing.T) {
	cfg := &config.Config{
		AppEnv:            "development",
		DBDriver:          "sqlite",
		SQLitePath:        filepath.Join(t.TempDir(), "pay_real.db"),
		SeedAdminEmail:    "admin@swiftbird.local",
		SeedAdminPassword: "Admin@123456",
		JWTSecret:         "test-secret-key-for-real-payments",
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	var plan model.Plan
	if err := db.First(&plan).Error; err != nil {
		t.Fatalf("plan: %v", err)
	}

	settings := NewSettingsService(db, cfg)
	reg := payment.NewRegistry(map[string]string{}, false)
	billing := NewBillingService(db, reg)

	// 1. Enabling an unconfigured channel must be rejected
	if _, err := settings.SavePaymentConfig(PaymentConfig{
		Channels: map[string]PaymentChannelConfig{
			"alipay": {Enabled: true, AppID: "20260001"},
		},
	}); err == nil {
		t.Fatalf("expected error enabling incomplete alipay")
	}

	// 2. Empty/unconfigured webhook must be rejected (security fix)
	if _, _, err := billing.ProcessWebhook("alipay", map[string]string{}, []byte(`out_trade_no=FAKE`)); err == nil {
		t.Fatalf("expected unconfigured alipay webhook to be rejected")
	}

	// Mock official gateways via httptest
	mockAlipay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"alipay_trade_precreate_response":{"code":"10000","msg":"Success","out_trade_no":"ORD","qr_code":"https://qr.alipay.com/bax_real_123"}}`))
	}))
	defer mockAlipay.Close()

	mockWeChat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "WECHATPAY2-SHA256-RSA2048 ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/native") {
			_, _ = w.Write([]byte(`{"code_url":"weixin://wxpay/bizpayurl?pr=real_native"}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/h5") {
			_, _ = w.Write([]byte(`{"h5_url":"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=real_h5"}`))
			return
		}
		_, _ = w.Write([]byte(`{"prepay_id":"wx_prepay_real"}`))
	}))
	defer mockWeChat.Close()

	mockStripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _, ok := r.BasicAuth()
		if !ok || u != "sk_test_real" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_123","url":"https://checkout.stripe.com/c/pay/cs_test_123"}`))
	}))
	defer mockStripe.Close()

	_, aliAppPrivPEM, _ := genRSA(t)
	aliPubPriv, _, aliPubPEM := genRSA(t)
	_, wxMchPrivPEM, _ := genRSA(t)
	wxPlatPriv, _, wxPlatPubPEM := genRSA(t)
	wxAPIv3 := "12345678901234567890123456789012" // 32 bytes

	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKCS8PrivateKey(ecKey)
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecDER}))

	var expectedUSDTUnits int64
	mockTron := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// 6 decimals
		val := fmt.Sprintf("%d", expectedUSDTUnits*10000)
		_, _ = w.Write([]byte(fmt.Sprintf(`{"data":[{"transaction_id":"tron_tx_001","value":"%s","block_timestamp":%d,"token_info":{"decimals":6}}]}`, val, time.Now().UnixMilli())))
	}))
	defer mockTron.Close()

	saved, err := settings.SavePaymentConfig(PaymentConfig{
		SandboxEnabled: false,
		PublicBaseURL:  "https://api.example.com",
		Channels: map[string]PaymentChannelConfig{
			"alipay": {
				Enabled: true, AppID: "20260001", PrivateKey: aliAppPrivPEM, PublicKey: aliPubPEM,
				APIBaseURL: mockAlipay.URL, SupportApp: true, SupportQR: true,
			},
			"wechat": {
				Enabled: true, AppID: "wx123456", MerchantID: "1600000001", MchSerialNo: "SERIAL001",
				PrivateKey: wxMchPrivPEM, Secret: wxAPIv3, PublicKey: wxPlatPubPEM,
				APIBaseURL: mockWeChat.URL, SupportApp: true, SupportQR: true,
			},
			"stripe": {
				Enabled: true, APIKey: "sk_test_real", Secret: "whsec_real_999",
				APIBaseURL: mockStripe.URL,
			},
			"usdt": {
				Enabled: true, GatewayMode: "direct", WalletAddress: "TWalletReal123",
				ExchangeRate: 7.0, APIBaseURL: mockTron.URL,
			},
			"apple_iap": {
				Enabled: true, AppID: "com.hfdq.swiftbird", IssuerID: "iss-1", PublicKeyID: "KEY1", PrivateKey: ecPEM,
			},
		},
	})
	if err != nil {
		t.Fatalf("SavePaymentConfig: %v", err)
	}
	if !saved.Channels["alipay"].HasPrivateKey || saved.Channels["alipay"].PrivateKey != "" {
		t.Fatalf("alipay private key not masked")
	}

	billing.ApplyPaymentConfig(settings.GetPaymentConfig(true))
	chs := billing.PaymentChannels()
	if !slices.Contains(chs, "alipay") || !slices.Contains(chs, "wechat") || !slices.Contains(chs, "stripe") || slices.Contains(chs, "google_play") || slices.Contains(chs, "sandbox") {
		t.Fatalf("unexpected enabled channels: %v", chs)
	}

	// --- Alipay QR + App + RSA2 Webhook ---
	aliOrd, aliQR, err := billing.CreateOrderWithOptions(1, plan.ID, "alipay", "qr", "", "1.2.3.4")
	if err != nil || !strings.HasPrefix(aliQR["qr_image_data_url"].(string), "data:image/png;base64,") {
		t.Fatalf("alipay QR failed: err=%v checkout=%v", err, aliQR)
	}
	_, aliApp, err := billing.CreateOrderWithOptions(1, plan.ID, "alipay", "app", "", "1.2.3.4")
	if err != nil || !strings.HasPrefix(aliApp["app_scheme"].(string), "alipays://") || aliApp["order_string"] == "" {
		t.Fatalf("alipay app failed: err=%v checkout=%v", err, aliApp)
	}
	// Sign Alipay callback form with aliPubPriv
	formMap := map[string]string{
		"app_id":       "20260001",
		"out_trade_no": aliOrd.OrderNo,
		"trade_no":     "2026ALI999",
		"trade_status": "TRADE_SUCCESS",
		"total_amount": fmt.Sprintf("%.2f", float64(aliOrd.AmountCents)/100.0),
	}
	keys := []string{"app_id", "out_trade_no", "total_amount", "trade_no", "trade_status"}
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+formMap[k])
	}
	d := sha256.Sum256([]byte(strings.Join(parts, "&")))
	aliSig, _ := rsa.SignPKCS1v15(rand.Reader, aliPubPriv, crypto.SHA256, d[:])
	fv := url.Values{}
	for k, v := range formMap {
		fv.Set(k, v)
	}
	fv.Set("sign_type", "RSA2")
	fv.Set("sign", base64.StdEncoding.EncodeToString(aliSig))
	if _, ev, err := billing.ProcessWebhook("alipay", map[string]string{}, []byte(fv.Encode())); err != nil || ev != "charge" {
		t.Fatalf("alipay webhook failed: ev=%s err=%v", ev, err)
	}

	// --- WeChat Native QR + H5 App + v3 RSA256 + AES-256-GCM Webhook ---
	wxOrd, wxQR, err := billing.CreateOrderWithOptions(1, plan.ID, "wechat", "qr", "", "1.2.3.4")
	if err != nil || wxQR["code_url"] != "weixin://wxpay/bizpayurl?pr=real_native" || !strings.HasPrefix(wxQR["qr_image_data_url"].(string), "data:image/png;base64,") {
		t.Fatalf("wechat QR failed: err=%v checkout=%v", err, wxQR)
	}
	_, wxApp, err := billing.CreateOrderWithOptions(1, plan.ID, "wechat", "app", "", "1.2.3.4")
	if err != nil || !strings.Contains(wxApp["h5_url"].(string), "wx.tenpay.com") {
		t.Fatalf("wechat h5 failed: err=%v checkout=%v", err, wxApp)
	}
	wxPlain := []byte(fmt.Sprintf(`{"out_trade_no":"%s","transaction_id":"WXTX999","trade_state":"SUCCESS","amount":{"total":%d}}`, wxOrd.OrderNo, wxOrd.AmountCents))
	blk, _ := aes.NewCipher([]byte(wxAPIv3))
	gcm, _ := cipher.NewGCM(blk)
	wxNonce := "123456789012"
	wxAAD := "transaction"
	wxCT := gcm.Seal(nil, []byte(wxNonce), wxPlain, []byte(wxAAD))
	wxBody, _ := json.Marshal(map[string]any{
		"event_type": "TRANSACTION.SUCCESS",
		"resource": map[string]string{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      base64.StdEncoding.EncodeToString(wxCT),
			"associated_data": wxAAD,
			"nonce":           wxNonce,
		},
	})
	wxTS := strconv.FormatInt(time.Now().Unix(), 10)
	wxHdrNonce := "NONCEWX123"
	wxMsg := fmt.Sprintf("%s\n%s\n%s\n", wxTS, wxHdrNonce, string(wxBody))
	wxd := sha256.Sum256([]byte(wxMsg))
	wxSig, _ := rsa.SignPKCS1v15(rand.Reader, wxPlatPriv, crypto.SHA256, wxd[:])
	if _, ev, err := billing.ProcessWebhook("wechat", map[string]string{
		"wechatpay-timestamp": wxTS,
		"wechatpay-nonce":     wxHdrNonce,
		"wechatpay-signature": base64.StdEncoding.EncodeToString(wxSig),
	}, wxBody); err != nil || ev != "charge" {
		t.Fatalf("wechat webhook failed: ev=%s err=%v", ev, err)
	}

	// --- Stripe Checkout + t=...,v1=... Webhook ---
	stOrd, stCo, err := billing.CreateOrderWithOptions(1, plan.ID, "stripe", "web", "", "1.2.3.4")
	if err != nil || stCo["checkout_url"] != "https://checkout.stripe.com/c/pay/cs_test_123" {
		t.Fatalf("stripe checkout failed: err=%v checkout=%v", err, stCo)
	}
	stBody := []byte(fmt.Sprintf(`{"id":"evt_real_1","type":"checkout.session.completed","data":{"object":{"id":"cs_test_123","client_reference_id":"%s","payment_status":"paid","amount_total":%d}}}`, stOrd.OrderNo, stOrd.AmountCents))
	stTS := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_real_999"))
	mac.Write([]byte(stTS + "." + string(stBody)))
	stSig := fmt.Sprintf("t=%s,v1=%s", stTS, hex.EncodeToString(mac.Sum(nil)))
	if _, ev, err := billing.ProcessWebhook("stripe", map[string]string{"stripe-signature": stSig}, stBody); err != nil || ev != "charge" {
		t.Fatalf("stripe webhook failed: ev=%s err=%v", ev, err)
	}

	// --- USDT Direct unique decimal suffix + TronGrid poll ---
	_, u1, err := billing.CreateOrderWithOptions(1, plan.ID, "usdt", "qr", "", "")
	if err != nil {
		t.Fatalf("usdt1: %v", err)
	}
	uOrd2, u2, err := billing.CreateOrderWithOptions(1, plan.ID, "usdt", "qr", "", "")
	if err != nil {
		t.Fatalf("usdt2: %v", err)
	}
	if u1["usdt_amount"] == u2["usdt_amount"] {
		t.Fatalf("expected unique USDT decimal suffix, both got %v", u1["usdt_amount"])
	}
	f2, _ := strconv.ParseFloat(u2["usdt_amount"].(string), 64)
	expectedUSDTUnits = int64(f2*100 + 0.5)
	if settled := billing.PollUSDTDirectOrders(); settled != 1 {
		t.Fatalf("expected 1 settled USDT order, got %d", settled)
	}
	gotU2, _ := billing.GetUserOrder(1, uOrd2.OrderNo)
	if gotU2.Status != "provisioned" {
		t.Fatalf("expected provisioned USDT order, got %s", gotU2.Status)
	}

	// --- Apple IAP ES256 JWS x5c ---
	apOrd, _, err := billing.CreateOrderWithOptions(1, plan.ID, "apple_iap", "iap", "", "")
	if err != nil {
		t.Fatalf("apple order: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "Apple Test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certDER, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &ecKey.PublicKey, ecKey)
	signJWS := func(payload map[string]any) string {
		hB, _ := json.Marshal(map[string]any{"alg": "ES256", "x5c": []string{base64.StdEncoding.EncodeToString(certDER)}})
		pB, _ := json.Marshal(payload)
		inp := base64.RawURLEncoding.EncodeToString(hB) + "." + base64.RawURLEncoding.EncodeToString(pB)
		dg := sha256.Sum256([]byte(inp))
		rr, ss, _ := ecdsa.Sign(rand.Reader, ecKey, dg[:])
		sig := make([]byte, 64)
		rr.FillBytes(sig[:32])
		ss.FillBytes(sig[32:])
		return inp + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	inner := signJWS(map[string]any{"transactionId": "90001", "appAccountToken": apOrd.OrderNo, "price": apOrd.AmountCents * 10})
	outer := signJWS(map[string]any{"notificationType": "SUBSCRIBED", "data": map[string]any{"bundleId": "com.hfdq.swiftbird", "signedTransactionInfo": inner}})
	apBody, _ := json.Marshal(map[string]string{"signedPayload": outer})
	if _, ev, err := billing.ProcessWebhook("apple_iap", map[string]string{}, apBody); err != nil || ev != "charge" {
		t.Fatalf("apple webhook failed: ev=%s err=%v", ev, err)
	}
}
