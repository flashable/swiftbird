package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
)

type SMTPConfig struct {
	Provider         string `json:"provider"`   // resend | qq | aliyun | custom
	Host             string `json:"host"`       // e.g. smtp.qq.com
	Port             int    `json:"port"`       // 465 | 587 | 25
	Encryption       string `json:"encryption"` // ssl | starttls | none | api (for resend HTTP API)
	Username         string `json:"username"`
	Password         string `json:"password,omitempty"` // write-only; omitted on read
	HasPassword      bool   `json:"has_password"`
	FromEmail        string `json:"from_email"`
	FromName         string `json:"from_name"`
	Verified         bool   `json:"verified"`
	VerifiedAt       string `json:"verified_at"`
	EmailCodeEnabled bool   `json:"email_code_enabled"`
}

type AIConfig struct {
	Provider           string `json:"provider"` // openai_compatible | gemini | none
	BaseURL            string `json:"base_url"`
	APIKey             string `json:"api_key,omitempty"` // write-only; omitted on read
	HasAPIKey          bool   `json:"has_api_key"`
	Model              string `json:"model"`
	AutonomyMode       string `json:"autonomy_mode"`        // suggest_only | semi_auto | full_auto
	AutoPatrolEnabled  bool   `json:"auto_patrol_enabled"`
	PatrolIntervalMin  int    `json:"patrol_interval_min"`
	ControlPlanePubURL string `json:"control_plane_pub_url"`
	Enabled            bool   `json:"enabled"`
}

type PaymentChannelConfig struct {
	Enabled            bool    `json:"enabled"`
	Sandbox            bool    `json:"sandbox"`
	AppID              string  `json:"app_id"`
	MerchantID         string  `json:"merchant_id"`
	MchSerialNo        string  `json:"mch_serial_no"`
	APIKey             string  `json:"api_key,omitempty"` // write-only (Stripe sk / Epusdt token / TronGrid key)
	HasAPIKey          bool    `json:"has_api_key"`
	ClearAPIKey        bool    `json:"clear_api_key,omitempty"`
	Secret             string  `json:"secret,omitempty"` // write-only (Stripe whsec / WeChat APIv3 / USDT secret / Google aud)
	HasSecret          bool    `json:"has_secret"`
	ClearSecret        bool    `json:"clear_secret,omitempty"`
	PrivateKey         string  `json:"private_key,omitempty"` // write-only (Alipay RSA2 / WeChat apiclient_key / Apple .p8)
	HasPrivateKey      bool    `json:"has_private_key"`
	ClearPrivateKey    bool    `json:"clear_private_key,omitempty"`
	PublicKey          string  `json:"public_key,omitempty"` // Alipay public key / WeChat public key or cert / Apple Root CA
	PublicKeyID        string  `json:"public_key_id"`        // WeChat PUB_KEY_ID / Apple Key ID
	IssuerID           string  `json:"issuer_id"`            // Apple Issuer ID
	ServiceAccountJSON string  `json:"service_account_json,omitempty"` // write-only (Google Play SA JSON)
	HasServiceAccount  bool    `json:"has_service_account"`
	ClearServiceAcct   bool    `json:"clear_service_account,omitempty"`
	GatewayMode        string  `json:"gateway_mode"` // usdt: direct | epusdt | webhook
	APIBaseURL         string  `json:"api_base_url"` // epusdt / trongrid / optional override
	ReturnURL          string  `json:"return_url"`
	CancelURL          string  `json:"cancel_url"`
	H5Domain           string  `json:"h5_domain"`
	WalletAddress      string  `json:"wallet_address"`
	ExchangeRate       float64 `json:"exchange_rate"`
	SupportApp         bool    `json:"support_app"`
	SupportQR          bool    `json:"support_qr"`
	Configured         bool    `json:"configured"`
	MissingFields      []string `json:"missing_fields"`
}

