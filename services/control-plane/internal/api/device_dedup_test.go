package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

func TestLoginDoesNotKickOtherDevicesAndDedupsReinstall(t *testing.T) {
	srv, _, _ := newTestServer(t)
	router := srv.Router()

	reg := doJSON(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":       "multi@example.com",
		"password":    "Pass@123456",
		"device_uid":  "macos_old_0001",
		"platform":    "macos",
		"device_name": "FSFdeMacBook-Pro.local",
	}, nil)
	if reg.Code != http.StatusCreated && reg.Code != http.StatusOK {
		t.Fatalf("register failed: %d %s", reg.Code, reg.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &loginResp)
	macOldTok := loginResp.Token

	// Login Windows (2nd device)
	winRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":       "multi@example.com",
		"password":    "Pass@123456",
		"device_uid":  "windows_0002",
		"platform":    "windows",
		"device_name": "DQ-20240001",
	}, nil)
	if winRec.Code != http.StatusOK {
		t.Fatalf("win login failed: %d %s", winRec.Code, winRec.Body.String())
	}
	_ = json.Unmarshal(winRec.Body.Bytes(), &loginResp)
	winTok := loginResp.Token

	// Login Android (3rd device, exceeds trial max_devices=2) — must NOT kick logins!
	andRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":       "multi@example.com",
		"password":    "Pass@123456",
		"device_uid":  "android_0003",
		"platform":    "android",
		"device_name": "Xiaomi M2101K9C",
	}, nil)
	if andRec.Code != http.StatusOK {
		t.Fatalf("android login failed: %d %s", andRec.Code, andRec.Body.String())
	}
	_ = json.Unmarshal(andRec.Body.Bytes(), &loginResp)
	andTok := loginResp.Token

	// All 3 logged-in devices must stay valid.
	for name, tok := range map[string]string{"macOld": macOldTok, "win": winTok, "android": andTok} {
		rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + tok})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected %s login to stay valid, got %d %s", name, rec.Code, rec.Body.String())
		}
	}

	// Reinstall Mac with a new device_uid but identical platform + device_name:
	// old Mac row must be retired while Windows and Android remain untouched.
	macNewRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":       "multi@example.com",
		"password":    "Pass@123456",
		"device_uid":  "macos_new_0004",
		"platform":    "macos",
		"device_name": "FSFdeMacBook-Pro.local",
	}, nil)
	if macNewRec.Code != http.StatusOK {
		t.Fatalf("macNew login failed: %d %s", macNewRec.Code, macNewRec.Body.String())
	}
	_ = json.Unmarshal(macNewRec.Body.Bytes(), &loginResp)
	macNewTok := loginResp.Token

	oldCheck := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + macOldTok})
	if oldCheck.Code != http.StatusUnauthorized {
		t.Fatalf("expected superseded macOld token to be revoked, got %d", oldCheck.Code)
	}
	for name, tok := range map[string]string{"macNew": macNewTok, "win": winTok, "android": andTok} {
		rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + tok})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected %s login to stay valid after mac reinstall, got %d %s", name, rec.Code, rec.Body.String())
		}
	}

	var activeDevs []model.UserDevice
	if err := srv.db.Where("revoked = ? AND platform IN ?", false, []string{"macos", "windows", "android"}).Find(&activeDevs).Error; err != nil {
		t.Fatalf("query active devices: %v", err)
	}
	if len(activeDevs) != 3 {
		t.Fatalf("expected exactly 3 active physical devices after mac reinstall, got %d", len(activeDevs))
	}
}
