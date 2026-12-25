package payment

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WeChatPayProvider implements official WeChat Pay API v3 (WECHATPAY2-SHA256-RSA2048 + AES-256-GCM decrypt).
// Supports:
//   - qr:  POST /v3/pay/transactions/native -> code_url + QR PNG
//   - app: POST /v3/pay/transactions/h5 -> h5_url (auto-launches WeChat App in mobile browser)
//          AND POST /v3/pay/transactions/app (when pay_mode="app_sdk") -> prepay_id + signed app_params
type WeChatPayProvider struct {
	cfg ChannelRuntime
}

func NewWeChatPayProvider(cfg ChannelRuntime) *WeChatPayProvider {
	return &WeChatPayProvider{cfg: cfg}
}

func (p *WeChatPayProvider) Channel() string     { return "wechat" }
func (p *WeChatPayProvider) DisplayName() string { return "微信支付" }

func (p *WeChatPayProvider) IsConfigured() bool {
	return strings.TrimSpace(p.cfg.AppID) != "" &&
		strings.TrimSpace(p.cfg.MerchantID) != "" &&
		strings.TrimSpace(p.cfg.MchSerialNo) != "" &&
		strings.TrimSpace(p.cfg.PrivateKey) != "" &&
		len(strings.TrimSpace(p.cfg.Secret)) == 32 &&
		strings.TrimSpace(p.cfg.PublicKey) != ""
}

func (p *WeChatPayProvider) SupportedModes() []string {
	modes := make([]string, 0, 2)
	if p.cfg.SupportApp {
		modes = append(modes, "app")
	}
	if p.cfg.SupportQR {
		modes = append(modes, "qr")
	}
	if len(modes) == 0 {
		return []string{"app", "qr"}
	}
	return modes
}

func (p *WeChatPayProvider) apiBase() string {
	if strings.TrimSpace(p.cfg.APIBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(p.cfg.APIBaseURL), "/")
	}
	return "https://api.mch.weixin.qq.com"
}

