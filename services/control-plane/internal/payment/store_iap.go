package payment

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ==========================================
// Apple IAP (StoreKit 2 / App Store Server Notifications v2)
// ==========================================

type AppleIAPProvider struct {
	cfg ChannelRuntime
}

func NewAppleIAPProvider(cfg ChannelRuntime) *AppleIAPProvider {
	return &AppleIAPProvider{cfg: cfg}
}

func (p *AppleIAPProvider) Channel() string          { return "apple_iap" }
func (p *AppleIAPProvider) DisplayName() string      { return "Apple 内购" }
func (p *AppleIAPProvider) SupportedModes() []string { return []string{"iap"} }

func (p *AppleIAPProvider) IsConfigured() bool {
	return strings.TrimSpace(p.cfg.AppID) != "" &&
		strings.TrimSpace(p.cfg.IssuerID) != "" &&
		strings.TrimSpace(p.cfg.PublicKeyID) != "" &&
		strings.TrimSpace(p.cfg.PrivateKey) != ""
}

func (p *AppleIAPProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("Apple IAP 未配置完整（需 Bundle ID、Issuer ID、Key ID、.p8 私钥）")
	}
	return map[string]any{
		"channel":       "apple_iap",
		"pay_mode":      "iap",
		"order_no":      req.OrderNo,
		"amount_cents":  req.AmountCents,
		"currency":      req.Currency,
		"plan_name":     req.PlanName,
		"bundle_id":     strings.TrimSpace(p.cfg.AppID),
		"sandbox":       p.cfg.Sandbox,
		"storekit_mode": "storekit2_app_account_token",
	}, nil
}

