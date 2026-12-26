package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

func TestLatestReleaseMacArchSelection(t *testing.T) {
	srv, cfg, _ := newTestServer(t)
	router := srv.Router()

	loginRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    cfg.SeedAdminEmail,
		"password": cfg.SeedAdminPassword,
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", loginRec.Code)
	}
	var adminLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &adminLogin)
	adminAuth := map[string]string{"Authorization": "Bearer " + adminLogin.Token}

	// Publish macOS arm64 and x64 side by side; both must stay published.
	armResp := doJSON(t, router, http.MethodPost, "/api/v1/admin/releases", map[string]any{
		"platform":        "macos",
		"version":         "1.0.4",
		"version_code":    104,
		"arch":            "arm64",
		"file_name":       "SwiftBird-1.0.4-macOS-arm64.dmg",
		"file_size_bytes": 45560113,
		"download_url":    "https://example.com/SwiftBird-1.0.4-macOS-arm64.dmg",
		"sha256":          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"published":       true,
	}, adminAuth)
	if armResp.Code != http.StatusCreated {
		t.Fatalf("create arm64 release failed: %d %s", armResp.Code, armResp.Body.String())
	}

	x64Resp := doJSON(t, router, http.MethodPost, "/api/v1/admin/releases", map[string]any{
		"platform":        "macos",
		"version":         "1.0.4",
		"version_code":    104,
		"arch":            "x64",
		"file_name":       "SwiftBird-1.0.4-macOS-x64.dmg",
		"file_size_bytes": 50333847,
		"download_url":    "https://example.com/SwiftBird-1.0.4-macOS-x64.dmg",
		"sha256":          "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"published":       true,
	}, adminAuth)
	if x64Resp.Code != http.StatusCreated {
		t.Fatalf("create x64 release failed: %d %s", x64Resp.Code, x64Resp.Body.String())
	}

	var publishedMac []model.AppRelease
	if err := srv.db.Where("platform = ? AND published = ?", "macos", true).Find(&publishedMac).Error; err != nil {
		t.Fatalf("query mac releases: %v", err)
	}
	if len(publishedMac) != 2 {
		t.Fatalf("expected 2 published macOS releases (arm64 + x64), got %d", len(publishedMac))
	}

	// Portal list (no platform) must return exactly 1 macOS entry, preferring canonical arm64.
	allRec := doJSON(t, router, http.MethodGet, "/api/v1/releases/latest", nil, nil)
	if allRec.Code != http.StatusOK {
		t.Fatalf("list latest failed: %d", allRec.Code)
	}
	var allPayload struct {
		Releases []model.AppRelease `json:"releases"`
	}
	_ = json.Unmarshal(allRec.Body.Bytes(), &allPayload)
	macCount := 0
	for _, r := range allPayload.Releases {
		if r.Platform == "macos" {
			macCount++
			if r.Arch != "arm64" {
				t.Fatalf("expected canonical macOS arm64 for portal list, got %s", r.Arch)
			}
		}
	}
	if macCount != 1 {
		t.Fatalf("expected 1 macOS release in portal list, got %d", macCount)
	}

	// Explicit x64 and x86_64 alias must return x64 DMG + x64 sha256.
	for _, q := range []string{"x64", "x86_64", "intel"} {
		rec := doJSON(t, router, http.MethodGet, "/api/v1/releases/latest?platform=macos&current_code=103&arch="+q, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("arch=%s failed: %d %s", q, rec.Code, rec.Body.String())
		}
		var payload struct {
			HasUpdate bool             `json:"has_update"`
			Release   model.AppRelease `json:"release"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		if !payload.HasUpdate || payload.Release.Arch != "x64" || payload.Release.SHA256[0] != 'b' {
			t.Fatalf("arch=%s unexpected payload: %+v", q, payload)
		}
	}

	// Explicit arm64 must return arm64 DMG + arm64 sha256.
	armCheck := doJSON(t, router, http.MethodGet, "/api/v1/releases/latest?platform=macos&current_code=103&arch=arm64", nil, nil)
	if armCheck.Code != http.StatusOK {
		t.Fatalf("arch=arm64 failed: %d", armCheck.Code)
	}
	var armPayload struct {
		HasUpdate bool             `json:"has_update"`
		Release   model.AppRelease `json:"release"`
	}
	_ = json.Unmarshal(armCheck.Body.Bytes(), &armPayload)
	if !armPayload.HasUpdate || armPayload.Release.Arch != "arm64" || armPayload.Release.SHA256[0] != 'a' {
		t.Fatalf("arch=arm64 unexpected payload: %+v", armPayload)
	}

	// When only arm64 is published for macOS, asking for x64 must return 404 (never wrong CPU DMG).
	_ = srv.db.Where("platform = ? AND arch = ?", "macos", "x64").Delete(&model.AppRelease{}).Error
	missRec := doJSON(t, router, http.MethodGet, "/api/v1/releases/latest?platform=macos&current_code=103&arch=x64", nil, nil)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when x64 missing on macOS, got %d %s", missRec.Code, missRec.Body.String())
	}
}
