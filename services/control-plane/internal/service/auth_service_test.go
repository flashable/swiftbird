package service

import (
	"path/filepath"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func newTestAuthService(t *testing.T) (*AuthService, func()) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "auth_test.db")
	cfg := &config.Config{
		DBDriver:             "sqlite",
		SQLitePath:           dbPath,
		JWTSecret:            "test-secret-for-auth-service-32bytes",
		GuestTrialHours:      24,
		GuestTrialTrafficGB:  5,
		GuestTrialMaxDevices: 2,
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	return NewAuthService(db, cfg), func() { _ = sqlDB.Close() }
}

func TestAuthEmailRegisterAndBindFlow(t *testing.T) {
	svc, cleanup := newTestAuthService(t)
	defer cleanup()

	// 1. 新设备游客首次登录送试用
	guest, _, isNew, err := svc.GuestAuth("dev_unique_001", "android", "Pixel", "1.0.0", "", "127.0.0.1")
	if err != nil || !isNew {
		t.Fatalf("guest auth failed: err=%v isNew=%v", err, isNew)
	}
	if guest.Subscription == nil || guest.Subscription.Status != "trial" {
		t.Fatalf("expected trial subscription for new guest, got %+v", guest.Subscription)
	}

	// 2. 绑定邮箱后清空 GuestDeviceID，保留订阅
	bound, err := svc.BindEmail(guest.ID, "Alice@Example.com", "Pass1234", "")
	if err != nil {
		t.Fatalf("bind email failed: %v", err)
	}
	if bound.GuestDeviceID != nil {
		t.Fatalf("expected GuestDeviceID to be nil after bind, got %v", *bound.GuestDeviceID)
	}
	if bound.Subscription == nil || bound.Subscription.Status != "trial" {
		t.Fatalf("expected trial subscription preserved after bind")
	}
	var reloaded model.User
	if err := svc.db.First(&reloaded, guest.ID).Error; err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if reloaded.GuestDeviceID != nil {
		t.Fatalf("expected reloaded GuestDeviceID to be nil, got %v", *reloaded.GuestDeviceID)
	}

	// 3. 同一设备再次游客登录，不会登回原邮箱账号，且不再重复赠送试用
	guest2, _, isNew2, err := svc.GuestAuth("dev_unique_001", "android", "Pixel", "1.0.0", "", "127.0.0.1")
	if err != nil || !isNew2 {
		t.Fatalf("second guest auth failed: err=%v isNew=%v", err, isNew2)
	}
	if guest2.ID == bound.ID {
		t.Fatalf("expected new guest account after previous guest bound email, got same id=%d", guest2.ID)
	}
	if guest2.Subscription != nil {
		t.Fatalf("expected no duplicate trial on same device, got %+v", guest2.Subscription)
	}

	// 4. 同一设备独立注册新邮箱，成功但不重复赠送试用
	regSameDev, _, err := svc.RegisterEmail("bob@example.com", "Pass1234", "", "dev_unique_001", "android", "Pixel", "127.0.0.1")
	if err != nil {
		t.Fatalf("register same device failed: %v", err)
	}
	if regSameDev.Subscription != nil {
		t.Fatalf("expected no duplicate trial for register on used device, got %+v", regSameDev.Subscription)
	}

	// 5. 全新设备独立注册新邮箱，正常赠送试用
	regNewDev, _, err := svc.RegisterEmail("carol@example.com", "Pass1234", "", "dev_unique_002", "android", "Pixel2", "127.0.0.1")
	if err != nil {
		t.Fatalf("register new device failed: %v", err)
	}
	if regNewDev.Subscription == nil || regNewDev.Subscription.Status != "trial" {
		t.Fatalf("expected trial for register on brand-new device, got %+v", regNewDev.Subscription)
	}

	// 6. 重复邮箱、非法邮箱、短密码、错误密码均返回中文错误
	if _, _, err := svc.RegisterEmail("alice@example.com", "Pass1234", "", "", "", "", ""); err == nil || err.Error() != "该邮箱已注册，请直接登录" {
		t.Fatalf("unexpected duplicate register err: %v", err)
	}
	if _, _, err := svc.RegisterEmail("not-an-email", "Pass1234", "", "", "", "", ""); err == nil || err.Error() != "请输入有效邮箱且密码至少 6 位" {
		t.Fatalf("unexpected invalid email err: %v", err)
	}
	if _, _, err := svc.RegisterEmail("dave@example.com", "123", "", "", "", "", ""); err == nil || err.Error() != "请输入有效邮箱且密码至少 6 位" {
		t.Fatalf("unexpected short password err: %v", err)
	}
	if _, _, err := svc.LoginEmail("alice@example.com", "WrongPass", "", "", "", ""); err == nil || err.Error() != "邮箱或密码错误" {
		t.Fatalf("unexpected wrong password err: %v", err)
	}
}