// verifyAppleJWS verifies an Apple StoreKit 2 ES256 JWS using its x5c certificate chain.
// If rootCertPEM is provided, verifies the x5c chain against that Apple Root CA.
func verifyAppleJWS(jws, rootCertPEM string) ([]byte, error) {
	parts := strings.Split(strings.TrimSpace(jws), ".")
	if len(parts) != 3 {
		return nil, errors.New("Apple JWS 格式无效（需 3 段）")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("Apple JWS header 解码失败")
	}
	var hdr struct {
		Alg string   `json:"alg"`
		X5C []string `json:"x5c"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return nil, errors.New("Apple JWS header JSON 无效")
	}
	if hdr.Alg != "ES256" || len(hdr.X5C) == 0 {
		return nil, errors.New("Apple JWS 必须为 ES256 且携带 x5c 证书链")
	}

	certs := make([]*x509.Certificate, 0, len(hdr.X5C))
	for _, cB64 := range hdr.X5C {
		der, err := base64.StdEncoding.DecodeString(cB64)
		if err != nil {
			return nil, errors.New("Apple x5c 证书解码失败")
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, errors.New("Apple x5c 证书解析失败")
		}
		certs = append(certs, cert)
	}
	leaf := certs[0]
	if strings.TrimSpace(rootCertPEM) != "" {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(normalizePEM(rootCertPEM, "CERTIFICATE")) {
			return nil, errors.New("配置的 Apple Root CA 证书无效")
		}
		inters := x509.NewCertPool()
		for _, ic := range certs[1:] {
			inters.AddCert(ic)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: inters}); err != nil {
			return nil, fmt.Errorf("Apple x5c 证书链校验失败: %w", err)
		}
	}

	ecPub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("Apple 叶证书公钥非 ECDSA 类型")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != 64 {
		return nil, errors.New("Apple ES256 签名长度无效")
	}
	r := new(big.Int).SetBytes(sigBytes[:32])
	s := new(big.Int).SetBytes(sigBytes[32:])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(ecPub, digest[:], r, s) {
		return nil, errors.New("Apple JWS ES256 验签失败")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("Apple JWS payload 解码失败")
	}
	return payload, nil
}

func (p *AppleIAPProvider) VerifyWebhook(_ map[string]string, body []byte) (*WebhookResult, error) {
	if !p.IsConfigured() {
		return nil, errors.New("Apple IAP 未配置完整，拒绝回调")
	}
	var env struct {
		SignedPayload string `json:"signedPayload"`
	}
	if err := json.Unmarshal(body, &env); err != nil || strings.TrimSpace(env.SignedPayload) == "" {
		return nil, errors.New("Apple v2 回调缺少 signedPayload")
	}
	outerBytes, err := verifyAppleJWS(env.SignedPayload, p.cfg.PublicKey)
	if err != nil {
		return nil, err
	}
	var outer struct {
		NotificationType string `json:"notificationType"`
		Data             struct {
			BundleID              string `json:"bundleId"`
			SignedTransactionInfo string `json:"signedTransactionInfo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(outerBytes, &outer); err != nil {
		return nil, errors.New("Apple 外层通知 JSON 无效")
	}
	if outer.Data.BundleID != "" && !strings.EqualFold(outer.Data.BundleID, strings.TrimSpace(p.cfg.AppID)) {
		return nil, errors.New("Apple 回调 bundleId 不匹配")
	}
	if outer.Data.SignedTransactionInfo == "" {
		return nil, errors.New("Apple 通知缺少 signedTransactionInfo")
	}
	txBytes, err := verifyAppleJWS(outer.Data.SignedTransactionInfo, p.cfg.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("Apple 交易 JWS 校验失败: %w", err)
	}
	var tx struct {
		TransactionID         string `json:"transactionId"`
		OriginalTransactionID string `json:"originalTransactionId"`
		AppAccountToken       string `json:"appAccountToken"`
		Price                 int64  `json:"price"` // milliunits
	}
	if err := json.Unmarshal(txBytes, &tx); err != nil || tx.TransactionID == "" {
		return nil, errors.New("Apple 交易信息缺少 transactionId")
	}
	orderNo := strings.TrimSpace(tx.AppAccountToken)
	if orderNo == "" {
		orderNo = strings.TrimSpace(tx.OriginalTransactionID)
	}
	if orderNo == "" {
		return nil, errors.New("Apple 交易缺少 appAccountToken 订单关联")
	}
	ev := "charge"
	switch strings.ToUpper(outer.NotificationType) {
	case "REFUND", "REVOKE":
		ev = "refund"
	case "DID_RENEW":
		ev = "renew"
	case "SUBSCRIBED", "ONE_TIME_CHARGE", "OFFER_REDEEMED":
		ev = "charge"
	default:
		return nil, fmt.Errorf("忽略非入账 Apple 通知: %s", outer.NotificationType)
	}
	return &WebhookResult{
		OrderNo:      orderNo,
		ExternalTxID: "APPLE-" + tx.TransactionID,
		EventType:    ev,
		AmountCents:  tx.Price / 10,
		RawPayload:   string(txBytes),
	}, nil
}

func (p *AppleIAPProvider) WebhookSuccessResponse() (int, string, []byte) { return defaultJSONSuccess() }
func (p *AppleIAPProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	return defaultJSONFailure(err)
}

// ==========================================
// Google Play Billing (RTDN Pub/Sub + Developer API subscriptionsv2.get)
// ==========================================

type GooglePlayProvider struct {
	cfg ChannelRuntime
}

func NewGooglePlayProvider(cfg ChannelRuntime) *GooglePlayProvider {
	return &GooglePlayProvider{cfg: cfg}
}

func (p *GooglePlayProvider) Channel() string          { return "google_play" }
func (p *GooglePlayProvider) DisplayName() string      { return "Google Play" }
func (p *GooglePlayProvider) SupportedModes() []string { return []string{"iap"} }

type googleServiceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

