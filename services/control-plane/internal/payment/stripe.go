package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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

// StripeProvider implements official Stripe Checkout Sessions API + Stripe-Signature (t=...,v1=...) verification.
type StripeProvider struct {
	cfg ChannelRuntime
}

func NewStripeProvider(cfg ChannelRuntime) *StripeProvider {
	return &StripeProvider{cfg: cfg}
}

func (p *StripeProvider) Channel() string          { return "stripe" }
func (p *StripeProvider) DisplayName() string      { return "Stripe / 国际卡" }
func (p *StripeProvider) SupportedModes() []string { return []string{"web", "subscription"} }

func (p *StripeProvider) IsConfigured() bool {
	return strings.TrimSpace(p.cfg.APIKey) != "" && strings.TrimSpace(p.cfg.Secret) != ""
}

func (p *StripeProvider) apiBase() string {
	if strings.TrimSpace(p.cfg.APIBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(p.cfg.APIBaseURL), "/")
	}
	return "https://api.stripe.com"
}

func (p *StripeProvider) CreateCheckout(req CheckoutRequest) (map[string]any, error) {
	if !p.IsConfigured() {
		return nil, errors.New("Stripe 未配置完整（需 Secret Key 与 Webhook Signing Secret）")
	}
	successURL := strings.TrimSpace(req.ReturnURL)
	if successURL == "" {
		successURL = strings.TrimSpace(p.cfg.ReturnURL)
	}
	if successURL == "" {
		successURL = "https://example.com/checkout?status=success&order=" + url.QueryEscape(req.OrderNo)
	}
	cancelURL := strings.TrimSpace(req.CancelURL)
	if cancelURL == "" {
		cancelURL = strings.TrimSpace(p.cfg.CancelURL)
	}
	if cancelURL == "" {
		cancelURL = "https://example.com/checkout?status=cancel&order=" + url.QueryEscape(req.OrderNo)
	}
	cur := strings.ToLower(strings.TrimSpace(req.Currency))
	if cur == "" {
		cur = "usd"
	}
	planName := strings.TrimSpace(req.PlanName)
	if planName == "" {
		planName = "SwiftBird Subscription"
	}

	payMode := strings.ToLower(strings.TrimSpace(req.PayMode))
	isSubscription := payMode == "subscription" && req.DurationDays > 0
	unitAmount := req.AmountCents

	form := url.Values{}
	if isSubscription {
		form.Set("mode", "subscription")
		form.Set("subscription_data[metadata][order_no]", req.OrderNo)
		interval, count := stripeRecurringInterval(req.DurationDays)
		form.Set("line_items[0][price_data][recurring][interval]", interval)
		if count > 1 {
			form.Set("line_items[0][price_data][recurring][interval_count]", strconv.Itoa(count))
		}
		// Keep renewals at full price by attaching a duration=once Stripe Coupon for first-cycle promo codes.
		if req.DiscountCents > 0 && req.OriginalAmountCents > req.AmountCents {
			couponID, err := p.createOnceCoupon(req.DiscountCents, cur, req.CouponCode)
			if err != nil {
				return nil, err
			}
			unitAmount = req.OriginalAmountCents
			form.Set("discounts[0][coupon]", couponID)
		}
	} else {
		form.Set("mode", "payment")
		form.Set("payment_intent_data[metadata][order_no]", req.OrderNo)
	}
	form.Set("client_reference_id", req.OrderNo)
	form.Set("metadata[order_no]", req.OrderNo)
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", cur)
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(unitAmount, 10))
	form.Set("line_items[0][price_data][product_data][name]", planName)

	httpReq, err := http.NewRequest(http.MethodPost, p.apiBase()+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.SetBasicAuth(strings.TrimSpace(p.cfg.APIKey), "")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := sharedHTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("请求 Stripe API 失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var se struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &se)
		if se.Error.Message != "" {
			return nil, fmt.Errorf("Stripe 下单失败: %s", se.Error.Message)
		}
		return nil, fmt.Errorf("Stripe 下单失败 (HTTP %d)", resp.StatusCode)
	}

	var parsed struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.URL == "" {
		return nil, errors.New("Stripe 未返回 Checkout URL")
	}
	respMode := "web"
	if isSubscription {
		respMode = "subscription"
	}
	return map[string]any{
		"channel":      "stripe",
		"pay_mode":     respMode,
		"order_no":     req.OrderNo,
		"amount_cents": req.AmountCents,
		"currency":     cur,
		"session_id":   parsed.ID,
		"checkout_url": parsed.URL,
		"pay_url":      parsed.URL,
	}, nil
}

