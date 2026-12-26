package api

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/crypto"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func newTestServer(t *testing.T) (*Server, *config.Config, *crypto.Signer) {
	t.Helper()
	cfg := &config.Config{
		AppEnv:                "test",
		DBDriver:              "sqlite",
		SQLitePath:            filepath.Join(t.TempDir(), "test.db"),
		JWTSecret:             "test-secret-0123456789abcdef0123456789",
		NodeAgentSharedSecret: "test-agent-secret-0123456789",
		SeedAdminEmail:        "admin@test.local",
		SeedAdminPassword:     "Admin@123456",
		GuestTrialHours:             24,
		GuestTrialTrafficGB:         5,
		GuestTrialMaxDevices:        2,
		AffiliateHoldDays:           35,
		AffiliateEnableL2:           false,
		AffiliateMinWithdrawalCents: 1000,
		InviteRewardDays:            15,
		InviteRewardBoth:            true,
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	state := store.NewMemoryStateStore()
	signer, err := crypto.NewSigner("")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	payReg := payment.NewRegistry(map[string]string{
		"stripe":      "",
		"apple_iap":   "",
		"google_play": "",
	}, true)
	authSvc := service.NewAuthService(db, cfg)
	billingSvc := service.NewBillingService(db, payReg)
	billingSvc.SetConfig(cfg)
	affiliateSvc := service.NewAffiliateService(db)
	affiliateSvc.SetConfig(cfg)
	connectSvc := service.NewConnectService(db, state, signer)
	pollerSvc := service.NewPoolPoller(db)
	return NewServer(cfg, db, state, signer, authSvc, billingSvc, affiliateSvc, connectSvc, pollerSvc), cfg, signer
}