func (p *GooglePlayProvider) IsConfigured() bool {
	if strings.TrimSpace(p.cfg.AppID) == "" || strings.TrimSpace(p.cfg.ServiceAccountJSON) == "" || strings.TrimSpace(p.cfg.Secret) == "" {
		return false
	}
	var sa googleServiceAccount
	if err := json.Unmarshal([]byte(p.cfg.ServiceAccountJSON), &sa); err != nil {
		return false
	}
	return sa.ClientEmail != "" && sa.PrivateKey != ""
}

func (p *GooglePlayProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("Google Play 未配置完整（需应用包名、Service Account JSON、Pub/Sub Audience）")
	}
	return map[string]any{
		"channel":               "google_play",
		"pay_mode":              "iap",
		"order_no":              req.OrderNo,
		"amount_cents":          req.AmountCents,
		"currency":              req.Currency,
		"plan_name":             req.PlanName,
		"package_name":          strings.TrimSpace(p.cfg.AppID),
		"obfuscated_account_id": req.OrderNo,
	}, nil
}

func (p *GooglePlayProvider) fetchAccessToken(sa googleServiceAccount) (string, error) {
	block, _ := pem.Decode(normalizePEM(sa.PrivateKey, "PRIVATE KEY"))
	if block == nil {
		return "", errors.New("Google Service Account 私钥无效")
	}
	privAny, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}
	priv, ok := privAny.(*rsa.PrivateKey)
	if !ok {
		return "", errors.New("Google Service Account 私钥非 RSA")
	}
	tokenURI := sa.TokenURI
	if tokenURI == "" {
		tokenURI = "https://oauth2.googleapis.com/token"
	}
	now := time.Now().Unix()
	hdrB, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	clmB, _ := json.Marshal(map[string]any{
		"iss":   sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/androidpublisher",
		"aud":   tokenURI,
		"iat":   now,
		"exp":   now + 3600,
	})
	signingInput := base64.RawURLEncoding.EncodeToString(hdrB) + "." + base64.RawURLEncoding.EncodeToString(clmB)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	assertion := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	resp, err := sharedHTTPClient.PostForm(tokenURI, form)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Google OAuth2 换取令牌失败 (HTTP %d)", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AccessToken == "" {
		return "", errors.New("Google OAuth2 未返回 access_token")
	}
	return out.AccessToken, nil
}

