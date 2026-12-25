package payment

import (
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
	"sort"
	"strconv"
	"strings"
	"time"
)

// AlipayProvider implements official Alipay OpenAPI RSA2 signing & form-urlencoded RSA2 verification.
// Supports:
//   - qr:  alipay.trade.precreate (Face-to-Face QR code + alipays:// deep-link scheme)
//   - app: alipay.trade.app.pay (signed order_string for native SDK) + alipay.trade.wap.pay jump URL & alipays:// scheme
//   - web: alipay.trade.page.pay (PC browser checkout URL)
type AlipayProvider struct {
	cfg ChannelRuntime
}

func NewAlipayProvider(cfg ChannelRuntime) *AlipayProvider {
	return &AlipayProvider{cfg: cfg}
}

func (p *AlipayProvider) Channel() string     { return "alipay" }
func (p *AlipayProvider) DisplayName() string { return "支付宝" }

func (p *AlipayProvider) IsConfigured() bool {
	return strings.TrimSpace(p.cfg.AppID) != "" &&
		strings.TrimSpace(p.cfg.PrivateKey) != "" &&
		strings.TrimSpace(p.cfg.PublicKey) != ""
}

func (p *AlipayProvider) SupportedModes() []string {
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

func (p *AlipayProvider) gatewayURL() string {
	if strings.TrimSpace(p.cfg.APIBaseURL) != "" {
		return strings.TrimSpace(p.cfg.APIBaseURL)
	}
	if p.cfg.Sandbox {
		return "https://openapi-sandbox.dl.alipaydev.com/gateway.do"
	}
	return "https://openapi.alipay.com/gateway.do"
}

func (p *AlipayProvider) signParams(params map[string]string, priv *rsa.PrivateKey) (string, error) {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || strings.TrimSpace(v) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	content := strings.Join(parts, "&")
	digest := sha256.Sum256([]byte(content))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("支付宝 RSA2 签名失败: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func (p *AlipayProvider) buildCommonParams(method, notifyURL, returnURL string, biz map[string]any) map[string]string {
	cst := time.FixedZone("CST", 8*3600)
	bizBytes, _ := json.Marshal(biz)
	m := map[string]string{
		"app_id":      strings.TrimSpace(p.cfg.AppID),
		"method":      method,
		"format":      "JSON",
		"charset":     "utf-8",
		"sign_type":   "RSA2",
		"timestamp":   time.Now().In(cst).Format("2006-01-02 15:04:05"),
		"version":     "1.0",
		"biz_content": string(bizBytes),
	}
	if strings.TrimSpace(notifyURL) != "" {
		m["notify_url"] = strings.TrimSpace(notifyURL)
	}
	if strings.TrimSpace(returnURL) != "" {
		m["return_url"] = strings.TrimSpace(returnURL)
	}
	return m
}

func encodeSortedQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	vals := url.Values{}
	for _, k := range keys {
		vals.Set(k, params[k])
	}
	return vals.Encode()
}

func (p *AlipayProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("支付宝未配置完整（需 AppID、应用私钥、支付宝公钥）")
	}
	priv, err := ParseRSAPrivateKey(p.cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("支付宝应用私钥无效: %w", err)
	}

	mode := strings.ToLower(strings.TrimSpace(req.PayMode))
	if mode == "" || mode == "auto" {
		modes := p.SupportedModes()
		mode = modes[0]
	}

	totalYuan := fmt.Sprintf("%.2f", float64(req.AmountCents)/100.0)
	subject := strings.TrimSpace(req.PlanName)
	if subject == "" {
		subject = "飞羽加速订阅"
	}
	returnURL := strings.TrimSpace(req.ReturnURL)
	if returnURL == "" {
		returnURL = strings.TrimSpace(p.cfg.ReturnURL)
	}

	switch mode {
	case "qr":
		biz := map[string]any{
			"out_trade_no":    req.OrderNo,
			"total_amount":    totalYuan,
			"subject":         subject,
			"timeout_express": "30m",
		}
		params := p.buildCommonParams("alipay.trade.precreate", req.NotifyURL, "", biz)
		sig, err := p.signParams(params, priv)
		if err != nil {
			return nil, err
		}
		params["sign"] = sig

		httpReq, err := http.NewRequest(http.MethodPost, p.gatewayURL(), strings.NewReader(encodeSortedQuery(params)))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		resp, err := sharedHTTPClient.Do(httpReq)
		if err != nil {
			return nil, fmt.Errorf("请求支付宝当面付接口失败: %w", err)
		}
		defer resp.Body.Close()
		rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var parsed struct {
			Res struct {
				Code       string `json:"code"`
				Msg        string `json:"msg"`
				SubCode    string `json:"sub_code"`
				SubMsg     string `json:"sub_msg"`
				OutTradeNo string `json:"out_trade_no"`
				QRCode     string `json:"qr_code"`
			} `json:"alipay_trade_precreate_response"`
		}
		if err := json.Unmarshal(rawBody, &parsed); err != nil {
			return nil, fmt.Errorf("解析支付宝响应失败: %w", err)
		}
		if parsed.Res.Code != "10000" || parsed.Res.QRCode == "" {
			msg := parsed.Res.SubMsg
			if msg == "" {
				msg = parsed.Res.Msg
			}
			return nil, fmt.Errorf("支付宝下单失败 (%s): %s", parsed.Res.SubCode, msg)
		}
		appScheme := "alipays://platformapi/startapp?saId=10000007&qrcode=" + url.QueryEscape(parsed.Res.QRCode)
		return map[string]any{
			"channel":           "alipay",
			"pay_mode":          "qr",
			"order_no":          req.OrderNo,
			"amount_cents":      req.AmountCents,
			"qr_code":           parsed.Res.QRCode,
			"qr_image_data_url": BuildQRDataURL(parsed.Res.QRCode),
			"app_scheme":        appScheme,
		}, nil

	case "app", "h5", "wap":
		// 1) Signed order string for native Alipay App SDK (alipay.trade.app.pay)
		appBiz := map[string]any{
			"out_trade_no":    req.OrderNo,
			"total_amount":    totalYuan,
			"subject":         subject,
			"product_code":    "QUICK_MSECURITY_PAY",
			"timeout_express": "30m",
		}
		appParams := p.buildCommonParams("alipay.trade.app.pay", req.NotifyURL, "", appBiz)
		appSig, err := p.signParams(appParams, priv)
		if err != nil {
			return nil, err
		}
		appParams["sign"] = appSig
		orderString := encodeSortedQuery(appParams)

		// 2) Signed WAP gateway URL (alipay.trade.wap.pay) + direct alipays:// jump scheme
		wapBiz := map[string]any{
			"out_trade_no":    req.OrderNo,
			"total_amount":    totalYuan,
			"subject":         subject,
			"product_code":    "QUICK_WAP_WAY",
			"timeout_express": "30m",
		}
		wapParams := p.buildCommonParams("alipay.trade.wap.pay", req.NotifyURL, returnURL, wapBiz)
		wapSig, err := p.signParams(wapParams, priv)
		if err != nil {
			return nil, err
		}
		wapParams["sign"] = wapSig
		wapURL := p.gatewayURL() + "?" + encodeSortedQuery(wapParams)
		appScheme := "alipays://platformapi/startapp?appId=20000067&url=" + url.QueryEscape(wapURL)

		return map[string]any{
			"channel":      "alipay",
			"pay_mode":     "app",
			"order_no":     req.OrderNo,
			"amount_cents": req.AmountCents,
			"order_string": orderString,
			"wap_url":      wapURL,
			"pay_url":      wapURL,
			"app_scheme":   appScheme,
		}, nil

	case "web":
		pageBiz := map[string]any{
			"out_trade_no":    req.OrderNo,
			"total_amount":    totalYuan,
			"subject":         subject,
			"product_code":    "FAST_INSTANT_TRADE_PAY",
			"timeout_express": "30m",
		}
		pageParams := p.buildCommonParams("alipay.trade.page.pay", req.NotifyURL, returnURL, pageBiz)
		pageSig, err := p.signParams(pageParams, priv)
		if err != nil {
			return nil, err
		}
		pageParams["sign"] = pageSig
		payURL := p.gatewayURL() + "?" + encodeSortedQuery(pageParams)
		return map[string]any{
			"channel":      "alipay",
			"pay_mode":     "web",
			"order_no":     req.OrderNo,
			"amount_cents": req.AmountCents,
			"pay_url":      payURL,
		}, nil

	default:
		return nil, fmt.Errorf("支付宝不支持的支付模式: %s", mode)
	}
}

