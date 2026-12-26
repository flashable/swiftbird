package payment

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// WebhookResult normalizes verified payment callbacks across all commercial channels + sandbox.
type WebhookResult struct {
	OrderNo           string
	ExternalTxID      string
	CustomerID        string
	SubscriptionID    string
	HasCancelFlag     bool
	CancelAtPeriodEnd bool
	EventType         string // charge | renew | refund | chargeback | subscription_status
	AmountCents       int64
	RawPayload        string
}

// CheckoutRequest carries normalized parameters needed by real official payment APIs.
type CheckoutRequest struct {
	OrderNo             string
	AmountCents         int64
	OriginalAmountCents int64
	DiscountCents       int64
	CouponCode          string
	Currency            string
	PlanName            string
	DurationDays        int
	PayMode             string // qr | app | h5 | web | subscription | auto
	ClientIP            string
	NotifyURL           string
	ReturnURL           string
	CancelURL           string
}

// PublicPaymentMethod is returned to clients via /api/v1/bootstrap ("configure one, show one").
type PublicPaymentMethod struct {
	Channel     string   `json:"channel"`
	Name        string   `json:"name"`
	Modes       []string `json:"modes"`
	SupportsQR  bool     `json:"supports_qr"`
	SupportsApp bool     `json:"supports_app"`
}

// ChannelRuntime carries live hot-reloadable official credentials & toggle state for one payment channel.
type ChannelRuntime struct {
	Enabled            bool
	Sandbox            bool
	AppID              string
	MerchantID         string
	MchSerialNo        string
	APIKey             string
	Secret             string // webhook secret / APIv3 key / RTDN audience
	PrivateKey         string // PEM private key (RSA2 / WeChat apiclient_key / Apple .p8)
	PublicKey          string // PEM public key / cert (Alipay public key / WeChat public key or platform cert / Apple Root CA)
	PublicKeyID        string // WeChat PUB_KEY_ID_... or Apple Key ID
	IssuerID           string // Apple App Store Connect Issuer ID
	ServiceAccountJSON string // Google Play Developer API service account JSON
	GatewayMode        string // usdt: direct | epusdt | webhook
	APIBaseURL         string // optional override (e.g. epusdt / trongrid / tests)
	ReturnURL          string
	CancelURL          string
	H5Domain           string
	WalletAddress      string
	ExchangeRate       float64
	SupportApp         bool
	SupportQR          bool
}

type Provider interface {
	Channel() string
	DisplayName() string
	IsConfigured() bool
	SupportedModes() []string
	CreateCheckout(req CheckoutRequest) (map[string]any, error)
	VerifyWebhook(headers map[string]string, body []byte) (*WebhookResult, error)
	WebhookSuccessResponse() (statusCode int, contentType string, body []byte)
	WebhookFailureResponse(err error) (statusCode int, contentType string, body []byte)
}

var channelOrder = []string{"alipay", "wechat", "stripe", "usdt", "apple_iap", "google_play", "sandbox"}

var sharedHTTPClient = &http.Client{Timeout: 15 * time.Second}

type Registry struct {
	mu            sync.RWMutex
	providers     map[string]Provider
	enabled       map[string]bool
	publicBaseURL string
	runtimeCfgs   map[string]ChannelRuntime
}

func NewRegistry(secrets map[string]string, allowSandbox bool) *Registry {
	r := &Registry{
		providers:   make(map[string]Provider),
		enabled:     make(map[string]bool),
		runtimeCfgs: make(map[string]ChannelRuntime),
	}
	r.Configure(map[string]ChannelRuntime{
		"alipay":      {Enabled: false, SupportApp: true, SupportQR: true},
		"wechat":      {Enabled: false, SupportApp: true, SupportQR: true, Secret: secrets["wechat"]},
		"stripe":      {Enabled: false, Secret: secrets["stripe"]},
		"usdt":        {Enabled: false, GatewayMode: "direct", Secret: secrets["usdt"], ExchangeRate: 7.2},
		"apple_iap":   {Enabled: false, Secret: secrets["apple_iap"]},
		"google_play": {Enabled: false, Secret: secrets["google_play"]},
	}, allowSandbox, "")
	return r
}

