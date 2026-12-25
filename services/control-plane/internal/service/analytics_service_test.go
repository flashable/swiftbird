package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func TestAnalyticsHourlyUpsertAndRecommendations(t *testing.T) {
	cfg := &config.Config{
		DBDriver:          "sqlite",
		SQLitePath:        filepath.Join(t.TempDir(), "analytics_test.db"),
		SeedAdminEmail:    "admin@swiftbird.local",
		SeedAdminPassword: "Admin@123456",
		JWTSecret:         "test-secret-key-for-analytics",
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("OpenDB failed: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}
	state := store.NewMemoryStateStore()
	svc := NewAnalyticsService(db, state)

	var node model.Node
	if err := db.First(&node).Error; err != nil {
		t.Fatalf("expected seeded node: %v", err)
	}
	node.LoadPercent = 88
	node.OnlineUsers = 42
	node.LatencyMs = 45
	_ = db.Save(&node).Error

	// Test upsert aggregation in current UTC hour
	RecordNodeHourlyTraffic(db, &node, 100*1024*1024, 300*1024*1024)
	RecordNodeHourlyTraffic(db, &node, 50*1024*1024, 150*1024*1024)
	RecordNodeHourlyConnection(db, &node)
	RecordNodeHourlyConnection(db, &node)
	RecordNodeHourlyHeartbeat(db, &node)
	node.OnlineUsers = 20
	RecordNodeHourlyHeartbeat(db, &node) // PeakOnline must remain 42

	// Insert an earlier off-peak hour bucket (12 hours ago)
	prevHour := time.Now().UTC().Truncate(time.Hour).Add(-12 * time.Hour)
	_ = db.Create(&model.NodeHourlyMetric{
		BucketHour:    prevHour,
		NodeID:        node.ID,
		NodeUID:       node.NodeUID,
		CountryCode:   node.CountryCode,
		Region:        node.Region,
		UploadBytes:   10 * 1024 * 1024,
		DownloadBytes: 20 * 1024 * 1024,
		TotalBytes:    30 * 1024 * 1024,
		Connections:   1,
		PeakOnline:    2,
		SampleCount:   1,
	}).Error

	// Add an expired user subscription to verify win-back coupon recommendation
	email := "expired@example.com"
	u := model.User{Email: &email, InviteCode: "EXP00001", Role: "user", Status: "active"}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	_ = db.Create(&model.Subscription{
		UserID:   u.ID,
		PlanName: "试用",
		Status:   "trial",
		ExpireAt: time.Now().UTC().Add(-24 * time.Hour),
	}).Error

	res, err := svc.GetAnalytics(context.Background(), 7, 480)
	if err != nil {
		t.Fatalf("GetAnalytics failed: %v", err)
	}
	if !res.HourlyProfile.HasTrafficSamples {
		t.Fatalf("expected HasTrafficSamples=true")
	}
	wantTotal := int64(630 * 1024 * 1024)
	if res.HourlyProfile.TotalRangeBytes != wantTotal {
		t.Fatalf("TotalRangeBytes = %d, want %d", res.HourlyProfile.TotalRangeBytes, wantTotal)
	}
	if len(res.HourlyProfile.PeakHours) == 0 {
		t.Fatalf("expected PeakHours to be populated")
	}
	if res.Users.Expired < 1 {
		t.Fatalf("expected at least 1 expired user, got %d", res.Users.Expired)
	}
	if len(res.Regions) == 0 {
		t.Fatalf("expected aggregated regions")
	}

	var gotHotNode, gotWinback bool
	for _, r := range res.Recommendations {
		if r.ActionType == "update_node" && r.TargetID == node.ID {
			gotHotNode = true
		}
		if r.ActionType == "create_coupon" && r.ID == "coupon-winback" {
			gotWinback = true
		}
	}
	if !gotHotNode {
		t.Fatalf("expected hot-node recommendation for node %d", node.ID)
	}
	if !gotWinback {
		t.Fatalf("expected win-back coupon recommendation")
	}
}
