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

func TestBuildSingBoxServerConfigWithHysteria2TLS(t *testing.T) {
	endpoints := `[
		{"priority":1,"protocol":"vless_reality","port":443,"sni":"www.microsoft.com","reality_short_id":"6ba85179e30d4fc2"},
		{"priority":2,"protocol":"hysteria2","port":1443,"sni":"edge.example.com","obfs_password":"secret"}
	]`
	creds := []EphemeralCredential{
		{SessionID: "s1", UserID: 42, UUID: "11111111-1111-1111-1111-111111111111", Password: "ephemeral-password"},
	}

	raw, err := BuildSingBoxServerConfigWithTLS(endpoints, creds, nil, "PRIVKEY", "/etc/swiftbird/fullchain.pem", "/etc/swiftbird/privkey.pem")
	if err != nil {
		t.Fatalf("BuildSingBoxServerConfigWithTLS: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	inbounds, ok := parsed["inbounds"].([]any)
	if !ok || len(inbounds) != 2 {
		t.Fatalf("expected 2 inbounds (vless_reality:443 + hysteria2:1443), got %v", parsed["inbounds"])
	}
	hy, ok := inbounds[1].(map[string]any)
	if !ok || hy["type"] != "hysteria2" || int(hy["listen_port"].(float64)) != 1443 {
		t.Fatalf("unexpected hysteria2 inbound: %v", inbounds[1])
	}
	obfs, _ := hy["obfs"].(map[string]any)
	if obfs["type"] != "salamander" || obfs["password"] != "secret" {
		t.Fatalf("unexpected hysteria2 obfs: %v", hy["obfs"])
	}
	tlsCfg, _ := hy["tls"].(map[string]any)
	if tlsCfg["certificate_path"] != "/etc/swiftbird/fullchain.pem" || tlsCfg["key_path"] != "/etc/swiftbird/privkey.pem" {
		t.Fatalf("unexpected hysteria2 tls: %v", hy["tls"])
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

func TestBuildSingBoxServerConfigWithRelay(t *testing.T) {
	endpoints := `[{"priority":1,"protocol":"vless_reality","port":443,"sni":"www.microsoft.com","reality_short_id":"6ba85179e30d4fc2"}]`
	rules := []AuditRule{{ID: 1, Name: "Block BT", PatternType: "protocol", Pattern: "bittorrent", Action: "reject"}}
	relay := &RelayConfig{
		Outbounds: []map[string]any{{"type": "vless", "tag": "relay-ai", "server": "34.2.143.180", "server_port": 443}},
		Rules:     []map[string]any{{"domain_suffix": []string{"openai.com"}, "outbound": "relay-ai"}},
	}
	raw, err := BuildSingBoxServerConfigWithRelay(endpoints, nil, rules, "PRIVKEY", "", "", relay)
	if err != nil {
		t.Fatalf("BuildSingBoxServerConfigWithRelay: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	obs := parsed["outbounds"].([]any)
	if len(obs) != 3 || obs[2].(map[string]any)["tag"] != "relay-ai" {
		t.Fatalf("expected relay-ai outbound appended, got %v", obs)
	}
	rRules := parsed["route"].(map[string]any)["rules"].([]any)
	// [0]=sniff, [1]=audit block bittorrent, [2]=relay openai.com
	if len(rRules) != 3 || rRules[1].(map[string]any)["outbound"] != "block" || rRules[2].(map[string]any)["outbound"] != "relay-ai" {
		t.Fatalf("expected audit block rule before relay rule, got %v", rRules)
	}
}
