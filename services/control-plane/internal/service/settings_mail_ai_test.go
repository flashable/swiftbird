package service

import (
	"context"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func TestSMTPSettingsGateAndUnifiedOTPAuth(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "smtp_test.db")
	cfg := &config.Config{
		DBDriver:             "sqlite",
		SQLitePath:           dbPath,
		JWTSecret:            "test-secret-for-smtp-and-ai-ops-32bytes",
		GuestTrialHours:      24,
		GuestTrialTrafficGB:  5,
		GuestTrialMaxDevices: 2,
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	settings := NewSettingsService(db, cfg)
	mail := NewMailService(db, settings)
	auth := NewAuthService(db, cfg)

	// 1. Enabling email code before test verification must fail
	if _, err := settings.SaveSMTPConfig(SMTPConfig{
		Provider:         "qq",
		Host:             "smtp.qq.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "ops@qq.com",
		Password:         "auth-code-123",
		FromEmail:        "ops@qq.com",
		EmailCodeEnabled: true,
	}); err == nil {
		t.Fatalf("expected error enabling email_code before SMTP verified")
	}

	// 2. Save without enabling succeeds; secret is encrypted and masked on read
	saved, err := settings.SaveSMTPConfig(SMTPConfig{
		Provider:         "qq",
		Host:             "smtp.qq.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "ops@qq.com",
		Password:         "auth-code-123",
		FromEmail:        "ops@qq.com",
		EmailCodeEnabled: false,
	})
	if err != nil || !saved.HasPassword || saved.Password != "" || saved.Verified {
		t.Fatalf("unexpected saved smtp cfg: %+v err=%v", saved, err)
	}
	if settings.IsEmailCodeEnabled() {
		t.Fatalf("expected email code disabled before verification")
	}

	// 3. Inject mock sender and verify test email
	var lastSubject string
	mail.SetSender(func(_ context.Context, _ SMTPConfig, _, subject, _ string) error {
		lastSubject = subject
		return nil
	})
	if err := mail.SendTestEmail(context.Background(), "admin@example.com"); err != nil {
		t.Fatalf("send test email: %v", err)
	}
	if !settings.GetSMTPConfig(false).Verified {
		t.Fatalf("expected SMTP verified=true after test email")
	}
	// Still disabled until admin explicitly toggles it on
	if settings.IsEmailCodeEnabled() {
		t.Fatalf("expected email code still disabled until toggled on")
	}

	// 4. Enable email code without changing host/password -> works!
	enabledCfg, err := settings.SaveSMTPConfig(SMTPConfig{
		Provider:         "qq",
		Host:             "smtp.qq.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "ops@qq.com",
		FromEmail:        "ops@qq.com",
		EmailCodeEnabled: true,
	})
	if err != nil || !enabledCfg.EmailCodeEnabled || !settings.IsEmailCodeEnabled() {
		t.Fatalf("expected email code enabled: %+v err=%v", enabledCfg, err)
	}

	// 5. Guest sends OTP and upgrades via UnifiedEmailAuth (action == "bound")
	guest, _, _, err := auth.GuestAuth("dev_otp_001", "android", "Phone", "1.0.0", "", "1.2.3.4")
	if err != nil {
		t.Fatalf("guest auth: %v", err)
	}
	if _, err := mail.SendVerificationCode(context.Background(), "otpuser@example.com", "1.2.3.4"); err != nil {
		t.Fatalf("send otp: %v", err)
	}
	re := regexp.MustCompile(`(\d{6})`)
	m := re.FindStringSubmatch(lastSubject)
	if len(m) < 2 {
		t.Fatalf("failed to extract 6-digit code from subject %q", lastSubject)
	}
	otp := m[1]

	// Immediate resend hits 60s cooldown
	if _, err := mail.SendVerificationCode(context.Background(), "otpuser@example.com", "1.2.3.4"); err == nil {
		t.Fatalf("expected 60s cooldown error")
	}

	bound, _, action, err := auth.UnifiedEmailAuth(guest.ID, "otpuser@example.com", "code", "", otp, "", "dev_otp_001", "android", "Phone", "1.2.3.4", mail)
	if err != nil || action != "bound" || bound.ID != guest.ID || bound.GuestDeviceID != nil {
		t.Fatalf("unexpected unified bound result: action=%s user=%+v err=%v", action, bound, err)
	}

	// 6. Changing SMTP host resets verified and blocks keeping email_code_enabled=true
	if _, err := settings.SaveSMTPConfig(SMTPConfig{
		Provider:         "aliyun",
		Host:             "smtpdm.aliyun.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "ops@qq.com",
		FromEmail:        "ops@qq.com",
		EmailCodeEnabled: true,
	}); err == nil {
		t.Fatalf("expected error when changing host while keeping email_code_enabled=true")
	}

	// 7. UnifiedEmailAuth password flow: register -> login -> wrong password
	reg, _, actReg, err := auth.UnifiedEmailAuth(0, "pwuser@example.com", "password", "Secret123", "", "", "dev_pw_001", "android", "Phone", "1.2.3.4", mail)
	if err != nil || actReg != "registered" || reg.Subscription == nil {
		t.Fatalf("unexpected unified register: act=%s err=%v", actReg, err)
	}
	logged, _, actLog, err := auth.UnifiedEmailAuth(0, "pwuser@example.com", "password", "Secret123", "", "", "dev_pw_001", "android", "Phone", "1.2.3.4", mail)
	if err != nil || actLog != "login" || logged.ID != reg.ID {
		t.Fatalf("unexpected unified login: act=%s err=%v", actLog, err)
	}
	if _, _, _, err := auth.UnifiedEmailAuth(0, "pwuser@example.com", "password", "Wrong999", "", "", "dev_pw_001", "android", "Phone", "1.2.3.4", mail); err == nil {
		t.Fatalf("expected wrong password error")
	}
}

func TestAIOpsSemiAutoPatrol(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "aiops_test.db")
	cfg := &config.Config{
		DBDriver:          "sqlite",
		SQLitePath:        dbPath,
		JWTSecret:         "test-secret-for-aiops-patrol-32bytes",
		SeedAdminEmail:    "admin@swiftbird.local",
		SeedAdminPassword: "Admin@123456",
	}
	db, err := store.OpenDB(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	settings := NewSettingsService(db, cfg)
	poller := NewPoolPoller(db)
	ai := NewAIOpsService(db, cfg, settings, poller)

	// Create one stale real node (low risk -> auto offline in semi_auto) and one open ticket (high risk -> stays pending)
	oldHb := time.Now().UTC().Add(-15 * time.Minute)
	node := model.Node{
		NodeUID:         "node-stale-01",
		GroupID:         1,
		Name:            "测试失联节点",
		CountryCode:     "JP",
		Host:            "203.0.113.10",
		ProbePort:       443,
		EndpointsJSON:   "[]",
		Status:          "online",
		LastHeartbeatAt: &oldHb,
	}
	_ = db.Create(&node).Error
	ticket := model.Ticket{UserID: 2, Subject: "连不上香港节点", Category: "connection", Status: "open"}
	_ = db.Create(&ticket).Error

	summary := ai.RunPatrol(context.Background(), "ai_auto")
	// 1 stale node auto-offlined; 2 pending high-risk items (1 open ticket + 1 default admin password)
	if summary.AutonomyMode != "semi_auto" || summary.AutoExecuted != 1 || summary.PendingCount != 2 {
		t.Fatalf("unexpected patrol summary: %+v", summary)
	}

	var reloaded model.Node
	_ = db.First(&reloaded, node.ID).Error
	if reloaded.Status != "offline" {
		t.Fatalf("expected stale node auto-marked offline, got %s", reloaded.Status)
	}

	// Execute pending ticket reply manually
	pending := ai.ListActions("pending", 10)
	var ticketActID uint
	for _, p := range pending {
		if p.ActionType == "draft_ticket_reply" {
			ticketActID = p.ID
			break
		}
	}
	if ticketActID == 0 {
		t.Fatalf("expected pending ticket reply action, got %+v", pending)
	}
	if _, err := ai.ExecuteAction(context.Background(), ticketActID, "admin", "请刷新线路重试"); err != nil {
		t.Fatalf("execute ticket reply: %v", err)
	}
	var rt model.Ticket
	_ = db.First(&rt, ticket.ID).Error
	if rt.Status != "answered" {
		t.Fatalf("expected ticket answered, got %s", rt.Status)
	}
}
