package api

import (
	"context"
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
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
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
	cycleEvt := []byte(`{"id":"evt_renew_cycle_2","type":"invoice.paid","data":{"object":{"id":"in_2","customer":"cus_test_123","billing_reason":"subscription_cycle","amount_paid":5988,"parent":{"subscription_details":{"metadata":{"order_no":"SBORIGIN001"}}}}}}`)
	parsed, err := provider.VerifyWebhook(map[string]string{"stripe-signature": signStripePayload(whSecret, ts, cycleEvt)}, cycleEvt)
	if err != nil {
		t.Fatalf("VerifyWebhook renewal failed: %v", err)
	}
	if parsed.EventType != "renew" || parsed.OrderNo != "SBORIGIN001" || parsed.AmountCents != 5988 || parsed.ExternalTxID != "evt_renew_cycle_2" || parsed.CustomerID != "cus_test_123" {
		t.Fatalf("unexpected parsed renewal webhook: %+v", parsed)
	}
	_ = cfg
}

func TestStripeBillingPortalAndRenewalReminder(t *testing.T) {
	var gotPortalCustomer, gotPortalReturnURL string
	mockStripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/billing_portal/sessions" {
			gotPortalCustomer = r.Form.Get("customer")
			gotPortalReturnURL = r.Form.Get("return_url")
			_, _ = w.Write([]byte(`{"id":"bps_test_1","url":"https://billing.stripe.test/p/session/bps_test_1"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockStripe.Close()

	srv, _, _ := newTestServer(t)
	router := srv.Router()

	const whSecret = "whsec_test_portal_secret"
	payCfg := service.PaymentConfig{
		SandboxEnabled: false,
		PublicBaseURL:  "https://swiftbird.app",
		Channels: map[string]service.PaymentChannelConfig{
			"stripe": {
				Enabled:    true,
				APIKey:     "sk_test_mock_portal",
				Secret:     whSecret,
				APIBaseURL: mockStripe.URL,
			},
		},
	}
	srv.billing.ApplyPaymentConfig(payCfg)

	// Register buyer
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":      "portal-buyer@example.com",
		"password":   "PortalPass123",
		"device_uid": "portal-dev-01",
		"platform":   "windows",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	var regResp struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)
	headers := map[string]string{"Authorization": "Bearer " + regResp.Token}

	// Before linking Stripe customer, /billing/portal returns 400 and has_billing_portal is false
	meRec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, headers)
	if strings.Contains(meRec.Body.String(), `"has_billing_portal":true`) {
		t.Fatalf("expected has_billing_portal=false before checkout, got %s", meRec.Body.String())
	}
	bpFail := doJSON(t, router, http.MethodPost, "/api/v1/billing/portal", map[string]any{}, headers)
	if bpFail.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without customer id, got %d", bpFail.Code)
	}

	// Create pending order and deliver checkout.session.completed webhook with customer ID
	order := model.Order{
		OrderNo:     "SBPORTAL001",
		UserID:      regResp.User.ID,
		PlanID:      1,
		Channel:     "stripe",
		AmountCents: 999,
		Currency:    "USD",
		Status:      "pending",
	}
	if err := srv.db.Create(&order).Error; err != nil {
		t.Fatalf("create pending order: %v", err)
	}
	ts := time.Now().Unix()
	evt := []byte(`{"id":"evt_cs_portal_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","customer":"cus_portal_999","subscription":"sub_portal_777","client_reference_id":"SBPORTAL001","payment_status":"paid","amount_total":999}}}`)
	whHeaders := map[string]string{"stripe-signature": signStripePayload(whSecret, ts, evt)}
	if _, _, err := srv.billing.ProcessWebhook("stripe", whHeaders, evt); err != nil {
		t.Fatalf("ProcessWebhook failed: %v", err)
	}

	// Now /me reports has_billing_portal=true and /billing/portal returns Stripe session URL
	meRec2 := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, headers)
	if !strings.Contains(meRec2.Body.String(), `"has_billing_portal":true`) {
		t.Fatalf("expected has_billing_portal=true after webhook, got %s", meRec2.Body.String())
	}
	if strings.Contains(meRec2.Body.String(), "cus_portal_999") {
		t.Fatalf("raw stripe_customer_id must not leak in /me JSON: %s", meRec2.Body.String())
	}
	bpOk := doJSON(t, router, http.MethodPost, "/api/v1/billing/portal", map[string]any{
		"return_url": "http://127.0.0.1:3000/account",
	}, headers)
	if bpOk.Code != http.StatusOK {
		t.Fatalf("expected 200 from /billing/portal, got %d %s", bpOk.Code, bpOk.Body.String())
	}
	if gotPortalCustomer != "cus_portal_999" || gotPortalReturnURL != "http://127.0.0.1:3000/account" {
		t.Fatalf("unexpected portal params: customer=%q return=%q", gotPortalCustomer, gotPortalReturnURL)
	}
	if !strings.Contains(bpOk.Body.String(), "bps_test_1") {
		t.Fatalf("expected portal url in response: %s", bpOk.Body.String())
	}

	// Verify SendDueRenewalReminders sends once per expiry cycle
	if _, err := srv.Settings().SaveSMTPConfig(service.SMTPConfig{
		Provider:   "resend",
		Encryption: "api",
		FromEmail:  "no-reply@swiftbird.app",
		Password:   "re_test_key",
	}); err != nil {
		t.Fatalf("save smtp config: %v", err)
	}
	if err := srv.Settings().MarkSMTPVerified(true); err != nil {
		t.Fatalf("mark smtp verified: %v", err)
	}
	var sentTo []string
	var sentSubjects []string
	srv.Mail().SetSender(func(_ context.Context, _ service.SMTPConfig, to, subject, _ string) error {
		sentTo = append(sentTo, to)
		sentSubjects = append(sentSubjects, subject)
		return nil
	})

	// Sync cancel_at_period_end=true via customer.subscription.updated (matched solely by sub_portal_777)
	cancelEvt := []byte(`{"id":"evt_sub_cancel_1","type":"customer.subscription.updated","data":{"object":{"id":"sub_portal_777","customer":"cus_portal_999","cancel_at_period_end":true}}}`)
	cancelHeaders := map[string]string{"stripe-signature": signStripePayload(whSecret, ts, cancelEvt)}
	if _, evType, err := srv.billing.ProcessWebhook("stripe", cancelHeaders, cancelEvt); err != nil || evType != "subscription_status" {
		t.Fatalf("expected subscription_status sync, got type=%q err=%v", evType, err)
	}
	var syncedSub model.Subscription
	srv.db.Where("user_id = ?", regResp.User.ID).First(&syncedSub)
	if !syncedSub.CancelAtPeriodEnd {
		t.Fatalf("expected CancelAtPeriodEnd=true after customer.subscription.updated")
	}

	dueAt := time.Now().UTC().Add(3 * 24 * time.Hour)
	srv.db.Model(&model.Subscription{}).Where("user_id = ?", regResp.User.ID).Updates(map[string]any{
		"status":                    "active",
		"plan_name":                 "Pro Annual",
		"expire_at":                 dueAt,
		"renewal_reminder_sent_for": nil,
	})
	sent1, err := srv.billing.SendDueRenewalReminders(context.Background(), srv.Mail(), "https://swiftbird.app")
	if err != nil || sent1 != 1 {
		t.Fatalf("expected 1 reminder sent, got %d (err=%v)", sent1, err)
	}
	if len(sentTo) != 1 || sentTo[0] != "portal-buyer@example.com" || !strings.Contains(sentSubjects[0], "access ends on") {
		t.Fatalf("expected canceled-renewal wording, got to=%v subj=%v", sentTo, sentSubjects)
	}
	// Second run for same expiry must be deduped
	sent2, err := srv.billing.SendDueRenewalReminders(context.Background(), srv.Mail(), "https://swiftbird.app")
	if err != nil || sent2 != 0 {
		t.Fatalf("expected 0 reminders on duplicate run, got %d (err=%v)", sent2, err)
	}
	// Expiry > 7 days out must not trigger reminder
	srv.db.Model(&model.Subscription{}).Where("user_id = ?", regResp.User.ID).Updates(map[string]any{
		"expire_at": time.Now().UTC().Add(20 * 24 * time.Hour),
	})
	sent3, err := srv.billing.SendDueRenewalReminders(context.Background(), srv.Mail(), "https://swiftbird.app")
	if err != nil || sent3 != 0 {
		t.Fatalf("expected 0 reminders for far-future expiry, got %d (err=%v)", sent3, err)
	}
}
