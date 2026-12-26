package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
)

func signStripePayload(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.%s", ts, string(body))))
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestStripeSubscriptionModeAndRenewalWebhook(t *testing.T) {
	var gotMode, gotInterval, gotSubOrderMeta, gotUnitAmt, gotDiscountCoupon, gotCouponDuration, gotCouponAmtOff string
	mockStripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/coupons":
			gotCouponDuration = r.Form.Get("duration")
			gotCouponAmtOff = r.Form.Get("amount_off")
			_, _ = w.Write([]byte(`{"id":"cpn_once_creator15"}`))
		case "/v1/checkout/sessions":
			gotMode = r.Form.Get("mode")
			gotInterval = r.Form.Get("line_items[0][price_data][recurring][interval]")
			gotSubOrderMeta = r.Form.Get("subscription_data[metadata][order_no]")
			gotUnitAmt = r.Form.Get("line_items[0][price_data][unit_amount]")
			gotDiscountCoupon = r.Form.Get("discounts[0][coupon]")
			_, _ = w.Write([]byte(`{"id":"cs_test_sub_1","url":"https://checkout.stripe.test/c/pay/cs_test_sub_1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockStripe.Close()

	const whSecret = "whsec_test_subscription_secret"
	provider := payment.NewStripeProvider(payment.ChannelRuntime{
		Enabled:    true,
		APIKey:     "sk_test_mock_key",
		Secret:     whSecret,
		APIBaseURL: mockStripe.URL,
	})

	// 1. Verify subscription checkout keeps renewals at full price via duration=once coupon
	checkout, err := provider.CreateCheckout(payment.CheckoutRequest{
		OrderNo:             "SBORIGIN001",
		AmountCents:         5090,
		OriginalAmountCents: 5988,
		DiscountCents:       898,
		CouponCode:          "CREATOR15",
		Currency:            "USD",
		PlanName:            "Annual Plan",
		DurationDays:        365,
		PayMode:             "subscription",
	})
	if err != nil {
		t.Fatalf("CreateCheckout failed: %v", err)
	}
	if gotMode != "subscription" || gotInterval != "year" || gotSubOrderMeta != "SBORIGIN001" {
		t.Fatalf("unexpected Stripe form params: mode=%q interval=%q meta=%q", gotMode, gotInterval, gotSubOrderMeta)
	}
	if gotCouponDuration != "once" || gotCouponAmtOff != "898" || gotUnitAmt != "5988" || gotDiscountCoupon != "cpn_once_creator15" {
		t.Fatalf("expected once coupon on full unit_amount, got dur=%q off=%q unit=%q cpn=%q", gotCouponDuration, gotCouponAmtOff, gotUnitAmt, gotDiscountCoupon)
	}
	if checkout["pay_mode"] != "subscription" || !strings.Contains(fmt.Sprint(checkout["checkout_url"]), "cs_test_sub_1") {
		t.Fatalf("unexpected checkout response: %+v", checkout)
	}

	// 2. Verify initial invoice.paid (subscription_create) is ignored
	ts := time.Now().Unix()
	createEvt := []byte(`{"id":"evt_create_1","type":"invoice.paid","data":{"object":{"id":"in_1","billing_reason":"subscription_create","amount_paid":5988,"parent":{"subscription_details":{"metadata":{"order_no":"SBORIGIN001"}}}}}}`)
	if _, err := provider.VerifyWebhook(map[string]string{"stripe-signature": signStripePayload(whSecret, ts, createEvt)}, createEvt); err == nil {
		t.Fatalf("expected subscription_create invoice event to be ignored")
	}

	// 3. Full server flow: renewal webhook extends subscription, credits L1 commission, and is idempotent
	srv, cfg, _ := newTestServer(t)
	router := srv.Router()

	// Configure Stripe runtime on billing registry
	srv.db.Model(&model.User{}).Where("invite_code = ?", "AGENT001").First(&model.User{})
	var agentUser model.User
	srv.db.Where("invite_code = ?", "AGENT001").First(&agentUser)

	// Register referred buyer
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":       "sub-buyer@example.com",
		"password":    "SubPass123",
		"invite_code": "AGENT001",
		"device_uid":  "sub-dev-01",
		"platform":    "macos",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	var regResp struct {
		User model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)

	// Seed origin order (provisioned annual plan #3)
	now := time.Now().UTC()
	origin := model.Order{
		OrderNo:     "SBORIGIN001",
		UserID:      regResp.User.ID,
		PlanID:      3,
		Channel:     "stripe",
		AmountCents: 5988,
		Currency:    "USD",
		Status:      "provisioned",
		PaidAt:      &now,
	}
	if err := srv.db.Create(&origin).Error; err != nil {
		t.Fatalf("create origin order: %v", err)
	}
	var beforeSub model.Subscription
	srv.db.Where("user_id = ?", regResp.User.ID).First(&beforeSub)

	// Trigger RenewOrder directly twice with same external_tx_id (idempotent check)
	r1, afterSub, err := srv.billing.RenewOrder("SBORIGIN001", "stripe", "evt_renew_cycle_1", 5988, `{"cycle":2}`)
	if err != nil {
		t.Fatalf("RenewOrder #1 failed: %v", err)
	}
	if r1.OrderNo == "SBORIGIN001" || r1.AmountCents != 5988 {
		t.Fatalf("unexpected renewal order: %+v", r1)
	}
	if afterSub.ExpireAt.Sub(beforeSub.ExpireAt) < 364*24*time.Hour {
		t.Fatalf("expected subscription extended by 365 days, before=%v after=%v", beforeSub.ExpireAt, afterSub.ExpireAt)
	}

	// Duplicate webhook delivery must NOT create a second renewal order or second commission
	if _, _, err := srv.billing.RenewOrder("SBORIGIN001", "stripe", "evt_renew_cycle_1", 5988, `{"cycle":2}`); err != nil {
		t.Fatalf("RenewOrder duplicate failed: %v", err)
	}
	var renewOrders int64
	srv.db.Model(&model.Order{}).Where("user_id = ? AND external_ref = ?", regResp.User.ID, "evt_renew_cycle_1").Count(&renewOrders)
	if renewOrders != 1 {
		t.Fatalf("expected exactly 1 renewal order, got %d", renewOrders)
	}
	var commCount int64
	srv.db.Model(&model.CommissionLedger{}).Where("beneficiary_id = ? AND source_user_id = ?", agentUser.ID, regResp.User.ID).Count(&commCount)
	if commCount != 1 {
		t.Fatalf("expected exactly 1 renewal commission ledger, got %d", commCount)
	}

	// Confirm Stripe VerifyWebhook parses nested parent.subscription_details.metadata.order_no for renewals
	cycleEvt := []byte(`{"id":"evt_renew_cycle_2","type":"invoice.paid","data":{"object":{"id":"in_2","billing_reason":"subscription_cycle","amount_paid":5988,"parent":{"subscription_details":{"metadata":{"order_no":"SBORIGIN001"}}}}}}`)
	parsed, err := provider.VerifyWebhook(map[string]string{"stripe-signature": signStripePayload(whSecret, ts, cycleEvt)}, cycleEvt)
	if err != nil {
		t.Fatalf("VerifyWebhook renewal failed: %v", err)
	}
	if parsed.EventType != "renew" || parsed.OrderNo != "SBORIGIN001" || parsed.AmountCents != 5988 || parsed.ExternalTxID != "evt_renew_cycle_2" {
		t.Fatalf("unexpected parsed renewal webhook: %+v", parsed)
	}
	_ = cfg
}
