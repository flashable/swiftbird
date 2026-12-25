package agent

import (
	"encoding/json"
	"testing"
)

func TestBuildSingBoxServerConfig(t *testing.T) {
	endpoints := `[
		{"priority":1,"protocol":"vless_reality","port":443,"sni":"www.microsoft.com","reality_short_id":"6ba85179e30d4fc2"},
		{"priority":2,"protocol":"hysteria2","port":11443,"sni":"example.com","obfs_password":"secret"},
		{"priority":3,"protocol":"vless_ws_cdn","port":443,"sni":"example.com","ws_path":"/sb-edge-ws"}
	]`
	creds := []EphemeralCredential{
		{SessionID: "s1", UserID: 42, UUID: "11111111-1111-1111-1111-111111111111", Password: "ephemeral-password"},
	}
	rules := []AuditRule{
		{Name: "Block BT", PatternType: "protocol", Pattern: "bittorrent", Action: "reject"},
	}

	raw, err := BuildSingBoxServerConfig(endpoints, creds, rules, "PRIVKEY")
	if err != nil {
		t.Fatalf("BuildSingBoxServerConfig: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	inbounds, ok := parsed["inbounds"].([]any)
	if !ok || len(inbounds) != 1 {
		t.Fatalf("expected 1 valid non-conflicting inbound (vless_reality:443), got %v", parsed["inbounds"])
	}
	if _, ok := parsed["experimental"].(map[string]any); !ok {
		t.Fatalf("expected experimental.clash_api for real traffic accounting")
	}
}

func TestParseUserIDFromName(t *testing.T) {
	if got := parseUserIDFromName("u3:2521abf0-d96d"); got != 3 {
		t.Fatalf("expected 3, got %d", got)
	}
	if got := parseUserIDFromName("u42:sess"); got != 42 {
		t.Fatalf("expected 42, got %d", got)
	}
	if got := parseUserIDFromName("anonymous"); got != 0 {
		t.Fatalf("expected 0, got %d", got)
	}
}
