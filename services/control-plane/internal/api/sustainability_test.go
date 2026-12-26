package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/crypto"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func TestSustainabilityControls(t *testing.T) {
	cfg := &config.Config{
		AppEnv:                "development",
		CORSAllowOrigins:      []string{"*"},
		DBDriver:              "sqlite",
		SQLitePath:            filepath.Join(t.TempDir(), "sustainability.db"),
		JWTSecret:             "test-jwt-secret-sustainability-1234567890",
		NodeAgentSharedSecret: "test-agent-secret-sustainability-12345678",
		SeedAdminEmail:        "admin@swiftbird.local",
		SeedAdminPassword:     "Admin@123456",
		GuestTrialHours:       87600,
		GuestTrialTrafficGB:   3,
		GuestTrialMaxDevices:  2,
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	state, err := store.NewStateStore(cfg)
	if err != nil {
		t.Fatalf("init state: %v", err)
	}
	signer, err := crypto.NewSigner("")
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	authSvc := service.NewAuthService(db, cfg)
	billingSvc := service.NewBillingService(db, payment.NewRegistry(map[string]string{}, true))
	affiliateSvc := service.NewAffiliateService(db)
	connectSvc := service.NewConnectService(db, state, signer)
	pollerSvc := service.NewPoolPoller(db)
	srv := NewServer(cfg, db, state, signer, authSvc, billingSvc, affiliateSvc, connectSvc, pollerSvc)
	router := srv.Router()

	// 1. Default seeded plans, coupon, agent commission & trial traffic GB
	plans, err := billingSvc.ListEnabledPlans()
	if err != nil || len(plans) < 3 {
		t.Fatalf("expected 3 seeded plans, got %d err=%v", len(plans), err)
	}
	const gb = int64(1024 * 1024 * 1024)
	if plans[0].MonthlyTrafficBytes != 120*gb || plans[0].MaxDevices != 3 ||
		plans[1].MonthlyTrafficBytes != 160*gb || plans[1].MaxDevices != 3 ||
		plans[2].MonthlyTrafficBytes != 200*gb || plans[2].MaxDevices != 4 {
		t.Fatalf("unexpected plan quotas/devices: %+v %+v %+v", plans[0], plans[1], plans[2])
	}

	// 2. Guest trial uses 3 GB
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/guest", map[string]any{
		"device_uid": "trial-dev-01",
		"platform":   "android",
	}, nil)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("guest auth failed: %d %s", rec.Code, rec.Body.String())
	}
	var guestAuth struct {
		Token string `json:"token"`
		User  struct {
			ID uint `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &guestAuth)
	var trialSub model.Subscription
	if err := db.Where("user_id = ?", guestAuth.User.ID).First(&trialSub).Error; err != nil {
		t.Fatalf("load trial sub: %v", err)
	}
	if trialSub.TrafficQuotaBytes != 3*gb {
		t.Fatalf("expected 3 GB trial quota, got %d", trialSub.TrafficQuotaBytes)
	}

	// 3. Monthly traffic reset scheduler: resets due active sub, ignores trial & non-due active sub
	now := time.Now().UTC()
	activeDueUser := model.User{InviteCode: "ACTDUE01", Role: "user", Status: "active"}
	activeFutureUser := model.User{InviteCode: "ACTFUT01", Role: "user", Status: "active"}
	_ = db.Create(&activeDueUser).Error
	_ = db.Create(&activeFutureUser).Error

	dueSub := model.Subscription{
		UserID:            activeDueUser.ID,
		PlanName:          "年卡",
		MaxDevices:        4,
		TrafficQuotaBytes: 200 * gb,
		TrafficUsedBytes:  80 * gb,
		ExpireAt:          now.Add(180 * 24 * time.Hour),
		TrafficResetAt:    now.Add(-2 * time.Hour),
		Status:            "active",
	}
	futureSub := model.Subscription{
		UserID:            activeFutureUser.ID,
		PlanName:          "月卡",
		MaxDevices:        3,
		TrafficQuotaBytes: 120 * gb,
		TrafficUsedBytes:  50 * gb,
		ExpireAt:          now.Add(25 * 24 * time.Hour),
		TrafficResetAt:    now.Add(10 * 24 * time.Hour),
		Status:            "active",
	}
	trialSub.TrafficUsedBytes = 2 * gb
	trialSub.TrafficResetAt = now.Add(-48 * time.Hour)
	_ = db.Create(&dueSub).Error
	_ = db.Create(&futureSub).Error
	_ = db.Save(&trialSub).Error

	resetN, err := billingSvc.ResetDueSubscriptionQuotas()
	if err != nil {
		t.Fatalf("reset quotas err: %v", err)
	}
	if resetN != 1 {
		t.Fatalf("expected exactly 1 reset subscription, got %d", resetN)
	}
	_ = db.First(&dueSub, dueSub.ID).Error
	_ = db.First(&futureSub, futureSub.ID).Error
	_ = db.First(&trialSub, trialSub.ID).Error
	if dueSub.TrafficUsedBytes != 0 || !dueSub.TrafficResetAt.After(now) {
		t.Fatalf("expected due active sub reset, got used=%d reset_at=%v", dueSub.TrafficUsedBytes, dueSub.TrafficResetAt)
	}
	if futureSub.TrafficUsedBytes != 50*gb {
		t.Fatalf("expected non-due active sub untouched, got %d", futureSub.TrafficUsedBytes)
	}
	if trialSub.TrafficUsedBytes != 2*gb {
		t.Fatalf("expected trial sub NOT reset, got %d", trialSub.TrafficUsedBytes)
	}

	// 4. Two-stage circuit breaker:
	//    Stage 1: >= auto_throttle_pct (92%) and < 100% soft-degrades node to "degraded" with capped HealthScore
	//    Stage 2: >= 100% hard-isolates node to "maintenance" & hides from public list
	_ = db.Model(&model.Node{}).Where("node_uid = ?", "node-local-dev-01").Updates(map[string]any{
		"monthly_traffic_cap_bytes":  10000,
		"monthly_traffic_used_bytes": 0,
		"auto_throttle_pct":          92,
		"status":                     "online",
		"health_score":               98,
	}).Error
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/traffic", map[string]any{
		"node_uid": "node-local-dev-01",
		"records":  []map[string]any{{"user_id": activeDueUser.ID, "upload_bytes": 4600, "download_bytes": 4700}}, // 93%
	}, map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret})
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"node_throttled":true`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"degraded"`)) {
		t.Fatalf("expected 93%% >= 92%% to degrade node, got: %d %s", rec.Code, rec.Body.String())
	}

	// Heartbeat must NOT recover degraded node to online or push HealthScore above cap
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/heartbeat", map[string]any{
		"node_uid":     "node-local-dev-01",
		"load_percent": 10,
		"health_score": 99,
	}, map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret})
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat failed: %d", rec.Code)
	}
	var degraded model.Node
	_ = db.Where("node_uid = ?", "node-local-dev-01").First(&degraded).Error
	if degraded.Status != "degraded" || degraded.HealthScore > service.DegradedHealthScoreCap {
		t.Fatalf("heartbeat must keep degraded node capped, got status=%s health=%d", degraded.Status, degraded.HealthScore)
	}

	// Public nodes list must still expose degraded node, ordered after online nodes
	pubNodes, err := connectSvc.ListPublicNodes("")
	if err != nil {
		t.Fatalf("list public nodes: %v", err)
	}
	seenDegraded := false
	foundLocal := false
	for _, n := range pubNodes {
		if n.Status == "degraded" {
			seenDegraded = true
		} else if n.Status == "online" && seenDegraded {
			t.Fatalf("online node %s must appear before degraded nodes", n.NodeUID)
		}
		if n.NodeUID == "node-local-dev-01" {
			foundLocal = true
		}
	}
	if !foundLocal {
		t.Fatalf("degraded node should remain listed behind online nodes")
	}

	// Stage 2: push usage to 100% -> hard isolate to maintenance
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/traffic", map[string]any{
		"node_uid": "node-local-dev-01",
		"records":  []map[string]any{{"user_id": activeDueUser.ID, "upload_bytes": 400, "download_bytes": 300}}, // 100%
	}, map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret})
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"node_throttled":true`)) || !bytes.Contains(rec.Body.Bytes(), []byte(`"maintenance"`)) {
		t.Fatalf("expected 100%% to isolate node to maintenance, got: %d %s", rec.Code, rec.Body.String())
	}

	// Heartbeat must NOT flip maintenance back to online or raise HealthScore above 0
	rec = doJSON(t, router, http.MethodPost, "/api/v1/agent/heartbeat", map[string]any{
		"node_uid":     "node-local-dev-01",
		"load_percent": 10,
		"health_score": 99,
	}, map[string]string{"X-Agent-Token": cfg.NodeAgentSharedSecret})
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat failed: %d", rec.Code)
	}
	var isolated model.Node
	_ = db.Where("node_uid = ?", "node-local-dev-01").First(&isolated).Error
	if isolated.Status != "maintenance" || isolated.HealthScore != 0 {
		t.Fatalf("heartbeat must not recover maintenance node, got status=%s health=%d", isolated.Status, isolated.HealthScore)
	}

	// Public nodes endpoint must exclude isolated node
	pubNodes, err = connectSvc.ListPublicNodes("")
	if err != nil {
		t.Fatalf("list public nodes: %v", err)
	}
	for _, n := range pubNodes {
		if n.NodeUID == "node-local-dev-01" {
			t.Fatalf("isolated maintenance node must not appear in ListPublicNodes")
		}
	}

	// 5. Direct (unreferred) user CAN still use WELCOME10 coupon
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":      "direct@example.com",
		"password":   "DirectPass123",
		"device_uid": "direct-dev-01",
		"platform":   "windows",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("direct register failed: %d %s", rec.Code, rec.Body.String())
	}
	var directAuthResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &directAuthResp)
	directAuth := map[string]string{"Authorization": "Bearer " + directAuthResp.Token}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/coupons/validate", map[string]any{
		"code":    "WELCOME10",
		"plan_id": plans[0].ID,
	}, directAuth)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"discount_cents":280`)) {
		t.Fatalf("expected direct user WELCOME10 10%% discount (280), got %d %s", rec.Code, rec.Body.String())
	}
}