func (p *WeChatPayProvider) signV3(method, canonicalURL, timestamp, nonce string, body []byte, priv *rsa.PrivateKey) (string, error) {
	msg := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n", method, canonicalURL, timestamp, nonce, string(body))
	digest := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func (p *WeChatPayProvider) doV3Post(path string, payload map[string]any, priv *rsa.PrivateKey) ([]byte, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := randomNonceHex(16)
	sig, err := p.signV3(http.MethodPost, path, ts, nonce, bodyBytes, priv)
	if err != nil {
		return nil, fmt.Errorf("微信支付 v3 签名失败: %w", err)
	}
	auth := fmt.Sprintf(
		`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`,
		strings.TrimSpace(p.cfg.MerchantID), nonce, sig, ts, strings.TrimSpace(p.cfg.MchSerialNo),
	)
	httpReq, err := http.NewRequest(http.MethodPost, p.apiBase()+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", auth)
	if pkid := strings.TrimSpace(p.cfg.PublicKeyID); pkid != "" {
		httpReq.Header.Set("Wechatpay-Serial", pkid)
	}

	resp, err := sharedHTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("请求微信支付 v3 接口失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var wxErr struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &wxErr)
		if wxErr.Message != "" {
			return nil, fmt.Errorf("微信支付下单失败 (%s): %s", wxErr.Code, wxErr.Message)
		}
		return nil, fmt.Errorf("微信支付下单失败 (HTTP %d): %s", resp.StatusCode, string(raw))
	}
	return raw, nil
}

func (p *WeChatPayProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("微信支付未配置完整（需 AppID、商户号、证书序列号、商户私钥、32位 APIv3 密钥及微信公钥/平台证书）")
	}
	priv, err := ParseRSAPrivateKey(p.cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("微信商户私钥无效: %w", err)
	}
	mode := strings.ToLower(strings.TrimSpace(req.PayMode))
	if mode == "" || mode == "auto" {
		mode = p.SupportedModes()[0]
	}

	desc := strings.TrimSpace(req.PlanName)
	if desc == "" {
		desc = "飞羽加速订阅"
	}
	cur := strings.ToUpper(strings.TrimSpace(req.Currency))
	if cur == "" {
		cur = "CNY"
	}
	basePayload := map[string]any{
		"appid":        strings.TrimSpace(p.cfg.AppID),
		"mchid":        strings.TrimSpace(p.cfg.MerchantID),
		"description":  desc,
		"out_trade_no": req.OrderNo,
		"notify_url":   strings.TrimSpace(req.NotifyURL),
		"amount": map[string]any{
			"total":    req.AmountCents,
			"currency": cur,
		},
	}

	switch mode {
	case "qr", "web":
		raw, err := p.doV3Post("/v3/pay/transactions/native", basePayload, priv)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			CodeURL string `json:"code_url"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.CodeURL == "" {
			return nil, errors.New("微信 Native 下单未返回 code_url")
		}
		return map[string]any{
			"channel":           "wechat",
			"pay_mode":          "qr",
			"order_no":          req.OrderNo,
			"amount_cents":      req.AmountCents,
			"code_url":          parsed.CodeURL,
			"qr_code":           parsed.CodeURL,
			"qr_image_data_url": BuildQRDataURL(parsed.CodeURL),
		}, nil

	case "app", "h5":
		clientIP := strings.TrimSpace(req.ClientIP)
		if clientIP == "" || clientIP == "::1" {
			clientIP = "127.0.0.1"
		}
		h5Payload := make(map[string]any, len(basePayload)+1)
		for k, v := range basePayload {
			h5Payload[k] = v
		}
		h5Info := map[string]any{
			"type":     "Wap",
			"app_name": "飞羽加速",
		}
		if dom := strings.TrimSpace(p.cfg.H5Domain); dom != "" {
			h5Info["app_url"] = dom
		}
		h5Payload["scene_info"] = map[string]any{
			"payer_client_ip": clientIP,
			"h5_info":         h5Info,
		}
		raw, err := p.doV3Post("/v3/pay/transactions/h5", h5Payload, priv)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			H5URL string `json:"h5_url"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.H5URL == "" {
			return nil, errors.New("微信 H5 下单未返回 h5_url")
		}
		h5URL := parsed.H5URL
		ret := strings.TrimSpace(req.ReturnURL)
		if ret == "" {
			ret = strings.TrimSpace(p.cfg.ReturnURL)
		}
		if ret != "" {
			sep := "&"
			if !strings.Contains(h5URL, "?") {
				sep = "?"
			}
			h5URL += sep + "redirect_url=" + url.QueryEscape(ret)
		}
		return map[string]any{
			"channel":      "wechat",
			"pay_mode":     "app",
			"order_no":     req.OrderNo,
			"amount_cents": req.AmountCents,
			"h5_url":       h5URL,
			"pay_url":      h5URL,
			"app_scheme":   h5URL,
		}, nil

	case "app_sdk":
		raw, err := p.doV3Post("/v3/pay/transactions/app", basePayload, priv)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			PrepayID string `json:"prepay_id"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.PrepayID == "" {
			return nil, errors.New("微信 APP 下单未返回 prepay_id")
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		nonce := randomNonceHex(16)
		signMsg := fmt.Sprintf("%s\n%s\n%s\n%s\n", strings.TrimSpace(p.cfg.AppID), ts, nonce, parsed.PrepayID)
		digest := sha256.Sum256([]byte(signMsg))
		sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"channel":      "wechat",
			"pay_mode":     "app_sdk",
			"order_no":     req.OrderNo,
			"amount_cents": req.AmountCents,
			"prepay_id":    parsed.PrepayID,
			"app_params": map[string]string{
				"appid":     strings.TrimSpace(p.cfg.AppID),
				"partnerid": strings.TrimSpace(p.cfg.MerchantID),
				"prepayid":  parsed.PrepayID,
				"package":   "Sign=WXPay",
				"noncestr":  nonce,
				"timestamp": ts,
				"sign":      base64.StdEncoding.EncodeToString(sig),
			},
		}, nil

	default:
		return nil, fmt.Errorf("微信支付不支持的支付模式: %s", mode)
	}
}

func (p *WeChatPayProvider) VerifyWebhook(headers map[string]string, body []byte) (*WebhookResult, error) {
	if !p.IsConfigured() {
		return nil, errors.New("微信支付未配置完整，拒绝回调")
	}
	pub, err := ParseRSAPublicKey(p.cfg.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("微信支付公钥/平台证书无效: %w", err)
	}
	tsStr := strings.TrimSpace(headers["wechatpay-timestamp"])
	nonce := strings.TrimSpace(headers["wechatpay-nonce"])
	sigB64 := strings.TrimSpace(headers["wechatpay-signature"])
	if tsStr == "" || nonce == "" || sigB64 == "" {
		return nil, errors.New("微信回调缺少签名请求头")
	}
	if ts, err := strconv.ParseInt(tsStr, 10, 64); err == nil {
		if math.Abs(float64(time.Now().Unix()-ts)) > 300 {
			return nil, errors.New("微信回调时间戳已过期")
		}
	}
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, errors.New("微信回调签名 Base64 解码失败")
	}
	msg := fmt.Sprintf("%s\n%s\n%s\n", tsStr, nonce, string(body))
	digest := sha256.Sum256([]byte(msg))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, errors.New("微信支付 RSA-SHA256 验签失败")
	}

	var env struct {
		ID        string `json:"id"`
		EventType string `json:"event_type"`
		Resource  struct {
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			AssociatedData string `json:"associated_data"`
			Nonce          string `json:"nonce"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Resource.Ciphertext == "" {
		return nil, errors.New("微信回调体格式无效")
	}
	plain, err := decryptAES256GCM(strings.TrimSpace(p.cfg.Secret), env.Resource.AssociatedData, env.Resource.Nonce, env.Resource.Ciphertext)
	if err != nil {
		return nil, err
	}

	var tx struct {
		OutTradeNo    string `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		RefundStatus  string `json:"refund_status"`
		RefundID      string `json:"refund_id"`
		Amount        struct {
			Total  int64 `json:"total"`
			Refund int64 `json:"refund"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(plain, &tx); err != nil || tx.OutTradeNo == "" {
		return nil, errors.New("微信解密数据缺少 out_trade_no")
	}

	ev := "charge"
	extID := tx.TransactionID
	amt := tx.Amount.Total
	if strings.Contains(strings.ToUpper(env.EventType), "REFUND") {
		if tx.RefundStatus != "SUCCESS" {
			return nil, fmt.Errorf("忽略非成功退款状态: %s", tx.RefundStatus)
		}
		ev = "refund"
		if tx.RefundID != "" {
			extID = tx.RefundID
		}
		amt = tx.Amount.Refund
	} else if tx.TradeState != "SUCCESS" {
		return nil, fmt.Errorf("忽略非成功交易状态: %s", tx.TradeState)
	}
	if extID == "" {
		extID = "WX-" + tx.OutTradeNo
	}
	return &WebhookResult{
		OrderNo:      tx.OutTradeNo,
		ExternalTxID: extID,
		EventType:    ev,
		AmountCents:  amt,
		RawPayload:   string(plain),
	}, nil
}

func (p *WeChatPayProvider) WebhookSuccessResponse() (int, string, []byte) {
	return http.StatusOK, "application/json; charset=utf-8", []byte(`{"code":"SUCCESS","message":"成功"}`)
}

func (p *WeChatPayProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	b, _ := json.Marshal(map[string]string{"code": "FAIL", "message": err.Error()})
	return http.StatusBadRequest, "application/json; charset=utf-8", b
}
