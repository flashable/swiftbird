package service

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func TestBuildSingBoxClientConfigSmartRoutingOrderAndResolve(t *testing.T) {
	node := &model.Node{NodeUID: "node-hk-01", Host: "38.47.123.203"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, SNI: "www.microsoft.com", RealityPubKey: "pub", RealityShortID: "01"},
	}

	raw, err := buildSingBoxClientConfigForPlatform(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "system_proxy", 17890, "windows")
	if err != nil {
		t.Fatalf("buildSingBoxClientConfigForPlatform: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Verify route.rules ordering: cnDirect -> geosite-cn -> geosite-!cn -> resolve -> ip_is_private -> geoip-cn
	route := cfg["route"].(map[string]any)
	rules := route["rules"].([]any)
	idxCNDirect, idxGeositeCN, idxGeositeNotCN, idxResolve, idxGeoIPCN := -1, -1, -1, -1, -1
	for i, item := range rules {
		m := item.(map[string]any)
		if _, ok := m["domain_suffix"]; ok && m["outbound"] == "direct" && idxCNDirect < 0 {
			idxCNDirect = i
		}
		if m["rule_set"] == "geosite-cn" && m["outbound"] == "direct" {
			idxGeositeCN = i
		}
		if m["rule_set"] == "geosite-geolocation-!cn" && m["outbound"] == "proxy" {
			idxGeositeNotCN = i
		}
		if m["action"] == "resolve" {
			idxResolve = i
		}
		if m["rule_set"] == "geoip-cn" && m["outbound"] == "direct" {
			idxGeoIPCN = i
		}
	}
	if idxCNDirect < 0 || idxGeositeCN < 0 || idxGeositeNotCN < 0 || idxResolve < 0 || idxGeoIPCN < 0 {
		t.Fatalf("missing expected smart route rules: cnDirect=%d geositeCN=%d geosite!CN=%d resolve=%d geoipCN=%d",
			idxCNDirect, idxGeositeCN, idxGeositeNotCN, idxResolve, idxGeoIPCN)
	}
	if !(idxCNDirect < idxGeositeCN && idxGeositeCN < idxGeositeNotCN && idxGeositeNotCN < idxResolve && idxResolve < idxGeoIPCN) {
		t.Fatalf("invalid smart route rule order: cnDirect=%d geositeCN=%d geosite!CN=%d resolve=%d geoipCN=%d",
			idxCNDirect, idxGeositeCN, idxGeositeNotCN, idxResolve, idxGeoIPCN)
	}

	// Verify dns.rules uses sing-box 1.14 evaluate + match_response(geoip-cn)
	dns := cfg["dns"].(map[string]any)
	dnsRules := dns["rules"].([]any)
	idxDnsCN, idxDnsNotCN, idxEval, idxRespond := -1, -1, -1, -1
	for i, item := range dnsRules {
		m := item.(map[string]any)
		if m["rule_set"] == "geosite-cn" && m["server"] == "local-dns" {
			idxDnsCN = i
		}
		if m["rule_set"] == "geosite-geolocation-!cn" && m["server"] == "remote-dns" {
			idxDnsNotCN = i
		}
		if m["action"] == "evaluate" && m["server"] == "local-dns" {
			idxEval = i
		}
		if m["match_response"] == true && m["rule_set"] == "geoip-cn" && m["action"] == "respond" {
			idxRespond = i
		}
	}
	if !(idxDnsCN >= 0 && idxDnsCN < idxDnsNotCN && idxDnsNotCN < idxEval && idxEval < idxRespond) {
		t.Fatalf("invalid smart dns rule order: cn=%d !cn=%d eval=%d respond=%d",
			idxDnsCN, idxDnsNotCN, idxEval, idxRespond)
	}

	// Verify direct-http omits detour (sing-box 1.14 fatals at runtime if detour points to an empty direct outbound)
	clients := cfg["http_clients"].([]any)
	c0 := clients[0].(map[string]any)
	if c0["tag"] != "direct-http" {
		t.Fatalf("expected direct-http tag, got %v", c0)
	}
	if _, hasDetour := c0["detour"]; hasDetour {
		t.Fatalf("direct-http must omit detour for sing-box 1.14 compatibility, got %v", c0)
	}
}

func TestBuildSingBoxClientConfigPlatformTunInterfaceName(t *testing.T) {
	node := &model.Node{NodeUID: "node-hk-01", Host: "38.47.123.203"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, SNI: "www.microsoft.com", RealityPubKey: "pub", RealityShortID: "01"},
	}

	// macOS & iOS must omit interface_name so BSD utunN is assigned by the kernel.
	for _, plat := range []string{"macos", "ios"} {
		raw, err := buildSingBoxClientConfigForPlatform(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "tun", 17890, plat)
		if err != nil {
			t.Fatalf("%s: %v", plat, err)
		}
		var cfg map[string]any
		_ = json.Unmarshal(raw, &cfg)
		tun := cfg["inbounds"].([]any)[1].(map[string]any)
		if _, hasName := tun["interface_name"]; hasName {
			t.Fatalf("%s TUN must omit interface_name, got %v", plat, tun["interface_name"])
		}
	}

	// Windows keeps interface_name=swiftbird0.
	rawWin, err := buildSingBoxClientConfigForPlatform(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "tun", 17890, "windows")
	if err != nil {
		t.Fatalf("windows: %v", err)
	}
	var cfgWin map[string]any
	_ = json.Unmarshal(rawWin, &cfgWin)
	tunWin := cfgWin["inbounds"].([]any)[1].(map[string]any)
	if tunWin["interface_name"] != "swiftbird0" {
		t.Fatalf("windows TUN expected swiftbird0, got %v", tunWin["interface_name"])
	}
}

