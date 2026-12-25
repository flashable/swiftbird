package payment

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// USDTTRC20Contract is the official TRON mainnet USDT TRC-20 smart contract address.
const USDTTRC20Contract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"

// USDTProvider supports 3 real modes:
//   - direct:  Direct TRON TRC20 polling via TronGrid (zero fee; unique 2-decimal suffix assigned by BillingService)
//   - epusdt:  Official Epusdt gateway API (/api/v1/order/create-transaction + MD5 signature)
//   - webhook: Generic signed webhook gateway (X-USDT-Signature HMAC-SHA256)
type USDTProvider struct {
	cfg ChannelRuntime
}

func NewUSDTProvider(cfg ChannelRuntime) *USDTProvider {
	return &USDTProvider{cfg: cfg}
}

func (p *USDTProvider) Channel() string          { return "usdt" }
func (p *USDTProvider) DisplayName() string      { return "USDT (TRC20)" }
func (p *USDTProvider) SupportedModes() []string { return []string{"qr"} }

func (p *USDTProvider) mode() string {
	m := strings.ToLower(strings.TrimSpace(p.cfg.GatewayMode))
	switch m {
	case "epusdt", "webhook", "direct":
		return m
	default:
		return "direct"
	}
}

func (p *USDTProvider) IsConfigured() bool {
	switch p.mode() {
	case "epusdt":
		return strings.TrimSpace(p.cfg.APIBaseURL) != "" && strings.TrimSpace(p.cfg.APIKey) != ""
	case "webhook":
		return strings.TrimSpace(p.cfg.WalletAddress) != "" && strings.TrimSpace(p.cfg.Secret) != ""
	default: // direct
		return strings.TrimSpace(p.cfg.WalletAddress) != ""
	}
}

func (p *USDTProvider) rate() float64 {
	if p.cfg.ExchangeRate > 0 {
		return p.cfg.ExchangeRate
	}
	return 7.2
}

func epusdtSign(params map[string]any, token string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "signature" || v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		switch tv := params[k].(type) {
		case float64:
			if tv == math.Trunc(tv) {
				parts = append(parts, fmt.Sprintf("%s=%.0f", k, tv))
			} else {
				parts = append(parts, fmt.Sprintf("%s=%s", k, strconv.FormatFloat(tv, 'f', -1, 64)))
			}
		default:
			parts = append(parts, fmt.Sprintf("%s=%v", k, tv))
		}
	}
	raw := strings.Join(parts, "&") + strings.TrimSpace(token)
	sum := md5.Sum([]byte(raw))
	return strings.ToLower(hex.EncodeToString(sum[:]))
}