type PaymentConfig struct {
	SandboxEnabled bool                            `json:"sandbox_enabled"`
	SandboxLocked  bool                            `json:"sandbox_locked"`
	PublicBaseURL  string                          `json:"public_base_url"`
	HasSaved       bool                            `json:"has_saved"`
	Channels       map[string]PaymentChannelConfig `json:"channels"`
}

var supportedPaymentChannels = []string{"alipay", "wechat", "stripe", "usdt", "apple_iap", "google_play"}

var paymentSecretEnvKeys = map[string]string{
	"apple_iap":   "APPLE_IAP_WEBHOOK_SECRET",
	"google_play": "GOOGLE_PLAY_RTDN_TOKEN",
	"stripe":      "STRIPE_WEBHOOK_SECRET",
	"alipay":      "ALIPAY_SIGN_SECRET",
	"wechat":      "WECHAT_APIV3_KEY",
	"usdt":        "USDT_WEBHOOK_SECRET",
}

type SettingsService struct {
	db     *gorm.DB
	appEnv string
	key    [32]byte
}

func NewSettingsService(db *gorm.DB, cfg *config.Config) *SettingsService {
	sum := sha256.Sum256([]byte("swiftbird-settings-v1:" + cfg.JWTSecret))
	return &SettingsService{db: db, appEnv: cfg.AppEnv, key: sum}
}

func (s *SettingsService) encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func (s *SettingsService) decrypt(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid ciphertext")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func (s *SettingsService) setKV(key, val string, encrypted bool) error {
	stored := val
	if encrypted && val != "" {
		var err error
		stored, err = s.encrypt(val)
		if err != nil {
			return err
		}
	}
	rec := model.SystemSetting{
		Key:       key,
		Value:     stored,
		Encrypted: encrypted,
		UpdatedAt: time.Now().UTC(),
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "encrypted", "updated_at"}),
	}).Create(&rec).Error
}

func (s *SettingsService) getAllMap() map[string]model.SystemSetting {
	var rows []model.SystemSetting
	_ = s.db.Find(&rows).Error
	out := make(map[string]model.SystemSetting, len(rows))
	for _, r := range rows {
		out[r.Key] = r
	}
	return out
}

func (s *SettingsService) getPlain(m map[string]model.SystemSetting, key, def string) string {
	r, ok := m[key]
	if !ok || r.Value == "" {
		return def
	}
	if r.Encrypted {
		pt, err := s.decrypt(r.Value)
		if err != nil {
			return def
		}
		return pt
	}
	return r.Value
}