func doJSON(t *testing.T, handler http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndCommercialFlow(t *testing.T) {
	srv, cfg, signer := newTestServer(t)
	router := srv.Router()

	// 1. Guest auto-auth with trial subscription (max_devices = 2)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/guest", map[string]any{
		"device_uid":  "win-dev-0001",
		"platform":    "windows",
		"device_name": "ThinkPad-X1",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest auth failed: %d %s", rec.Code, rec.Body.String())
	}
	var guestResp struct {
		Token string     `json:"token"`
		IsNew bool       `json:"is_new"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &guestResp)
	if !guestResp.IsNew || guestResp.Token == "" || guestResp.User.Subscription == nil {
		t.Fatalf("unexpected guest resp: %+v", guestResp)
	}
	userAuth := map[string]string{"Authorization": "Bearer " + guestResp.Token}

	// 2. Bind email + password
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/bind-email", map[string]any{
		"email":    "alice@example.com",
		"password": "Password123!",
	}, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("bind email failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Acquire encrypted sing-box config for device 1 and decrypt in memory
	priv1, _ := ecdh.X25519().GenerateKey(rand.Reader)
	pub1B64 := base64.StdEncoding.EncodeToString(priv1.PublicKey().Bytes())
	rec = doJSON(t, router, http.MethodPost, "/api/v1/connect/acquire", map[string]any{
		"node_uid":             "auto",
		"scene_tag":            "smart",
		"routing_mode":         "smart",
		"proxy_mode":           "system_proxy",
		"device_uid":           "win-dev-0001",
		"device_name":          "ThinkPad-X1",
		"platform":             "windows",
		"client_ephemeral_pub": pub1B64,
	}, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("acquire dev1 failed: %d %s", rec.Code, rec.Body.String())
	}
	var acq1 service.AcquireResult
	_ = json.Unmarshal(rec.Body.Bytes(), &acq1)
	decrypted, err := crypto.Open(acq1.Envelope, priv1, signer.PublicKeyBase64())
	if err != nil {
		t.Fatalf("decrypt sing-box envelope failed: %v", err)
	}
	var sbCfg map[string]any
	if err := json.Unmarshal(decrypted, &sbCfg); err != nil {
		t.Fatalf("invalid decrypted sing-box JSON: %v", err)
	}
	if _, ok := sbCfg["outbounds"]; !ok {
		t.Fatalf("decrypted sing-box config missing outbounds")
	}

	// 4. Device 2 connects (reaches limit 2), Device 3 auto-evicts oldest device (Device 1)
	priv2, _ := ecdh.X25519().GenerateKey(rand.Reader)
	pub2B64 := base64.StdEncoding.EncodeToString(priv2.PublicKey().Bytes())
	rec = doJSON(t, router, http.MethodPost, "/api/v1/connect/acquire", map[string]any{
		"node_uid":             "auto",
		"device_uid":           "ios-dev-0002",
		"device_name":          "iPhone-16",
		"platform":             "ios",
		"client_ephemeral_pub": pub2B64,
	}, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("acquire dev2 failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/connect/acquire", map[string]any{
		"node_uid":             "auto",
		"device_uid":           "hm-dev-0003",
		"device_name":          "Mate-70",
		"platform":             "harmony",
		"client_ephemeral_pub": pub2B64,
	}, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 3rd device to auto-evict oldest device, got %d %s", rec.Code, rec.Body.String())
	}
	// Device 1's JWT must now be rejected with 401 SESSION_KICKED
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, userAuth)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected kicked dev1 JWT to return 401, got %d %s", rec.Code, rec.Body.String())
	}

	// Re-login Device 1 (auto-evicts Device 2 by login time) so subsequent steps have an active token
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/guest", map[string]any{
		"device_uid":  "win-dev-0001",
		"platform":    "windows",
		"device_name": "ThinkPad-X1",
		"app_version": "1.0.0",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-login dev1 failed: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &guestResp)
	userAuth = map[string]string{"Authorization": "Bearer " + guestResp.Token}

	// 6. Node agent heartbeat sees active creds & queued kick, and reports traffic delta
	agentHeaders := map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/heartbeat", map[string]any{
		"node_uid":     acq1.Node.NodeUID,
		"load_percent": 22,
		"online_users": 2,
		"health_score": 97,
	}, agentHeaders)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent heartbeat failed: %d %s", rec.Code, rec.Body.String())
	}
	var hbResp struct {
		ActiveCredentials []store.EphemeralCredential `json:"active_credentials"`
		KickSessionIDs    []string                    `json:"kick_session_ids"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &hbResp)
	if len(hbResp.ActiveCredentials) < 2 || len(hbResp.KickSessionIDs) != 1 {
		t.Fatalf("unexpected agent heartbeat payload: creds=%d kicks=%d", len(hbResp.ActiveCredentials), len(hbResp.KickSessionIDs))
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/traffic", map[string]any{
		"node_uid": acq1.Node.NodeUID,
		"records": []map[string]any{
			{"user_id": guestResp.User.ID, "upload_bytes": 1024, "download_bytes": 4096},
		},
	}, agentHeaders)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent traffic report failed: %d", rec.Code)
	}

	// 7. Redeem seed code & sandbox order payment + refund
	rec = doJSON(t, router, http.MethodPost, "/api/v1/redeem", map[string]any{
		"code": "SB-DEMO-PRO30-0001",
	}, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("redeem failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id": 1,
		"channel": "sandbox",
	}, userAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create order failed: %d %s", rec.Code, rec.Body.String())
	}
	var ordResp struct {
		Order model.Order `json:"order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ordResp)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders/"+ordResp.Order.OrderNo+"/sandbox-pay", nil, userAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("sandbox pay failed: %d %s", rec.Code, rec.Body.String())
	}

	// 8. Admin login & dashboard verification
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", rec.Code, rec.Body.String())
	}
	var adminLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminLogin)
	rec = doJSON(t, router, http.MethodGet, "/api/v1/admin/dashboard", nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.Token,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("admin dashboard failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPhase2CommercialPaymentAffiliateAndOpsFlow(t *testing.T) {
	srv, cfg, signer := newTestServer(t)
	router := srv.Router()

	// 1. Verify signed failover manifest & Prometheus metrics
	rec := doJSON(t, router, http.MethodGet, "/api/v1/failover-manifest", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("failover-manifest failed: %d", rec.Code)
	}
	var mf struct {
		ManifestRaw   string `json:"manifest_raw"`
		Signature     string `json:"signature"`
		SigningPubKey string `json:"signing_pub_key"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &mf)
	if !crypto.VerifyBytes(signer.PublicKeyBase64(), []byte(mf.ManifestRaw), mf.Signature) {
		t.Fatalf("failover manifest signature verification failed")
	}

	rec = doJSON(t, router, http.MethodGet, "/metrics", nil, nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("swiftbird_online_nodes")) {
		t.Fatalf("metrics endpoint failed: %d", rec.Code)
	}

	// 2. Register buyer referred by seeded channel agent AGENT001
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":       "buyer@example.com",
		"password":    "BuyerPass123",
		"invite_code": "AGENT001",
		"device_uid":  "buyer-win-01",
		"platform":    "windows",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("buyer register failed: %d %s", rec.Code, rec.Body.String())
	}
	var buyerAuthResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &buyerAuthResp)
	buyerAuth := map[string]string{"Authorization": "Bearer " + buyerAuthResp.Token}

	// 3. Validate coupon WELCOME10 (10% off plan #3 yearly 21800 -> 19620) as unauthenticated user,
	//    and confirm referred buyer cannot stack coupon with AGENT001 referral commission.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/coupons/validate", map[string]any{
		"code":    "WELCOME10",
		"plan_id": 3,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("coupon validate failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/coupons/validate", map[string]any{
		"code":    "WELCOME10",
		"plan_id": 3,
	}, buyerAuth)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected coupon+referrer stacking reject on validate, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Create sandbox order WITHOUT coupon for referred buyer (stacking must be rejected)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id":     3,
		"channel":     "sandbox",
		"coupon_code": "WELCOME10",
	}, buyerAuth)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected coupon+referrer stacking reject on order, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id": 3,
		"channel": "sandbox",
	}, buyerAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sandbox order failed: %d %s", rec.Code, rec.Body.String())
	}
	var o1 struct {
		Order model.Order `json:"order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &o1)
	if o1.Order.AmountCents != 21800 || o1.Order.DiscountCents != 0 {
		t.Fatalf("expected full price order for referred buyer, got order: %+v", o1.Order)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     o1.Order.OrderNo,
		"event_type":   "charge",
		"amount_cents": o1.Order.AmountCents,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("sandbox charge webhook failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Create second sandbox order, pay then REFUND via webhook => must claw back frozen commission
	rec = doJSON(t, router, http.MethodPost, "/api/v1/orders", map[string]any{
		"plan_id": 1,
		"channel": "sandbox",
	}, buyerAuth)
	var o2 struct {
		Order model.Order `json:"order"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &o2)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     o2.Order.OrderNo,
		"event_type":   "charge",
		"amount_cents": o2.Order.AmountCents,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("sandbox order2 charge webhook failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/webhooks/sandbox", map[string]any{
		"order_no":     o2.Order.OrderNo,
		"event_type":   "refund",
		"amount_cents": o2.Order.AmountCents,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("sandbox order2 refund webhook failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Admin force-settles remaining frozen commissions (order 1: 18% of 21800 = 3924 cents; refunded order 2: 18% of 2800 = 504 cents)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	var adminTok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminTok)
	adminAuth := map[string]string{"Authorization": "Bearer " + adminTok.Token}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/commissions/settle", map[string]any{
		"force_all": true,
	}, adminAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("settle commissions failed: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Seeded channel agent logs in, inspects overview & submits withdrawal, admin marks paid
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    "agent@swiftbird.local",
		"password": "Agent@123456",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent login failed: %d %s", rec.Code, rec.Body.String())
	}
	var agentTok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &agentTok)
	agentAuth := map[string]string{"Authorization": "Bearer " + agentTok.Token}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/agent-portal/overview", nil, agentAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent overview failed: %d %s", rec.Code, rec.Body.String())
	}
	var ov service.AgentOverview
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.AvailableCents != 3924 || ov.ClawedBackCents != 504 {
		t.Fatalf("unexpected agent balances: available=%d clawed_back=%d", ov.AvailableCents, ov.ClawedBackCents)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent-portal/withdrawals", map[string]any{
		"amount_cents":   2000,
		"payout_method":  "usdt_trc20",
		"payout_account": "T9yD14Nj9j7xAB4dbGeiX9h8unkKHxuWwb",
	}, agentAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("agent withdrawal request failed: %d %s", rec.Code, rec.Body.String())
	}
	var wrResp struct {
		Withdrawal model.WithdrawalRequest `json:"withdrawal"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wrResp)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/withdrawals/1/review", map[string]any{
		"decision": "paid",
		"note":     "tx_confirmed",
	}, adminAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin review withdrawal failed: %d %s", rec.Code, rec.Body.String())
	}

	// 8. Ticket creation + admin reply + latest releases check
	rec = doJSON(t, router, http.MethodPost, "/api/v1/tickets", map[string]any{
		"subject":  "节点测速咨询",
		"category": "connection",
		"message":  "请问 SG-01 是否支持流媒体？",
	}, buyerAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create ticket failed: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/tickets/1/replies", map[string]any{
		"message": "SG-01 与 JP-01 均已支持 4K 解锁。",
		"status":  "answered",
	}, adminAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin reply ticket failed: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/releases/latest", nil, nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("harmony")) {
		t.Fatalf("latest releases failed: %d %s", rec.Code, rec.Body.String())
	}

	// 9. Verify node traffic cap auto-throttle (prevents cloud provider overage bills)
	rec = doJSON(t, router, http.MethodPatch, "/api/v1/admin/nodes/1", map[string]any{
		"monthly_traffic_cap_bytes": 10000,
		"reset_monthly_traffic":     true,
		"auto_throttle_pct":         90,
	}, adminAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("update node cap failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/traffic", map[string]any{
		"node_uid": "node-local-dev-01",
		"records":  []map[string]any{{"user_id": 1, "upload_bytes": 5000, "download_bytes": 5500}},
	}, map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret})
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"node_throttled":true`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"maintenance"`)) {
		t.Fatalf("expected node auto-throttle at 100%% cap, got: %d %s", rec.Code, rec.Body.String())
	}

	// 10. Verify game-low-latency group, VPS Offer sourcing pool (route_type + ip_change_cost_note + AWS Free Plan) -> one-click provision -> poller
	rec = doJSON(t, router, http.MethodGet, "/api/v1/admin/node-groups", nil, adminAuth)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("game-low-latency")) {
		t.Fatalf("expected seeded game-low-latency node group, got: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/admin/vps-offers", nil, adminAuth)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("cn2_gia")) || !bytes.Contains(rec.Body.Bytes(), []byte("Free Plan")) {
		t.Fatalf("list vps offers missing route_type or AWS Free Plan note: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/vps-offers/1/provision-node", map[string]any{
		"host":          "203.0.113.10",
		"name":          "甲骨文东京免费机",
		"expire_days":   30,
		"udp_full_cone": true,
	}, adminAuth)
	if rec.Code != http.StatusCreated || !bytes.Contains(rec.Body.Bytes(), []byte("node-install.sh")) || !bytes.Contains(rec.Body.Bytes(), []byte(`"udp_full_cone":true`)) {
		t.Fatalf("provision node from offer failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/poller/run", map[string]any{
		"include_offers": false,
	}, adminAuth)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("polled_nodes")) {
		t.Fatalf("poller run failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestVpsPollerModesAndSinglePoll(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	router := srv.Router()

	// Admin login
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", rec.Code)
	}
	var adminLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminLogin)
	adminAuth := map[string]string{"Authorization": "Bearer " + adminLogin.Token}

	// Mock local WHMCS / RSS / JSON upstream servers
	mockMux := http.NewServeMux()
	mockMux.HandleFunc("/whmcs-oos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Slice 1024</h1><div class="alert">Out of Stock</div></body></html>`))
	})
	mockMux.HandleFunc("/whmcs-in", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>RackNerd Promo</h1><button>Order Now</button></body></html>`))
	})
	mockMux.HandleFunc("/rss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Deals</title><item><title>RackNerd $10.98/yr LA 2TB KVM Deal</title></item></channel></rss>`))
	})
	mockMux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stock_status":"available","monthly_cost_cents":990,"latest_title":"Tokyo 2TB Restocked","message":"API 实时有货"}`))
	})
	mockSrv := httptest.NewServer(mockMux)
	defer mockSrv.Close()

	createAndPoll := func(payload map[string]any) model.VpsOffer {
		cRec := doJSON(t, router, http.MethodPost, "/api/v1/admin/vps-offers", payload, adminAuth)
		if cRec.Code != http.StatusCreated {
			t.Fatalf("create offer failed: %d %s", cRec.Code, cRec.Body.String())
		}
		var created struct {
			Offer model.VpsOffer `json:"offer"`
		}
		_ = json.Unmarshal(cRec.Body.Bytes(), &created)

		pRec := doJSON(t, router, http.MethodPost, "/api/v1/admin/vps-offers/"+strconv.FormatUint(uint64(created.Offer.ID), 10)+"/poll", nil, adminAuth)
		if pRec.Code != http.StatusOK {
			t.Fatalf("single poll failed: %d %s", pRec.Code, pRec.Body.String())
		}
		var polled struct {
			Offer model.VpsOffer `json:"offer"`
		}
		_ = json.Unmarshal(pRec.Body.Bytes(), &polled)
		return polled.Offer
	}

	// 1. WHMCS out-of-stock
	oos := createAndPoll(map[string]any{
		"provider":   "MockBuyVM",
		"plan_title": "OOS Test",
		"poll_mode":  "whmcs_stock",
		"poll_url":   mockSrv.URL + "/whmcs-oos",
	})
	if oos.StockStatus != "out_of_stock" {
		t.Fatalf("expected out_of_stock, got %s (%s)", oos.StockStatus, oos.LastPollMessage)
	}

	// 2. WHMCS in-stock
	in := createAndPoll(map[string]any{
		"provider":   "MockRackNerd",
		"plan_title": "InStock Test",
		"poll_mode":  "whmcs_stock",
		"poll_url":   mockSrv.URL + "/whmcs-in",
	})
	if in.StockStatus != "available" {
		t.Fatalf("expected available, got %s (%s)", in.StockStatus, in.LastPollMessage)
	}

	// 3. RSS promo feed
	rss := createAndPoll(map[string]any{
		"provider":   "MockLEB",
		"plan_title": "RSS Feed Test",
		"poll_mode":  "rss_feed",
		"poll_url":   mockSrv.URL + "/rss",
	})
	if rss.StockStatus != "available" || rss.LastFeedTitle != "RackNerd $10.98/yr LA 2TB KVM Deal" {
		t.Fatalf("expected RSS headline parsed, got status=%s title=%q msg=%q", rss.StockStatus, rss.LastFeedTitle, rss.LastPollMessage)
	}

	// 4. JSON inventory feed
	js := createAndPoll(map[string]any{
		"provider":   "MockJSON",
		"plan_title": "JSON Feed Test",
		"poll_mode":  "json_feed",
		"poll_url":   mockSrv.URL + "/json",
	})
	if js.StockStatus != "available" || js.MonthlyCostCents != 990 || js.LastFeedTitle != "Tokyo 2TB Restocked" {
		t.Fatalf("expected JSON feed synced, got %+v", js)
	}
}