func (r *Registry) Configure(cfgs map[string]ChannelRuntime, allowSandbox bool, publicBaseURL string) {
	get := func(k string) ChannelRuntime {
		if cfgs == nil {
			return ChannelRuntime{}
		}
		return cfgs[k]
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.publicBaseURL = strings.TrimRight(strings.TrimSpace(publicBaseURL), "/")
	r.runtimeCfgs = make(map[string]ChannelRuntime, len(cfgs))
	for k, v := range cfgs {
		r.runtimeCfgs[k] = v
	}
	r.providers = map[string]Provider{
		"sandbox":     &SandboxProvider{enabled: allowSandbox},
		"alipay":      NewAlipayProvider(get("alipay")),
		"wechat":      NewWeChatPayProvider(get("wechat")),
		"stripe":      NewStripeProvider(get("stripe")),
		"usdt":        NewUSDTProvider(get("usdt")),
		"apple_iap":   NewAppleIAPProvider(get("apple_iap")),
		"google_play": NewGooglePlayProvider(get("google_play")),
	}
	r.enabled = map[string]bool{
		"sandbox":     allowSandbox,
		"alipay":      get("alipay").Enabled,
		"wechat":      get("wechat").Enabled,
		"stripe":      get("stripe").Enabled,
		"usdt":        get("usdt").Enabled,
		"apple_iap":   get("apple_iap").Enabled,
		"google_play": get("google_play").Enabled,
	}
}

func (r *Registry) PublicBaseURL() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.publicBaseURL
}

func (r *Registry) GetRuntime(channel string) ChannelRuntime {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.runtimeCfgs[strings.ToLower(strings.TrimSpace(channel))]
}

func (r *Registry) Register(p Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Channel()] = p
	r.enabled[p.Channel()] = true
}

func (r *Registry) Get(channel string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[strings.ToLower(strings.TrimSpace(channel))]
	return p, ok
}

// IsReady returns true only when a channel is BOTH enabled AND has valid required credentials configured.
func (r *Registry) IsReady(channel string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	k := strings.ToLower(strings.TrimSpace(channel))
	p, ok := r.providers[k]
	if !ok {
		return false
	}
	return r.enabled[k] && p.IsConfigured()
}

func (r *Registry) Channels() []string {
	methods := r.PublicMethods()
	out := make([]string, 0, len(methods))
	for _, m := range methods {
		out = append(out, m.Channel)
	}
	return out
}

// PublicMethods returns only channels that are enabled AND properly configured.
func (r *Registry) PublicMethods() []PublicPaymentMethod {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]PublicPaymentMethod, 0, len(r.providers))
	seen := make(map[string]bool, len(channelOrder))
	appendIfReady := func(k string) {
		if seen[k] {
			return
		}
		seen[k] = true
		p, ok := r.providers[k]
		if !ok || !r.enabled[k] || !p.IsConfigured() {
			return
		}
		modes := p.SupportedModes()
		if len(modes) == 0 {
			return
		}
		var hasQR, hasApp bool
		for _, m := range modes {
			if m == "qr" {
				hasQR = true
			}
			if m == "app" || m == "h5" {
				hasApp = true
			}
		}
		out = append(out, PublicPaymentMethod{
			Channel:     p.Channel(),
			Name:        p.DisplayName(),
			Modes:       modes,
			SupportsQR:  hasQR,
			SupportsApp: hasApp,
		})
	}
	for _, k := range channelOrder {
		appendIfReady(k)
	}
	for k := range r.providers {
		appendIfReady(k)
	}
	return out
}

// --- QR Code & Crypto Helpers ---

func BuildQRDataURL(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	png, err := qrcode.Encode(content, qrcode.Medium, 280)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

func randomNonceHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func normalizePEM(raw, pemType string) []byte {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, `\n`, "\n")
	if strings.Contains(s, "-----BEGIN ") {
		return []byte(s)
	}
	// Strip whitespace and wrap raw base64 into 64-char PEM block
	clean := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(s)
	if clean == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString("-----BEGIN " + pemType + "-----\n")
	for i := 0; i < len(clean); i += 64 {
		end := i + 64
		if end > len(clean) {
			end = len(clean)
		}
		b.WriteString(clean[i:end])
		b.WriteByte('\n')
	}
	b.WriteString("-----END " + pemType + "-----\n")
	return []byte(b.String())
}

func ParseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	data := normalizePEM(raw, "PRIVATE KEY")
	if len(data) == 0 {
		return nil, errors.New("私钥为空")
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("无法解析 RSA 私钥 PEM 格式")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("密钥不是 RSA 私钥")
	}
	if rk, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("不支持的 RSA 私钥格式（需 PKCS#8 或 PKCS#1）")
}