func parseBoolStr(v string, def bool) bool {
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func parseIntStr(v string, def int) int {
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func (s *SettingsService) GetSMTPConfig(includeSecret bool) SMTPConfig {
	m := s.getAllMap()
	pw := s.getPlain(m, "smtp.password", "")
	cfg := SMTPConfig{
		Provider:         s.getPlain(m, "smtp.provider", "custom"),
		Host:             s.getPlain(m, "smtp.host", ""),
		Port:             parseIntStr(s.getPlain(m, "smtp.port", ""), 465),
		Encryption:       s.getPlain(m, "smtp.encryption", "ssl"),
		Username:         s.getPlain(m, "smtp.username", ""),
		HasPassword:      pw != "",
		FromEmail:        s.getPlain(m, "smtp.from_email", ""),
		FromName:         s.getPlain(m, "smtp.from_name", "飞羽加速"),
		Verified:         parseBoolStr(s.getPlain(m, "smtp.verified", ""), false),
		VerifiedAt:       s.getPlain(m, "smtp.verified_at", ""),
		EmailCodeEnabled: parseBoolStr(s.getPlain(m, "smtp.email_code_enabled", ""), false),
	}
	if includeSecret {
		cfg.Password = pw
	}
	// Safety invariant: never report enabled unless verified
	if !cfg.Verified {
		cfg.EmailCodeEnabled = false
	}
	return cfg
}

func (s *SettingsService) SaveSMTPConfig(in SMTPConfig) (SMTPConfig, error) {
	cur := s.GetSMTPConfig(true)

	provider := strings.TrimSpace(strings.ToLower(in.Provider))
	if provider == "" {
		provider = "custom"
	}
	encryption := strings.TrimSpace(strings.ToLower(in.Encryption))
	if encryption == "" {
		if provider == "resend" && strings.TrimSpace(in.Host) == "" {
			encryption = "api"
		} else {
			encryption = "ssl"
		}
	}
	port := in.Port
	if port <= 0 {
		if encryption == "starttls" {
			port = 587
		} else if encryption == "none" {
			port = 25
		} else {
			port = 465
		}
	}
	host := strings.TrimSpace(in.Host)
	username := strings.TrimSpace(in.Username)
	fromEmail := strings.TrimSpace(in.FromEmail)
	fromName := strings.TrimSpace(in.FromName)
	if fromName == "" {
		fromName = "飞羽加速"
	}

	nextPassword := cur.Password
	passwordChanged := false
	if strings.TrimSpace(in.Password) != "" {
		nextPassword = strings.TrimSpace(in.Password)
		if nextPassword != cur.Password {
			passwordChanged = true
		}
	}

	connChanged := provider != cur.Provider ||
		host != cur.Host ||
		port != cur.Port ||
		encryption != cur.Encryption ||
		username != cur.Username ||
		fromEmail != cur.FromEmail ||
		passwordChanged

	verified := cur.Verified
	verifiedAt := cur.VerifiedAt
	if connChanged {
		verified = false
		verifiedAt = ""
	}

	if in.EmailCodeEnabled && !verified {
		return SMTPConfig{}, errors.New("请先保存并点击「发送测试邮件」验证通过后，再开启邮箱验证码功能")
	}

	pairs := []struct {
		k   string
		v   string
		enc bool
	}{
		{"smtp.provider", provider, false},
		{"smtp.host", host, false},
		{"smtp.port", strconv.Itoa(port), false},
		{"smtp.encryption", encryption, false},
		{"smtp.username", username, false},
		{"smtp.password", nextPassword, true},
		{"smtp.from_email", fromEmail, false},
		{"smtp.from_name", fromName, false},
		{"smtp.verified", strconv.FormatBool(verified), false},
		{"smtp.verified_at", verifiedAt, false},
		{"smtp.email_code_enabled", strconv.FormatBool(in.EmailCodeEnabled && verified), false},
	}
	for _, p := range pairs {
		if err := s.setKV(p.k, p.v, p.enc); err != nil {
			return SMTPConfig{}, err
		}
	}
	return s.GetSMTPConfig(false), nil
}

func (s *SettingsService) MarkSMTPVerified(ok bool) error {
	ts := ""
	if ok {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	if err := s.setKV("smtp.verified", strconv.FormatBool(ok), false); err != nil {
		return err
	}
	if err := s.setKV("smtp.verified_at", ts, false); err != nil {
		return err
	}
	if !ok {
		return s.setKV("smtp.email_code_enabled", "false", false)
	}
	return nil
}

func (s *SettingsService) IsEmailCodeEnabled() bool {
	cfg := s.GetSMTPConfig(false)
	return cfg.Verified && cfg.EmailCodeEnabled
}

func (s *SettingsService) GetAIConfig(includeSecret bool) AIConfig {
	m := s.getAllMap()
	apiKey := s.getPlain(m, "ai.api_key", "")
	mode := s.getPlain(m, "ai.autonomy_mode", "semi_auto")
	if mode != "suggest_only" && mode != "semi_auto" && mode != "full_auto" {
		mode = "semi_auto"
	}
	cfg := AIConfig{
		Provider:           s.getPlain(m, "ai.provider", "openai_compatible"),
		BaseURL:            s.getPlain(m, "ai.base_url", "https://api.deepseek.com/v1"),
		HasAPIKey:          apiKey != "",
		Model:              s.getPlain(m, "ai.model", "deepseek-chat"),
		AutonomyMode:       mode,
		AutoPatrolEnabled:  parseBoolStr(s.getPlain(m, "ai.auto_patrol_enabled", ""), true),
		PatrolIntervalMin:  parseIntStr(s.getPlain(m, "ai.patrol_interval_min", ""), 10),
		ControlPlanePubURL: s.getPlain(m, "ai.control_plane_pub_url", "https://api.your-domain.com"),
		Enabled:            parseBoolStr(s.getPlain(m, "ai.enabled", ""), false),
	}
	if includeSecret {
		cfg.APIKey = apiKey
	}
	return cfg
}

func (s *SettingsService) SaveAIConfig(in AIConfig) (AIConfig, error) {
	cur := s.GetAIConfig(true)
	provider := strings.TrimSpace(strings.ToLower(in.Provider))
	if provider == "" {
		provider = "openai_compatible"
	}
	baseURL := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	modelName := strings.TrimSpace(in.Model)
	mode := strings.TrimSpace(in.AutonomyMode)
	if mode != "suggest_only" && mode != "semi_auto" && mode != "full_auto" {
		mode = "semi_auto"
	}
	interval := in.PatrolIntervalMin
	if interval < 1 {
		interval = 10
	}
	pubURL := strings.TrimRight(strings.TrimSpace(in.ControlPlanePubURL), "/")
	if pubURL == "" {
		pubURL = "https://api.your-domain.com"
	}
	nextKey := cur.APIKey
	if strings.TrimSpace(in.APIKey) != "" {
		nextKey = strings.TrimSpace(in.APIKey)
	}

	pairs := []struct {
		k   string
		v   string
		enc bool
	}{
		{"ai.provider", provider, false},
		{"ai.base_url", baseURL, false},
		{"ai.api_key", nextKey, true},
		{"ai.model", modelName, false},
		{"ai.autonomy_mode", mode, false},
		{"ai.auto_patrol_enabled", strconv.FormatBool(in.AutoPatrolEnabled), false},
		{"ai.patrol_interval_min", strconv.Itoa(interval), false},
		{"ai.control_plane_pub_url", pubURL, false},
		{"ai.enabled", strconv.FormatBool(in.Enabled), false},
	}
	for _, p := range pairs {
		if err := s.setKV(p.k, p.v, p.enc); err != nil {
			return AIConfig{}, err
		}
	}
	return s.GetAIConfig(false), nil
}

func parseFloatStr(v string, def float64) float64 {
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return def
	}
	return f
}

func (s *SettingsService) GetPaymentConfig(includeSecret bool) PaymentConfig {
	m := s.getAllMap()
	isProd := strings.EqualFold(s.appEnv, "production")
	hasSaved := parseBoolStr(s.getPlain(m, "pay.has_saved", ""), false)
	sandboxEnabled := !isProd && parseBoolStr(s.getPlain(m, "pay.sandbox_enabled", ""), !isProd)
	pubURL := s.getPlain(m, "pay.public_base_url", "")
	if pubURL == "" {
		pubURL = s.getPlain(m, "ai.control_plane_pub_url", "https://api.your-domain.com")
	}

	channels := make(map[string]PaymentChannelConfig, len(supportedPaymentChannels))
	for _, ch := range supportedPaymentChannels {
		prefix := "pay." + ch + "."
		secret := s.getPlain(m, prefix+"secret", "")
		if secret == "" {
			if envKey := paymentSecretEnvKeys[ch]; envKey != "" {
				secret = strings.TrimSpace(os.Getenv(envKey))
			}
		}
		apiKey := s.getPlain(m, prefix+"api_key", "")
		if apiKey == "" && ch == "stripe" {
			apiKey = strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY"))
		}
		privKey := s.getPlain(m, prefix+"private_key", "")
		pubKey := s.getPlain(m, prefix+"public_key", "")
		saJSON := s.getPlain(m, prefix+"service_account_json", "")
		wallet := s.getPlain(m, prefix+"wallet_address", "")
		rate := parseFloatStr(s.getPlain(m, prefix+"exchange_rate", ""), 7.2)
		defAppID := ""
		if ch == "google_play" || ch == "apple_iap" {
			defAppID = "com.hfdq.swiftbird"
		}
		appID := s.getPlain(m, prefix+"app_id", defAppID)
		merchantID := s.getPlain(m, prefix+"merchant_id", "")
		mchSerial := s.getPlain(m, prefix+"mch_serial_no", "")
		pubKeyID := s.getPlain(m, prefix+"public_key_id", "")
		issuerID := s.getPlain(m, prefix+"issuer_id", "")
		gwMode := s.getPlain(m, prefix+"gateway_mode", "direct")
		apiBase := s.getPlain(m, prefix+"api_base_url", "")
		retURL := s.getPlain(m, prefix+"return_url", "")
		cancelURL := s.getPlain(m, prefix+"cancel_url", "")
		h5Domain := s.getPlain(m, prefix+"h5_domain", "")
		sandbox := parseBoolStr(s.getPlain(m, prefix+"sandbox", ""), false)
		supportApp := parseBoolStr(s.getPlain(m, prefix+"support_app", ""), true)
		supportQR := parseBoolStr(s.getPlain(m, prefix+"support_qr", ""), true)

		missing := missingPaymentFields(ch, payment.ChannelRuntime{
			AppID:              appID,
			MerchantID:         merchantID,
			MchSerialNo:        mchSerial,
			APIKey:             apiKey,
			Secret:             secret,
			PrivateKey:         privKey,
			PublicKey:          pubKey,
			PublicKeyID:        pubKeyID,
			IssuerID:           issuerID,
			ServiceAccountJSON: saJSON,
			GatewayMode:        gwMode,
			APIBaseURL:         apiBase,
			WalletAddress:      wallet,
		})
		configured := len(missing) == 0

		// Default disabled until explicitly configured & enabled ("configure one, show one").
		enabled := parseBoolStr(s.getPlain(m, prefix+"enabled", ""), false) && configured

		item := PaymentChannelConfig{
			Enabled:           enabled,
			Sandbox:           sandbox,
			AppID:             appID,
			MerchantID:        merchantID,
			MchSerialNo:       mchSerial,
			HasAPIKey:         apiKey != "",
			HasSecret:         secret != "",
			HasPrivateKey:     privKey != "",
			PublicKey:         pubKey,
			PublicKeyID:       pubKeyID,
			IssuerID:          issuerID,
			HasServiceAccount: saJSON != "",
			GatewayMode:       gwMode,
			APIBaseURL:        apiBase,
			ReturnURL:         retURL,
			CancelURL:         cancelURL,
			H5Domain:          h5Domain,
			WalletAddress:     wallet,
			ExchangeRate:      rate,
			SupportApp:        supportApp,
			SupportQR:         supportQR,
			Configured:        configured,
			MissingFields:     missing,
		}
		if includeSecret {
			item.Secret = secret
			item.APIKey = apiKey
			item.PrivateKey = privKey
			item.ServiceAccountJSON = saJSON
		}
		channels[ch] = item
	}

	return PaymentConfig{
		SandboxEnabled: sandboxEnabled,
		SandboxLocked:  isProd,
		PublicBaseURL:  strings.TrimRight(pubURL, "/"),
		HasSaved:       hasSaved,
		Channels:       channels,
	}
}

func missingPaymentFields(ch string, rt payment.ChannelRuntime) []string {
	var m []string
	req := func(val, label string) {
		if strings.TrimSpace(val) == "" {
			m = append(m, label)
		}
	}
	switch ch {
	case "alipay":
		req(rt.AppID, "AppID")
		req(rt.PrivateKey, "应用私钥 (RSA2)")
		req(rt.PublicKey, "支付宝公钥")
	case "wechat":
		req(rt.AppID, "AppID")
		req(rt.MerchantID, "商户号 MchID")
		req(rt.MchSerialNo, "商户证书序列号")
		req(rt.PrivateKey, "商户私钥 (apiclient_key.pem)")
		if len(strings.TrimSpace(rt.Secret)) != 32 {
			m = append(m, "APIv3 密钥（需 32 位）")
		}
		req(rt.PublicKey, "微信支付公钥/平台证书")
	case "stripe":
		req(rt.APIKey, "Secret Key (sk_...)")
		req(rt.Secret, "Webhook Secret (whsec_...)")
	case "usdt":
		switch strings.ToLower(strings.TrimSpace(rt.GatewayMode)) {
		case "epusdt":
			req(rt.APIBaseURL, "Epusdt 网关 URL")
			req(rt.APIKey, "Epusdt 认证 Token")
		case "webhook":
			req(rt.WalletAddress, "TRC20 收款地址")
			req(rt.Secret, "Webhook 签名密钥")
		default:
			req(rt.WalletAddress, "TRC20 收款地址")
		}
	case "apple_iap":
		req(rt.AppID, "Bundle ID")
		req(rt.IssuerID, "Issuer ID")
		req(rt.PublicKeyID, "Key ID")
		req(rt.PrivateKey, "IAP 私钥 (.p8)")
	case "google_play":
		req(rt.AppID, "应用包名")
		req(rt.ServiceAccountJSON, "Service Account JSON")
		req(rt.Secret, "Pub/Sub Audience")
	}
	if m == nil {
		return []string{}
	}
	return m
}

func (s *SettingsService) SavePaymentConfig(in PaymentConfig) (PaymentConfig, error) {
	cur := s.GetPaymentConfig(true)
	isProd := strings.EqualFold(s.appEnv, "production")
	sandbox := in.SandboxEnabled
	if isProd {
		sandbox = false
	}

	type kv struct {
		k   string
		v   string
		enc bool
	}
	pending := []kv{
		{"pay.has_saved", "true", false},
		{"pay.sandbox_enabled", strconv.FormatBool(sandbox), false},
	}
	if pubURL := strings.TrimRight(strings.TrimSpace(in.PublicBaseURL), "/"); pubURL != "" {
		pending = append(pending, kv{"pay.public_base_url", pubURL, false})
	}

	resolveSecret := func(incoming, prev string, clear bool) string {
		if clear {
			return ""
		}
		if t := strings.TrimSpace(incoming); t != "" {
			return t
		}
		return prev
	}

	for _, ch := range supportedPaymentChannels {
		prefix := "pay." + ch + "."
		prev := cur.Channels[ch]
		incoming, exists := in.Channels[ch]
		if !exists {
			incoming = prev
			incoming.ClearAPIKey = false
			incoming.ClearSecret = false
			incoming.ClearPrivateKey = false
			incoming.ClearServiceAcct = false
		}

		nextSecret := resolveSecret(incoming.Secret, prev.Secret, incoming.ClearSecret)
		nextAPIKey := resolveSecret(incoming.APIKey, prev.APIKey, incoming.ClearAPIKey)
		nextPrivKey := resolveSecret(incoming.PrivateKey, prev.PrivateKey, incoming.ClearPrivateKey)
		nextSA := resolveSecret(incoming.ServiceAccountJSON, prev.ServiceAccountJSON, incoming.ClearServiceAcct)

		rate := incoming.ExchangeRate
		if rate <= 0 {
			rate = prev.ExchangeRate
			if rate <= 0 {
				rate = 7.2
			}
		}
		gwMode := strings.ToLower(strings.TrimSpace(incoming.GatewayMode))
		if gwMode == "" {
			gwMode = "direct"
		}

		// Validate key formats if provided
		if (ch == "alipay" || ch == "wechat") && strings.TrimSpace(incoming.PrivateKey) != "" {
			if _, err := payment.ParseRSAPrivateKey(nextPrivKey); err != nil {
				return PaymentConfig{}, errors.New(ch + " 私钥格式错误：" + err.Error())
			}
		}
		if (ch == "alipay" || ch == "wechat") && strings.TrimSpace(incoming.PublicKey) != "" && incoming.PublicKey != prev.PublicKey {
			if _, err := payment.ParseRSAPublicKey(incoming.PublicKey); err != nil {
				return PaymentConfig{}, errors.New(ch + " 公钥/证书格式错误：" + err.Error())
			}
		}
		if ch == "apple_iap" && strings.TrimSpace(incoming.PrivateKey) != "" {
			if _, err := payment.ParseECPrivateKey(nextPrivKey); err != nil {
				return PaymentConfig{}, errors.New("Apple IAP .p8 私钥格式错误：" + err.Error())
			}
		}
		if ch == "google_play" && nextSA != "" {
			gp := payment.NewGooglePlayProvider(payment.ChannelRuntime{
				AppID: "check", ServiceAccountJSON: nextSA, Secret: "check",
			})
			if !gp.IsConfigured() {
				return PaymentConfig{}, errors.New("Google Play Service Account JSON 缺少 client_email 或 private_key")
			}
		}

		missing := missingPaymentFields(ch, payment.ChannelRuntime{
			AppID:              incoming.AppID,
			MerchantID:         incoming.MerchantID,
			MchSerialNo:        incoming.MchSerialNo,
			APIKey:             nextAPIKey,
			Secret:             nextSecret,
			PrivateKey:         nextPrivKey,
			PublicKey:          incoming.PublicKey,
			PublicKeyID:        incoming.PublicKeyID,
			IssuerID:           incoming.IssuerID,
			ServiceAccountJSON: nextSA,
			GatewayMode:        gwMode,
			APIBaseURL:         incoming.APIBaseURL,
			WalletAddress:      incoming.WalletAddress,
		})
		if incoming.Enabled && len(missing) > 0 {
			return PaymentConfig{}, errors.New("无法启用 " + ch + "，请先填写：" + strings.Join(missing, "、"))
		}

		pending = append(pending,
			kv{prefix + "enabled", strconv.FormatBool(incoming.Enabled), false},
			kv{prefix + "sandbox", strconv.FormatBool(incoming.Sandbox), false},
			kv{prefix + "app_id", strings.TrimSpace(incoming.AppID), false},
			kv{prefix + "merchant_id", strings.TrimSpace(incoming.MerchantID), false},
			kv{prefix + "mch_serial_no", strings.TrimSpace(incoming.MchSerialNo), false},
			kv{prefix + "api_key", nextAPIKey, true},
			kv{prefix + "secret", nextSecret, true},
			kv{prefix + "private_key", nextPrivKey, true},
			kv{prefix + "public_key", strings.TrimSpace(incoming.PublicKey), false},
			kv{prefix + "public_key_id", strings.TrimSpace(incoming.PublicKeyID), false},
			kv{prefix + "issuer_id", strings.TrimSpace(incoming.IssuerID), false},
			kv{prefix + "service_account_json", nextSA, true},
			kv{prefix + "gateway_mode", gwMode, false},
			kv{prefix + "api_base_url", strings.TrimRight(strings.TrimSpace(incoming.APIBaseURL), "/"), false},
			kv{prefix + "return_url", strings.TrimSpace(incoming.ReturnURL), false},
			kv{prefix + "cancel_url", strings.TrimSpace(incoming.CancelURL), false},
			kv{prefix + "h5_domain", strings.TrimSpace(incoming.H5Domain), false},
			kv{prefix + "wallet_address", strings.TrimSpace(incoming.WalletAddress), false},
			kv{prefix + "exchange_rate", strconv.FormatFloat(rate, 'f', 2, 64), false},
			kv{prefix + "support_app", strconv.FormatBool(incoming.SupportApp), false},
			kv{prefix + "support_qr", strconv.FormatBool(incoming.SupportQR), false},
		)
	}

	for _, p := range pending {
		if err := s.setKV(p.k, p.v, p.enc); err != nil {
			return PaymentConfig{}, err
		}
	}
	return s.GetPaymentConfig(false), nil
}