func (p *USDTProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("USDT-TRC20 未配置完整")
	}

	if p.mode() == "epusdt" {
		amountYuan := math.Round(float64(req.AmountCents)) / 100.0
		payload := map[string]any{
			"order_id":     req.OrderNo,
			"amount":       amountYuan,
			"notify_url":   strings.TrimSpace(req.NotifyURL),
			"redirect_url": strings.TrimSpace(req.ReturnURL),
		}
		if payload["redirect_url"] == "" {
			payload["redirect_url"] = strings.TrimSpace(p.cfg.ReturnURL)
		}
		payload["signature"] = epusdtSign(payload, p.cfg.APIKey)
		bodyBytes, _ := json.Marshal(payload)
		base := strings.TrimRight(strings.TrimSpace(p.cfg.APIBaseURL), "/")
		resp, err := sharedHTTPClient.Post(base+"/api/v1/order/create-transaction", "application/json", bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("请求 Epusdt 网关失败: %w", err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var parsed struct {
			StatusCode int    `json:"status_code"`
			Message    string `json:"message"`
			Data       struct {
				TradeID      string  `json:"trade_id"`
				ActualAmount float64 `json:"actual_amount"`
				Token        string  `json:"token"`
				PaymentURL   string  `json:"payment_url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.StatusCode != 200 {
			msg := parsed.Message
			if msg == "" {
				msg = string(raw)
			}
			return nil, fmt.Errorf("Epusdt 下单失败: %s", msg)
		}
		return map[string]any{
			"channel":           "usdt",
			"gateway_mode":      "epusdt",
			"pay_mode":          "qr",
			"network":           "TRC20",
			"order_no":          req.OrderNo,
			"amount_cents":      req.AmountCents,
			"wallet_address":    parsed.Data.Token,
			"usdt_amount":       fmt.Sprintf("%.4f", parsed.Data.ActualAmount),
			"qr_code":           parsed.Data.Token,
			"qr_image_data_url": BuildQRDataURL(parsed.Data.Token),
			"pay_url":           parsed.Data.PaymentURL,
			"trade_id":          parsed.Data.TradeID,
		}, nil
	}

	// direct or generic webhook
	rate := p.rate()
	usdtAmount := float64(req.AmountCents) / (rate * 100.0)
	if strings.EqualFold(req.Currency, "USD") {
		usdtAmount = float64(req.AmountCents) / 100.0
	}
	usdtAmount = math.Round(usdtAmount*100) / 100
	if usdtAmount < 0.01 {
		usdtAmount = 0.01
	}
	addr := strings.TrimSpace(p.cfg.WalletAddress)
	return map[string]any{
		"channel":           "usdt",
		"gateway_mode":      p.mode(),
		"pay_mode":          "qr",
		"network":           "TRC20",
		"order_no":          req.OrderNo,
		"amount_cents":      req.AmountCents,
		"wallet_address":    addr,
		"exchange_rate":     rate,
		"usdt_amount":       fmt.Sprintf("%.2f", usdtAmount),
		"qr_code":           addr,
		"qr_image_data_url": BuildQRDataURL(addr),
	}, nil
}

func (p *USDTProvider) VerifyWebhook(headers map[string]string, body []byte) (*WebhookResult, error) {
	if !p.IsConfigured() {
		return nil, errors.New("USDT 未配置完整，拒绝回调")
	}
	if p.mode() == "epusdt" {
		var rawMap map[string]any
		if err := json.Unmarshal(body, &rawMap); err != nil {
			return nil, errors.New("Epusdt 回调 JSON 解析失败")
		}
		gotSig, _ := rawMap["signature"].(string)
		if gotSig == "" {
			return nil, errors.New("Epusdt 回调缺少 signature")
		}
		want := epusdtSign(rawMap, p.cfg.APIKey)
		if !strings.EqualFold(gotSig, want) {
			return nil, errors.New("Epusdt MD5 验签失败")
		}
		var pl struct {
			TradeID      string  `json:"trade_id"`
			OrderID      string  `json:"order_id"`
			Amount       float64 `json:"amount"`
			BlockTxID    string  `json:"block_transaction_id"`
			Status       int     `json:"status"` // 2 = paid
		}
		_ = json.Unmarshal(body, &pl)
		if pl.Status != 2 {
			return nil, fmt.Errorf("忽略非支付成功 Epusdt 状态: %d", pl.Status)
		}
		txID := pl.BlockTxID
		if txID == "" {
			txID = pl.TradeID
		}
		return &WebhookResult{
			OrderNo:      pl.OrderID,
			ExternalTxID: "EPUSDT-" + txID,
			EventType:    "charge",
			AmountCents:  int64(math.Round(pl.Amount * 100)),
			RawPayload:   string(body),
		}, nil
	}

	if p.mode() == "direct" && strings.TrimSpace(p.cfg.Secret) == "" {
		return nil, errors.New("直连模式通过链上轮询核账，未配置 Webhook 密钥")
	}
	if err := verifyHMACSHA256HexOrB64(headers["x-usdt-signature"], p.cfg.Secret, body); err != nil {
		return nil, fmt.Errorf("USDT 验签失败: %w", err)
	}
	var pl struct {
		OrderNo     string `json:"order_no"`
		TxHash      string `json:"tx_hash"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(body, &pl); err != nil || pl.OrderNo == "" || pl.TxHash == "" {
		return nil, errors.New("USDT 回调缺少 order_no 或 tx_hash")
	}
	return &WebhookResult{
		OrderNo:      pl.OrderNo,
		ExternalTxID: "TRC20-" + pl.TxHash,
		EventType:    "charge",
		AmountCents:  pl.AmountCents,
		RawPayload:   string(body),
	}, nil
}

func (p *USDTProvider) WebhookSuccessResponse() (int, string, []byte) {
	if p.mode() == "epusdt" {
		return http.StatusOK, "text/plain; charset=utf-8", []byte("ok")
	}
	return defaultJSONSuccess()
}

func (p *USDTProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	if p.mode() == "epusdt" {
		return http.StatusBadRequest, "text/plain; charset=utf-8", []byte("fail")
	}
	return defaultJSONFailure(err)
}

// TronGridTransfer represents one confirmed incoming USDT-TRC20 transfer.
type TronGridTransfer struct {
	TxID        string
	AmountUnits int64 // in 0.01 USDT (cents), rounded from 6-decimal TRC20 integer
	TimestampMs int64
}

// FetchRecentTronGridUSDT queries TronGrid for confirmed incoming USDT-TRC20 transfers to wallet.
func FetchRecentTronGridUSDT(apiBase, apiKey, wallet string, minTimestampMs int64) ([]TronGridTransfer, error) {
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	if base == "" {
		base = "https://api.trongrid.io"
	}
	u := fmt.Sprintf(
		"%s/v1/accounts/%s/transactions/trc20?only_confirmed=true&only_to=true&limit=50&contract_address=%s&min_timestamp=%d",
		base, strings.TrimSpace(wallet), USDTTRC20Contract, minTimestampMs,
	)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if k := strings.TrimSpace(apiKey); k != "" {
		req.Header.Set("TRON-PRO-API-KEY", k)
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("TronGrid HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Data []struct {
			TransactionID  string `json:"transaction_id"`
			Value          string `json:"value"`
			BlockTimestamp int64  `json:"block_timestamp"`
			TokenInfo      struct {
				Decimals int `json:"decimals"`
			} `json:"token_info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	out := make([]TronGridTransfer, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		dec := item.TokenInfo.Decimals
		if dec <= 0 {
			dec = 6
		}
		f, err := strconv.ParseFloat(item.Value, 64)
		if err != nil || f <= 0 {
			continue
		}
		usdt := f / math.Pow10(dec)
		out = append(out, TronGridTransfer{
			TxID:        item.TransactionID,
			AmountUnits: int64(math.Round(usdt * 100)),
			TimestampMs: item.BlockTimestamp,
		})
	}
	return out, nil
}