func TestReleaseUploadUpdateAndDownloadFlow(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	router := srv.Router()

	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", rec.Code)
	}
	var adminLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminLogin)
	adminAuth := map[string]string{"Authorization": "Bearer " + adminLogin.Token}

	// 1. Upload an installer package via multipart form
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "SwiftBird-Test-1.2.0.apk")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = fw.Write([]byte("PK-TEST-APK-BINARY-PAYLOAD"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/releases/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+adminLogin.Token)
	upRec := httptest.NewRecorder()
	router.ServeHTTP(upRec, req)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload release failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		FileName      string `json:"file_name"`
		FileSizeBytes int64  `json:"file_size_bytes"`
		SHA256        string `json:"sha256"`
		DownloadURL   string `json:"download_url"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &upResp)
	if upResp.FileName != "SwiftBird-Test-1.2.0.apk" || upResp.FileSizeBytes == 0 || len(upResp.SHA256) != 64 {
		t.Fatalf("unexpected upload response: %+v", upResp)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join("data", "releases", upResp.FileName)) })

	// 2. Create release pointing to uploaded file, then verify public /downloads/ & /releases/latest
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/releases", map[string]any{
		"platform":        "android",
		"version":         "1.2.0",
		"version_code":    120,
		"arch":            "arm64-v8a",
		"min_os_version":  "Android 7.0+",
		"file_name":       upResp.FileName,
		"file_size_bytes": upResp.FileSizeBytes,
		"download_url":    upResp.DownloadURL,
		"sha256":          upResp.SHA256,
		"changelog":       "测试上传包同步官网",
		"published":       true,
	}, adminAuth)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create release failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Release model.AppRelease `json:"release"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// 2b. Verify /api/v1/releases/latest returns ONLY the single latest version (1.2.0) for android
	latestRec := doJSON(t, router, http.MethodGet, "/api/v1/releases/latest", nil, nil)
	if latestRec.Code != http.StatusOK {
		t.Fatalf("latest releases failed: %d", latestRec.Code)
	}
	var latestResp struct {
		Releases []model.AppRelease `json:"releases"`
	}
	_ = json.Unmarshal(latestRec.Body.Bytes(), &latestResp)
	androidCount := 0
	for _, r := range latestResp.Releases {
		if r.Platform == "android" {
			androidCount++
			if r.Version != "1.2.0" {
				t.Fatalf("expected only latest android 1.2.0 on website, got %s", r.Version)
			}
		}
	}
	if androidCount != 1 {
		t.Fatalf("expected exactly 1 android release on website, got %d", androidCount)
	}

	// 3. Download hosted file and verify 200 OK
	dlReq := httptest.NewRequest(http.MethodGet, "/downloads/"+upResp.FileName, nil)
	dlRec := httptest.NewRecorder()
	router.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK || dlRec.Body.String() != "PK-TEST-APK-BINARY-PAYLOAD" {
		t.Fatalf("public download failed: %d %q", dlRec.Code, dlRec.Body.String())
	}

	// 4. Verify PATCH update & DELETE
	rec = doJSON(t, router, http.MethodPatch, "/api/v1/admin/releases/"+strconv.FormatUint(uint64(created.Release.ID), 10), map[string]any{
		"force_update": true,
		"published":    false,
	}, adminAuth)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"force_update":true`)) {
		t.Fatalf("patch release failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodDelete, "/api/v1/admin/releases/"+strconv.FormatUint(uint64(created.Release.ID), 10), nil, adminAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete release failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Verify admin dashboard alerts, node group/expiry update, audit-rule delete & change-password
	dashRec := doJSON(t, router, http.MethodGet, "/api/v1/admin/dashboard", nil, adminAuth)
	if dashRec.Code != http.StatusOK || !bytes.Contains(dashRec.Body.Bytes(), []byte(`"using_default_password":true`)) {
		t.Fatalf("expected using_default_password=true on seeded admin, got: %d %s", dashRec.Code, dashRec.Body.String())
	}
	patchNode := doJSON(t, router, http.MethodPatch, "/api/v1/admin/nodes/1", map[string]any{
		"group_id":    2,
		"expire_days": 30,
	}, adminAuth)
	if patchNode.Code != http.StatusOK || !bytes.Contains(patchNode.Body.Bytes(), []byte(`"group_id":2`)) {
		t.Fatalf("patch node group/expiry failed: %d %s", patchNode.Code, patchNode.Body.String())
	}
	badPw := doJSON(t, router, http.MethodPost, "/api/v1/admin/change-password", map[string]any{
		"current_password": "wrong",
		"new_password":     "NewStrong@2026",
	}, adminAuth)
	if badPw.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong current password, got %d", badPw.Code)
	}
	goodPw := doJSON(t, router, http.MethodPost, "/api/v1/admin/change-password", map[string]any{
		"current_password": cfg.SeedAdminPassword,
		"new_password":     "NewStrong@2026",
	}, adminAuth)
	if goodPw.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", goodPw.Code, goodPw.Body.String())
	}
	dashAfter := doJSON(t, router, http.MethodGet, "/api/v1/admin/dashboard", nil, adminAuth)
	if !bytes.Contains(dashAfter.Body.Bytes(), []byte(`"using_default_password":false`)) {
		t.Fatalf("expected using_default_password=false after change, got: %s", dashAfter.Body.String())
	}
}
