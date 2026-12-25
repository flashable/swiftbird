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