func verifyGoogleOIDCToken(bearer, expectedAud, tokenInfoBase string) error {
	tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(bearer), "Bearer "))
	if tok == "" {
		return errors.New("缺少 Pub/Sub Authorization Bearer OIDC 令牌")
	}
	base := strings.TrimRight(strings.TrimSpace(tokenInfoBase), "/")
	if base == "" {
		base = "https://oauth2.googleapis.com"
	}
	resp, err := sharedHTTPClient.Get(base + "/tokeninfo?id_token=" + url.QueryEscape(tok))
	if err != nil {
		return fmt.Errorf("校验 Google OIDC 令牌失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("Google OIDC 令牌无效或已过期")
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var info struct {
		Aud           string `json:"aud"`
		EmailVerified any    `json:"email_verified"`
		Iss           string `json:"iss"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return errors.New("Google tokeninfo 响应解析失败")
	}
	if info.Aud != strings.TrimSpace(expectedAud) {
		return errors.New("Google OIDC aud 不匹配")
	}
	if info.Iss != "" && info.Iss != "https://accounts.google.com" && info.Iss != "accounts.google.com" {
		return errors.New("Google OIDC iss 无效")
	}
	return nil
}

func (p *GooglePlayProvider) VerifyWebhook(headers map[string]string, body []byte) (*WebhookResult, error) {
	if !p.IsConfigured() {
		return nil, errors.New("Google Play 未配置完整，拒绝回调")
	}
	if err := verifyGoogleOIDCToken(headers["authorization"], p.cfg.Secret, p.cfg.PublicKeyID); err != nil {
		return nil, err
	}
	var push struct {
		Message struct {
			Data      string `json:"data"`
			MessageID string `json:"messageId"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &push); err != nil || push.Message.Data == "" {
		return nil, errors.New("Pub/Sub 推送体缺少 message.data")
	}
	dataBytes, err := base64.StdEncoding.DecodeString(push.Message.Data)
	if err != nil {
		return nil, errors.New("Pub/Sub message.data Base64 解码失败")
	}
	var notif struct {
		PackageName              string `json:"packageName"`
		SubscriptionNotification *struct {
			NotificationType int    `json:"notificationType"`
			PurchaseToken    string `json:"purchaseToken"`
		} `json:"subscriptionNotification"`
	}
	if err := json.Unmarshal(dataBytes, &notif); err != nil || notif.SubscriptionNotification == nil {
		return nil, errors.New("忽略非订阅 RTDN 通知")
	}
	if notif.PackageName != "" && notif.PackageName != strings.TrimSpace(p.cfg.AppID) {
		return nil, errors.New("Google Play packageName 不匹配")
	}

	// Query Google Play Developer API subscriptionsv2.get to confirm order status
	var sa googleServiceAccount
	_ = json.Unmarshal([]byte(p.cfg.ServiceAccountJSON), &sa)
	accessToken, err := p.fetchAccessToken(sa)
	if err != nil {
		return nil, err
	}
	apiBase := strings.TrimRight(strings.TrimSpace(p.cfg.APIBaseURL), "/")
	if apiBase == "" {
		apiBase = "https://androidpublisher.googleapis.com"
	}
	pt := notif.SubscriptionNotification.PurchaseToken
	subURL := fmt.Sprintf("%s/androidpublisher/v3/applications/%s/purchases/subscriptionsv2/tokens/%s",
		apiBase, url.PathEscape(strings.TrimSpace(p.cfg.AppID)), url.PathEscape(pt))
	req, _ := http.NewRequest(http.MethodGet, subURL, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("查询 Google Play 订阅失败: %w", err)
	}
	defer resp.Body.Close()
	subRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Google Play 订阅查询失败 (HTTP %d)", resp.StatusCode)
	}
	var subInfo struct {
		SubscriptionState           string `json:"subscriptionState"`
		LatestOrderID               string `json:"latestOrderId"`
		ExternalAccountIdentifiers  struct {
			ObfuscatedExternalAccountID string `json:"obfuscatedExternalAccountId"`
		} `json:"externalAccountIdentifiers"`
	}
	if err := json.Unmarshal(subRaw, &subInfo); err != nil {
		return nil, errors.New("Google Play 订阅响应解析失败")
	}
	orderNo := strings.TrimSpace(subInfo.ExternalAccountIdentifiers.ObfuscatedExternalAccountID)
	if orderNo == "" {
		return nil, errors.New("Google Play 订阅缺少 obfuscatedExternalAccountId")
	}

	ev := "charge"
	switch notif.SubscriptionNotification.NotificationType {
	case 2: // SUBSCRIPTION_RENEWED
		ev = "renew"
	case 12, 13: // REVOKED / EXPIRED
		ev = "refund"
	case 1, 4: // RECOVERED / PURCHASED
		ev = "charge"
	default:
		if subInfo.SubscriptionState != "SUBSCRIPTION_STATE_ACTIVE" {
			return nil, fmt.Errorf("忽略非激活状态 RTDN: %d (%s)", notif.SubscriptionNotification.NotificationType, subInfo.SubscriptionState)
		}
	}
	extID := subInfo.LatestOrderID
	if extID == "" {
		extID = pt
	}
	return &WebhookResult{
		OrderNo:      orderNo,
		ExternalTxID: "GPLAY-" + extID,
		EventType:    ev,
		RawPayload:   string(subRaw),
	}, nil
}

func (p *GooglePlayProvider) WebhookSuccessResponse() (int, string, []byte) {
	return http.StatusOK, "text/plain; charset=utf-8", []byte("ok")
}

func (p *GooglePlayProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	return defaultJSONFailure(err)
}
