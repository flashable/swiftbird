package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

func TestOverseasAffiliateRiskControls(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	cfg.AffiliateMinWithdrawalCents = 5000
	cfg.AffiliateHoldDays = 35
	cfg.AffiliateEnableL2 = false
	cfg.InviteRewardDays = 15
	cfg.InviteRewardBoth = true
	router := srv.Router()

	// Admin login
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", rec.Code, rec.Body.String())
	}
	var adminTok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminTok)
	adminAuth := map[string]string{"Authorization": "Bearer " + adminTok.Token}

	// Fetch seeded agent (AGENT001)
	var agentUser model.User
	if err := srv.db.Where("invite_code = ?", "AGENT001").First(&agentUser).Error; err != nil {
		t.Fatalf("load seeded agent: %v", err)
	}
	// Make a parent referrer above AGENT001 to verify L2 is disabled by default
	parentUser := model.User{InviteCode: "PARENT01", Role: "user", Status: "active"}
	if err := srv.db.Create(&parentUser).Error; err != nil {
		t.Fatalf("create parent: %v", err)
	}
	srv.db.Model(&agentUser).Update("referrer_id", parentUser.ID)

	// 1. Admin creates creator-bound promo code CREATOR15 (15% off, bound to AGENT001)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/coupons", map[string]any{
		"code":           "CREATOR15",
		"name":           "Creator 15% Off",
		"discount_type":  "percent",
		"discount_value": 15,
		"min_order_cents": 1000,
		"bound_agent_id": agentUser.ID,
		"valid_days":     90,
	}, adminAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create creator coupon failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Register unreferred buyer & purchase plan #3 (21800) with CREATOR15 => 15% off (18530) + bound to AGENT001
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":      "kol-fan@example.com",
		"password":   "FanPass123",
		"device_uid": "kol-fan-dev-01",
		"platform":   "macos",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fan register failed: %d %s", rec.Code, rec.Body.String())
	}
	var fanAuthResp struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fanAuthResp)
	fanAuth := map[string]string{"Authorization": "Bearer " + fanAuthResp.Token}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/coupons/validate", map[string]any{
		"code":    "CREATOR15",
		"plan_id": 3,
	}, fanAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected creator coupon allowed, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id":     3,
		"channel":     "sandbox",
		"coupon_code": "CREATOR15",
	}, fanAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create creator order failed: %d %s", rec.Code, rec.Body.String())
	}
	var ord1 struct {
		Order model.Order `json:"order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ord1)
	if ord1.Order.AmountCents != 18530 {
		t.Fatalf("expected discounted 18530 cents, got %d", ord1.Order.AmountCents)
	}
	// Verify webhook charge creates L1 frozen commission with >= 34d hold, NO L2 commission
	rec = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     ord1.Order.OrderNo,
		"event_type":   "charge",
		"amount_cents": ord1.Order.AmountCents,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("order1 charge webhook failed: %d %s", rec.Code, rec.Body.String())
	}
	var ledgers []model.CommissionLedger
	srv.db.Where("order_id = ?", ord1.Order.ID).Find(&ledgers)
	if len(ledgers) != 1 || ledgers[0].Level != 1 {
		t.Fatalf("expected single L1 commission only, got %+v", ledgers)
	}
	if time.Until(ledgers[0].UnfreezeAt) < 34*24*time.Hour {
		t.Fatalf("expected >= 35d hold period, got unfreeze_at=%v", ledgers[0].UnfreezeAt)
	}
	expectedComm := int64(18530 * 1800 / 10000) // 3335
	if ledgers[0].AmountCents != expectedComm {
		t.Fatalf("expected L1 commission %d, got %d", expectedComm, ledgers[0].AmountCents)
	}

	// Verify creator cannot use generic WELCOME10 coupon now that they're bound to AGENT001
	rec = doJSON(t, router, http.MethodPost, "/api/v1/coupons/validate", map[string]any{
		"code":    "WELCOME10",
		"plan_id": 1,
	}, fanAuth)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected generic coupon rejected for referred fan, got %d", rec.Code)
	}

	// 3. Settle frozen -> available, then refund order1 => available commission MUST be clawed back!
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/commissions/settle", map[string]any{
		"force_all": true,
	}, adminAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("settle failed: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     ord1.Order.OrderNo,
		"event_type":   "refund",
		"amount_cents": ord1.Order.AmountCents,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("refund webhook failed: %d", rec.Code)
	}
	var updatedLedger model.CommissionLedger
	srv.db.First(&updatedLedger, ledgers[0].ID)
	if updatedLedger.Status != "clawed_back" {
		t.Fatalf("expected available commission clawed_back on refund, got %s", updatedLedger.Status)
	}

	// 4. Late refund after withdrawal => creates negative offset row reducing available balance
	var ord2 model.Order
	ord2 = model.Order{OrderNo: "SBLATE0001", UserID: fanAuthResp.User.ID, PlanID: 3, Channel: "sandbox", AmountCents: 30000, Currency: "USD", Status: "provisioned"}
	srv.db.Create(&ord2)
	srv.db.Create(&model.CommissionLedger{BeneficiaryID: agentUser.ID, SourceUserID: fanAuthResp.User.ID, OrderID: ord2.ID, Level: 1, RateBps: 2000, AmountCents: 6000, Currency: "USD", Status: "withdrawn", UnfreezeAt: time.Now().UTC()})
	srv.db.Create(&model.CommissionLedger{BeneficiaryID: agentUser.ID, SourceUserID: fanAuthResp.User.ID, OrderID: ord2.ID + 99, Level: 1, RateBps: 2000, AmountCents: 8000, Currency: "USD", Status: "available", UnfreezeAt: time.Now().UTC()})
	if err := srv.billing.RefundOrder(ord2.OrderNo, "chargeback"); err != nil {
		t.Fatalf("late refund failed: %v", err)
	}
	ov, err := srv.affiliate.GetAgentOverview(agentUser.ID)
	if err != nil {
		t.Fatalf("agent overview failed: %v", err)
	}
	if ov.AvailableCents != 2000 { // 8000 - 6000 offset
		t.Fatalf("expected net available 2000 after late chargeback offset, got %d", ov.AvailableCents)
	}
	if ov.ClawedBackCents != expectedComm+6000 {
		t.Fatalf("expected clawed_back %d, got %d", expectedComm+6000, ov.ClawedBackCents)
	}
	if ov.MinWithdrawalCents != 5000 || ov.HoldDays != 35 {
		t.Fatalf("unexpected overview config: min=%d hold=%d", ov.MinWithdrawalCents, ov.HoldDays)
	}

	// 5. Enforce $50 minimum withdrawal threshold
	if _, err := srv.affiliate.RequestWithdrawal(agentUser.ID, 2000, "paypal", "agent@example.com"); err == nil {
		t.Fatalf("expected withdrawal below $50 threshold to be rejected")
	}

	// 6. Anti-self-referral guard: shared non-loopback IP blocks commission
	srv.db.Create(&model.UserDevice{UserID: agentUser.ID, DeviceUID: "agent-ip-dev", Platform: "windows", LastIP: "203.0.113.42", LastActiveAt: time.Now().UTC()})
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":       "self-ref@example.com",
		"password":    "SelfRef123",
		"invite_code": "AGENT001",
		"device_uid":  "self-ref-dev-01",
		"platform":    "windows",
	}, nil)
	var selfResp struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &selfResp)
	srv.db.Model(&model.UserDevice{}).Where("user_id = ?", selfResp.User.ID).Update("last_ip", "203.0.113.42")
	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id": 1,
		"channel": "sandbox",
	}, map[string]string{"Authorization": "Bearer " + selfResp.Token})
	var selfOrd struct {
		Order model.Order `json:"order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &selfOrd)
	_ = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     selfOrd.Order.OrderNo,
		"event_type":   "charge",
		"amount_cents": selfOrd.Order.AmountCents,
	}, nil)
	var selfLedgers int64
	srv.db.Model(&model.CommissionLedger{}).Where("order_id = ?", selfOrd.Order.ID).Count(&selfLedgers)
	if selfLedgers != 0 {
		t.Fatalf("expected 0 commissions for same-IP self-referral, got %d", selfLedgers)
	}
}