func ParseRSAPublicKey(raw string) (*rsa.PublicKey, error) {
	data := normalizePEM(raw, "PUBLIC KEY")
	if len(data) == 0 {
		return nil, errors.New("公钥为空")
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("无法解析 RSA 公钥/证书 PEM 格式")
	}
	if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
		if rk, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			return rk, nil
		}
		return nil, errors.New("证书公钥不是 RSA 类型")
	}
	if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rk, ok := pub.(*rsa.PublicKey); ok {
			return rk, nil
		}
		return nil, errors.New("公钥不是 RSA 类型")
	}
	if rk, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("不支持的 RSA 公钥格式")
}

func ParseECPrivateKey(raw string) (*ecdsa.PrivateKey, error) {
	data := normalizePEM(raw, "PRIVATE KEY")
	if len(data) == 0 {
		return nil, errors.New("ECDSA 私钥为空")
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("无法解析 ECDSA 私钥 PEM 格式")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if ek, ok := k.(*ecdsa.PrivateKey); ok {
			return ek, nil
		}
		return nil, errors.New("私钥不是 ECDSA 类型")
	}
	if ek, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return ek, nil
	}
	return nil, errors.New("不支持的 ECDSA 私钥格式（需 .p8 PKCS#8）")
}

func decryptAES256GCM(apiV3Key, associatedData, nonce, ciphertextB64 string) ([]byte, error) {
	if len(apiV3Key) != 32 {
		return nil, errors.New("APIv3 密钥长度必须为 32 字节")
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return nil, fmt.Errorf("密文 Base64 解码失败: %w", err)
	}
	block, err := aes.NewCipher([]byte(apiV3Key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("nonce 长度无效")
	}
	var aad []byte
	if associatedData != "" {
		aad = []byte(associatedData)
	}
	plain, err := gcm.Open(nil, []byte(nonce), ct, aad)
	if err != nil {
		return nil, fmt.Errorf("AES-256-GCM 解密失败: %w", err)
	}
	return plain, nil
}

func verifyHMACSHA256HexOrB64(provided, secret string, payload []byte) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("渠道密钥未配置，拒绝回调")
	}
	if strings.TrimSpace(provided) == "" {
		return errors.New("缺少签名请求头")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sum := mac.Sum(nil)
	expectedHex := hex.EncodeToString(sum)
	expectedB64 := base64.StdEncoding.EncodeToString(sum)
	clean := strings.TrimSpace(provided)
	if !hmac.Equal([]byte(strings.ToLower(clean)), []byte(expectedHex)) && !hmac.Equal([]byte(clean), []byte(expectedB64)) {
		return errors.New("HMAC 签名不匹配")
	}
	return nil
}

func defaultJSONSuccess() (int, string, []byte) {
	return http.StatusOK, "application/json; charset=utf-8", []byte(`{"ok":true}`)
}

func defaultJSONFailure(err error) (int, string, []byte) {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return http.StatusBadRequest, "application/json; charset=utf-8", b
}

// --- Sandbox Provider (dev/test only) ---

type SandboxProvider struct{ enabled bool }

func (p *SandboxProvider) Channel() string          { return "sandbox" }
func (p *SandboxProvider) DisplayName() string      { return "沙盒测试支付" }
func (p *SandboxProvider) IsConfigured() bool       { return p.enabled }
func (p *SandboxProvider) SupportedModes() []string { return []string{"sandbox"} }
func (p *SandboxProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.enabled {
		return nil, errors.New("沙盒测试支付已关闭")
	}
	return map[string]any{
		"channel":      "sandbox",
		"pay_mode":     "sandbox",
		"order_no":     req.OrderNo,
		"amount_cents": req.AmountCents,
		"currency":     req.Currency,
		"plan_name":    req.PlanName,
		"pay_url":      "/api/v1/orders/" + req.OrderNo + "/sandbox-pay",
	}, nil
}
func (p *SandboxProvider) VerifyWebhook(_ map[string]string, body []byte) (*WebhookResult, error) {
	if !p.enabled {
		return nil, errors.New("沙盒测试支付已关闭")
	}
	var pl struct {
		OrderNo     string `json:"order_no"`
		EventType   string `json:"event_type"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(body, &pl); err != nil || pl.OrderNo == "" {
		return nil, errors.New("invalid sandbox webhook payload")
	}
	if pl.EventType == "" {
		pl.EventType = "charge"
	}
	return &WebhookResult{
		OrderNo:      pl.OrderNo,
		ExternalTxID: "SBX-" + pl.OrderNo + "-" + pl.EventType,
		EventType:    pl.EventType,
		AmountCents:  pl.AmountCents,
		RawPayload:   string(body),
	}, nil
}
func (p *SandboxProvider) WebhookSuccessResponse() (int, string, []byte) { return defaultJSONSuccess() }
func (p *SandboxProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	return defaultJSONFailure(err)
}