func TestBuildSingBoxClientConfigGlobalModeHasNoSmartSplitRules(t *testing.T) {
	node := &model.Node{NodeUID: "node-hk-01", Host: "38.47.123.203"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, SNI: "www.microsoft.com", RealityPubKey: "pub", RealityShortID: "01"},
	}
	raw, err := buildSingBoxClientConfigForPlatform(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "global", "system_proxy", 17890, "windows")
	if err != nil {
		t.Fatalf("global config: %v", err)
	}
	var cfg map[string]any
	_ = json.Unmarshal(raw, &cfg)
	route := cfg["route"].(map[string]any)
	if _, hasRuleSet := route["rule_set"]; hasRuleSet {
		t.Fatalf("global mode should not attach smart rule_set")
	}
	if route["final"] != "proxy" {
		t.Fatalf("global mode expected final=proxy, got %v", route["final"])
	}
	dns := cfg["dns"].(map[string]any)
	if dns["final"] != "remote-dns" {
		t.Fatalf("global mode expected dns.final=remote-dns, got %v", dns["final"])
	}
}

func TestBuildSingBoxClientConfigPassesRealSingBoxCheck(t *testing.T) {
	// Locate bundled sing-box binary in the repository if available on this host.
	candidates := []string{
		filepath.Join("..", "..", "..", "..", "apps", "client-flutter", "build", "windows", "x64", "runner", "Release", "sing-box.exe"),
		filepath.Join("..", "..", "..", "..", "tmp", "sing-box-slim-win.exe"),
	}
	singBoxBin := ""
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			singBoxBin = c
			break
		}
	}
	if singBoxBin == "" {
		if p, err := exec.LookPath("sing-box"); err == nil {
			singBoxBin = p
		}
	}
	if singBoxBin == "" {
		t.Skip("sing-box binary not found on this host")
	}

	node := &model.Node{NodeUID: "node-hk-01", Host: "38.47.123.203"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, SNI: "www.microsoft.com", RealityPubKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", RealityShortID: "01"},
		{Priority: 2, Protocol: "hysteria2", Port: 1443, SNI: "38.47.123.203", Insecure: true},
	}

	combos := []struct {
		routing  string
		proxy    string
		platform string
	}{
		{"smart", "system_proxy", "windows"},
		{"smart", "tun", "windows"},
		{"smart", "tun", "macos"},
		{"smart", "tun", "ios"},
		{"global", "system_proxy", "windows"},
		{"global", "tun", "windows"},
	}

	tmpDir := t.TempDir()
	for _, tc := range combos {
		raw, err := buildSingBoxClientConfigForPlatform(node, eps, "11111111-1111-1111-1111-111111111111", "pw", tc.routing, tc.proxy, 17890, tc.platform)
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		p := filepath.Join(tmpDir, tc.routing+"_"+tc.proxy+"_"+tc.platform+".json")
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatalf("write config: %v", err)
		}
		out, err := exec.Command(singBoxBin, "check", "-c", p).CombinedOutput()
		if err != nil {
			t.Fatalf("sing-box check failed for %+v: %v\n%s", tc, err, string(out))
		}
		if strings.Contains(string(out), "WARN") || strings.Contains(string(out), "deprecated") {
			t.Fatalf("sing-box check emitted warnings for %+v:\n%s", tc, string(out))
		}
	}
}
