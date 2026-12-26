package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
)

func mustDecodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode json failed: %v body=%s", err, rec.Body.String())
	}
	return m
}

func TestPasswordResetWorksWhenEmailCodeLoginDisabled(t *testing.T) {
	srv, _, _ := newTestServer(t)

	var capturedCode string
	codeRe := regexp.MustCompile(`验证码：(\d{6})`)
	srv.Mail().SetSender(func(_ context.Context, _ service.SMTPConfig, _, subject, _ string) error {
		if m := codeRe.FindStringSubmatch(subject); len(m) == 2 {
			capturedCode = m[1]
		}
		return nil
	})
	if _, err := srv.Settings().SaveSMTPConfig(service.SMTPConfig{
		Provider:         "qq",
		Host:             "smtp.qq.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "sender@qq.com",
		Password:         "auth-code",
		FromEmail:        "sender@qq.com",
		FromName:         "飞羽加速",
		EmailCodeEnabled: false,
	}); err != nil {
		t.Fatalf("save smtp: %v", err)
	}
	if err := srv.Settings().MarkSMTPVerified(true); err != nil {
		t.Fatalf("mark verified: %v", err)
	}

	router := srv.Router()

	// 1. Register user on device 1
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":       "resetuser@example.com",
		"password":    "oldpass123",
		"device_uid":  "android-reset-01",
		"platform":    "android",
		"device_name": "Xiaomi",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	oldToken := mustDecodeMap(t, rec)["token"].(string)

	// 2. Login code stays disabled while password reset is enabled
	boot := mustDecodeMap(t, doJSON(t, router, http.MethodGet, "/api/v1/bootstrap", nil, nil))
	if boot["email_code_enabled"] != false {
		t.Fatalf("expected email_code_enabled=false, got %v", boot["email_code_enabled"])
	}
	if boot["password_reset_enabled"] != true {
		t.Fatalf("expected password_reset_enabled=true, got %v", boot["password_reset_enabled"])
	}

	// 3. Login send-code stays rejected; password reset send-code succeeds
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/email/send-code", map[string]any{"email": "resetuser@example.com"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected login send-code rejected while disabled, got %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/password/send-code", map[string]any{"email": "resetuser@example.com"}, nil)
	if rec.Code != http.StatusOK || len(capturedCode) != 6 {
		t.Fatalf("password reset send-code failed: %d %s code=%q", rec.Code, rec.Body.String(), capturedCode)
	}

	// 4. Reset password
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/password/reset", map[string]any{
		"email":        "resetuser@example.com",
		"code":         capturedCode,
		"new_password": "newpass456",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("password reset failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Old JWT must be kicked (401 SESSION_KICKED)
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + oldToken})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old token 401 after reset, got %d %s", rec.Code, rec.Body.String())
	}
	if mustDecodeMap(t, rec)["code"] != "SESSION_KICKED" {
		t.Fatalf("expected SESSION_KICKED code, got %s", rec.Body.String())
	}

	// 6. Old password rejected, new password works
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "resetuser@example.com", "password": "oldpass123", "device_uid": "android-reset-01",
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old password rejected, got %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "resetuser@example.com", "password": "newpass456", "device_uid": "android-reset-01",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected new password login ok, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAdminChangeEmailAndResetPassword(t *testing.T) {
	srv, _, _ := newTestServer(t)

	var capturedCode string
	codeRe := regexp.MustCompile(`验证码：(\d{6})`)
	srv.Mail().SetSender(func(_ context.Context, _ service.SMTPConfig, _, subject, _ string) error {
		if m := codeRe.FindStringSubmatch(subject); len(m) == 2 {
			capturedCode = m[1]
		}
		return nil
	})
	if _, err := srv.Settings().SaveSMTPConfig(service.SMTPConfig{
		Provider:         "qq",
		Host:             "smtp.qq.com",
		Port:             465,
		Encryption:       "ssl",
		Username:         "sender@qq.com",
		Password:         "auth-code",
		FromEmail:        "sender@qq.com",
		FromName:         "飞羽加速",
		EmailCodeEnabled: false,
	}); err != nil {
		t.Fatalf("save smtp: %v", err)
	}
	if err := srv.Settings().MarkSMTPVerified(true); err != nil {
		t.Fatalf("mark verified: %v", err)
	}

	router := srv.Router()

	// 1. Login as seeded admin
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": srv.cfg.SeedAdminEmail, "password": srv.cfg.SeedAdminPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", rec.Code, rec.Body.String())
	}
	adminToken := mustDecodeMap(t, rec)["token"].(string)
	authHdr := map[string]string{"Authorization": "Bearer " + adminToken}

	// 2. Reject wrong current password
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/change-email", map[string]any{
		"current_password": "wrong-password",
		"new_email":        "newadmin@example.com",
	}, authHdr)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on wrong password, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Reject duplicate email owned by another user
	regRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": "existing@example.com", "password": "password123",
	}, nil)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register other user failed: %d %s", regRec.Code, regRec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/change-email", map[string]any{
		"current_password": srv.cfg.SeedAdminPassword,
		"new_email":        "existing@example.com",
	}, authHdr)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Update admin email to real email address
	rec = doJSON(t, router, http.MethodPost, "/api/v1/admin/change-email", map[string]any{
		"current_password": srv.cfg.SeedAdminPassword,
		"new_email":        "NewAdmin@Example.com",
	}, authHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("change admin email failed: %d %s", rec.Code, rec.Body.String())
	}
	if mustDecodeMap(t, rec)["email"] != "newadmin@example.com" {
		t.Fatalf("expected normalized lowercase email, got %s", rec.Body.String())
	}

	// 5. Forgot password flow works on new admin email
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/password/send-code", map[string]any{
		"email": "newadmin@example.com",
	}, nil)
	if rec.Code != http.StatusOK || len(capturedCode) != 6 {
		t.Fatalf("admin send reset code failed: %d %s code=%q", rec.Code, rec.Body.String(), capturedCode)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/password/reset", map[string]any{
		"email":        "newadmin@example.com",
		"code":         capturedCode,
		"new_password": "NewAdminPassword!2026",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin reset password failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. New password logs in as admin role
	rec = doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "newadmin@example.com", "password": "NewAdminPassword!2026",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("new admin login failed: %d %s", rec.Code, rec.Body.String())
	}
	u := mustDecodeMap(t, rec)["user"].(map[string]any)
	if u["role"] != "admin" {
		t.Fatalf("expected admin role, got %v", u["role"])
	}
}

func TestAdminLoopbackOnlyMiddleware(t *testing.T) {
	srv, _, _ := newTestServer(t)
	srv.cfg.AdminLoopbackOnly = true
	router := srv.Router()

	// 1. Public remote address must get 404
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	req.RemoteAddr = "203.0.113.5:54321"
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for public IP, got %d", rec.Code)
	}

	// 2. Spoofed forwarded header even from loopback must get 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for forwarded header, got %d", rec.Code)
	}

	// 3. Direct loopback without forwarded headers passes guard (hits auth -> 401)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for loopback request without token, got %d", rec.Code)
	}

	// 4. Client public API stays accessible from public IP
	req = httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap", nil)
	req.RemoteAddr = "203.0.113.5:54321"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for public bootstrap, got %d", rec.Code)
	}
}