func stripeRecurringInterval(durationDays int) (string, int) {
	switch {
	case durationDays >= 350:
		return "year", 1
	case durationDays >= 175 && durationDays <= 190:
		return "month", 6
	case durationDays >= 85 && durationDays <= 100:
		return "month", 3
	case durationDays >= 28 && durationDays <= 35:
		return "month", 1
	default:
		if durationDays < 1 {
			return "month", 1
		}
		return "day", durationDays
	}
}

func (p *StripeProvider) createOnceCoupon(amountOff int64, currency, code string) (string, error) {
	form := url.Values{}
	form.Set("duration", "once")
	form.Set("amount_off", strconv.FormatInt(amountOff, 10))
	form.Set("currency", currency)
	label := strings.TrimSpace(code)
	if label == "" {
		label = "PROMO"
	}
	form.Set("name", "First-cycle promo "+label)

	httpReq, err := http.NewRequest(http.MethodPost, p.apiBase()+"/v1/coupons", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	httpReq.SetBasicAuth(strings.TrimSpace(p.cfg.APIKey), "")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := sharedHTTPClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("创建 Stripe 一次性优惠券失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var se struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &se)
		if se.Error.Message != "" {
			return "", fmt.Errorf("Stripe 优惠券创建失败: %s", se.Error.Message)
		}
		return "", fmt.Errorf("Stripe 优惠券创建失败 (HTTP %d)", resp.StatusCode)
	}
	var parsed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.ID == "" {
		return "", errors.New("Stripe 未返回 Coupon ID")
	}
	return parsed.ID, nil
}

func (p *StripeProvider) VerifyWebhook(headers map[string]string, body []byte) (*WebhookResult, error) {
	secret := strings.TrimSpace(p.cfg.Secret)
	if secret == "" {
		return nil, errors.New("Stripe Webhook Secret 未配置，拒绝回调")
	}
	sigHeader := strings.TrimSpace(headers["stripe-signature"])
	if sigHeader == "" {
		return nil, errors.New("缺少 Stripe-Signature 请求头")
	}
	var tsStr string
	var v1Sigs []string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			tsStr = kv[1]
		case "v1":
			v1Sigs = append(v1Sigs, kv[1])
		}
	}
	if tsStr == "" || len(v1Sigs) == 0 {
		return nil, errors.New("Stripe-Signature 格式无效（需包含 t 与 v1）")
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil, errors.New("Stripe 签名时间戳无效")
	}
	if math.Abs(float64(time.Now().Unix()-ts)) > 300 {
		return nil, errors.New("Stripe 回调时间戳超过 5 分钟容差")
	}

	signedPayload := tsStr + "." + string(body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	expected := hex.EncodeToString(mac.Sum(nil))
	matched := false
	for _, cand := range v1Sigs {
		if hmac.Equal([]byte(strings.ToLower(cand)), []byte(expected)) {
			matched = true
			break
		}
	}
	if !matched {
		return nil, errors.New("Stripe Webhook HMAC-SHA256 验签失败")
	}

	var evt struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID                  string            `json:"id"`
				Customer            string            `json:"customer"`
				Subscription        string            `json:"subscription"`
				CancelAtPeriodEnd   bool              `json:"cancel_at_period_end"`
				ClientReferenceID   string            `json:"client_reference_id"`
				PaymentStatus       string            `json:"payment_status"`
				BillingReason       string            `json:"billing_reason"`
				AmountTotal         int64             `json:"amount_total"`
				AmountPaid          int64             `json:"amount_paid"`
				AmountRefunded      int64             `json:"amount_refunded"`
				Amount              int64             `json:"amount"`
				Metadata            map[string]string `json:"metadata"`
				SubscriptionDetails struct {
					Metadata map[string]string `json:"metadata"`
				} `json:"subscription_details"`
				Parent struct {
					SubscriptionDetails struct {
						Subscription string            `json:"subscription"`
						Metadata     map[string]string `json:"metadata"`
					} `json:"subscription_details"`
				} `json:"parent"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return nil, errors.New("Stripe 回调 JSON 解析失败")
	}
	obj := evt.Data.Object
	orderNo := strings.TrimSpace(obj.ClientReferenceID)
	if orderNo == "" {
		orderNo = strings.TrimSpace(obj.Metadata["order_no"])
	}
	if orderNo == "" {
		orderNo = strings.TrimSpace(obj.SubscriptionDetails.Metadata["order_no"])
	}
	if orderNo == "" {
		orderNo = strings.TrimSpace(obj.Parent.SubscriptionDetails.Metadata["order_no"])
	}
	isSubLifecycle := evt.Type == "customer.subscription.updated" || evt.Type == "customer.subscription.deleted"
	subID := strings.TrimSpace(obj.Subscription)
	if subID == "" {
		subID = strings.TrimSpace(obj.Parent.SubscriptionDetails.Subscription)
	}
	if subID == "" && isSubLifecycle {
		subID = strings.TrimSpace(obj.ID)
	}
	if orderNo == "" && !(isSubLifecycle && subID != "") {
		return nil, errors.New("Stripe 事件缺少 order_no")
	}

	ev := "charge"
	hasCancelFlag := false
	cancelAtPeriodEnd := false
	amt := obj.AmountTotal
	if amt == 0 {
		amt = obj.AmountPaid
	}
	if amt == 0 {
		amt = obj.Amount
	}
	switch {
	case strings.Contains(evt.Type, "refund") || strings.Contains(evt.Type, "dispute"):
		ev = "refund"
		if obj.AmountRefunded > 0 {
			amt = obj.AmountRefunded
		}
	case evt.Type == "customer.subscription.updated":
		ev = "subscription_status"
		hasCancelFlag = true
		cancelAtPeriodEnd = obj.CancelAtPeriodEnd
	case evt.Type == "customer.subscription.deleted":
		ev = "subscription_status"
		hasCancelFlag = true
		cancelAtPeriodEnd = true
	case evt.Type == "invoice.paid" || evt.Type == "invoice.payment_succeeded":
		// Initial subscription invoice is already fulfilled via checkout.session.completed.
		if strings.EqualFold(obj.BillingReason, "subscription_create") {
			return nil, fmt.Errorf("忽略首期订阅发票事件: %s", evt.Type)
		}
		ev = "renew"
		if obj.AmountPaid > 0 {
			amt = obj.AmountPaid
		}
	case evt.Type == "checkout.session.completed" || evt.Type == "checkout.session.async_payment_succeeded":
		if obj.PaymentStatus != "" && obj.PaymentStatus != "paid" && evt.Type == "checkout.session.completed" {
			return nil, fmt.Errorf("忽略未支付完成的会话状态: %s", obj.PaymentStatus)
		}
	case evt.Type == "payment_intent.succeeded":
		ev = "charge"
	default:
		return nil, fmt.Errorf("忽略非支付结果事件: %s", evt.Type)
	}

	txID := evt.ID
	if txID == "" {
		txID = "STRIPE-" + orderNo
	}
	return &WebhookResult{
		OrderNo:           orderNo,
		ExternalTxID:      txID,
		CustomerID:        strings.TrimSpace(obj.Customer),
		SubscriptionID:    subID,
		HasCancelFlag:     hasCancelFlag,
		CancelAtPeriodEnd: cancelAtPeriodEnd,
		EventType:         ev,
		AmountCents:       amt,
		RawPayload:        string(body),
	}, nil
}

// CreateBillingPortalSession creates a Stripe Customer Portal URL for self-service subscription management.
func (p *StripeProvider) CreateBillingPortalSession(customerID, returnURL string) (string, error) {
	if !p.IsConfigured() {
		return "", errors.New("Stripe billing portal is not configured")
	}
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return "", errors.New("missing stripe customer id")
	}
	form := url.Values{}
	form.Set("customer", customerID)
	if strings.TrimSpace(returnURL) != "" {
		form.Set("return_url", strings.TrimSpace(returnURL))
	}

	httpReq, err := http.NewRequest(http.MethodPost, p.apiBase()+"/v1/billing_portal/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	httpReq.SetBasicAuth(strings.TrimSpace(p.cfg.APIKey), "")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := sharedHTTPClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("request Stripe billing portal failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var se struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &se)
		if se.Error.Message != "" {
			return "", fmt.Errorf("Stripe billing portal failed: %s", se.Error.Message)
		}
		return "", fmt.Errorf("Stripe billing portal failed (HTTP %d)", resp.StatusCode)
	}
	var parsed struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.URL == "" {
		return "", errors.New("Stripe did not return a billing portal URL")
	}
	return parsed.URL, nil
}

func (p *StripeProvider) WebhookSuccessResponse() (int, string, []byte) { return defaultJSONSuccess() }
func (p *StripeProvider) WebhookFailureResponse(err error) (int, string, []byte) {
	return defaultJSONFailure(err)
}