func (p *AlipayProvider) VerifyWebhook(_ map[string]string, body []byte) (*WebhookResult, error) {
	if !p.IsConfigured() {
		return nil, errors.New("支付宝未配置完整，拒绝回调")
	}
	pub, err := ParseRSAPublicKey(p.cfg.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("支付宝公钥无效: %w", err)
	}
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, fmt.Errorf("支付宝回调表单解析失败: %w", err)
	}
	signB64 := strings.TrimSpace(values.Get("sign"))
	if signB64 == "" {
		return nil, errors.New("支付宝回调缺少 sign 字段")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(signB64)
	if err != nil {
		return nil, fmt.Errorf("支付宝 sign Base64 解码失败: %w", err)
	}

	keys := make([]string, 0, len(values))
	for k := range values {
		if k == "sign" || k == "sign_type" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+values.Get(k))
	}
	signContent := strings.Join(parts, "&")
	digest := sha256.Sum256([]byte(signContent))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return nil, errors.New("支付宝 RSA2 验签失败")
	}

	outTradeNo := strings.TrimSpace(values.Get("out_trade_no"))
	tradeNo := strings.TrimSpace(values.Get("trade_no"))
	tradeStatus := strings.TrimSpace(values.Get("trade_status"))
	if outTradeNo == "" {
		return nil, errors.New("支付宝回调缺少 out_trade_no")
	}
	if appID := strings.TrimSpace(values.Get("app_id")); appID != "" && appID != strings.TrimSpace(p.cfg.AppID) {
		return nil, errors.New("支付宝回调 app_id 不匹配")
	}

	ev := "charge"
	switch tradeStatus {
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		ev = "charge"
	case "TRADE_CLOSED":
		ev = "refund"
	default:
		return nil, fmt.Errorf("忽略非终态支付宝状态: %s", tradeStatus)
	}

	var amountCents int64
	if rawAmt := strings.TrimSpace(values.Get("total_amount")); rawAmt != "" {
		if f, err := strconv.ParseFloat(rawAmt, 64); err == nil {
			amountCents = int64(math.Round(f * 100))
		}
	}
	if tradeNo == "" {
		tradeNo = "ALI-" + outTradeNo
	}
	return &WebhookResult{
		OrderNo:      outTradeNo,
		ExternalTxID: tradeNo,
		EventType:    ev,
		AmountCents:  amountCents,
		RawPayload:   string(body),
	}, nil
}

func (p *AlipayProvider) WebhookSuccessResponse() (int, string, []byte) {
	return http.StatusOK, "text/plain; charset=utf-8", []byte("success")
}

func (p *AlipayProvider) WebhookFailureResponse(_ error) (int, string, []byte) {
	return http.StatusBadRequest, "text/plain; charset=utf-8", []byte("failure")
}
