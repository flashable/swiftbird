package service

import (
	"encoding/json"
	"testing"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func TestBuildSingBoxClientConfigHysteria2Insecure(t *testing.T) {
	node := &model.Node{NodeUID: "node-test-hy2", Host: "136.67.49.192"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "hysteria2", Port: 1443, SNI: "136.67.49.192", ObfsPassword: "obfs", Insecure: true},
		{Priority: 2, Protocol: "hysteria2", Port: 2443, SNI: "edge.example.com", Insecure: false},
	}
	raw, err := buildSingBoxClientConfig(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "system", 17890)
	if err != nil {
		t.Fatalf("buildSingBoxClientConfig: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	outbounds := cfg["outbounds"].([]any)
	hy1 := outbounds[1].(map[string]any)
	tls1 := hy1["tls"].(map[string]any)
	if tls1["insecure"] != true {
		t.Fatalf("expected insecure=true on canary endpoint, got %v", tls1)
	}
	hy2 := outbounds[2].(map[string]any)
	tls2 := hy2["tls"].(map[string]any)
	if _, exists := tls2["insecure"]; exists {
		t.Fatalf("expected insecure omitted when false, got %v", tls2)
	}
	group := outbounds[0].(map[string]any)
	if group["type"] != "urltest" || group["interval"] != "30s" || group["tolerance"] != float64(50) {
		t.Fatalf("unexpected urltest config: %v", group)
	}
}

func TestBuildSingBoxClientConfigVlessXudpAndMixedTun(t *testing.T) {
	node := &model.Node{NodeUID: "node-test-vless", Host: "34.94.120.34"}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, SNI: "www.microsoft.com", RealityPubKey: "pub", RealityShortID: "01"},
	}
	raw, err := buildSingBoxClientConfig(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "tun", 17890)
	if err != nil {
		t.Fatalf("buildSingBoxClientConfig: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	inbounds := cfg["inbounds"].([]any)
	tun := inbounds[1].(map[string]any)
	if tun["stack"] != "mixed" {
		t.Fatalf("expected tun stack=mixed, got %v", tun["stack"])
	}
	outbounds := cfg["outbounds"].([]any)
	vl := outbounds[1].(map[string]any)
	if vl["packet_encoding"] != "xudp" {
		t.Fatalf("expected packet_encoding=xudp, got %v", vl["packet_encoding"])
	}
}

func TestBuildSingBoxClientConfigClientRelayOverride(t *testing.T) {
	node := &model.Node{NodeUID: "node-sg-gcp-01", Host: "34.2.143.180", ProbePort: 443}
	eps := []store.ProtocolEndpoint{
		{Priority: 1, Protocol: "vless_reality", Port: 443, ClientHost: "38.47.123.203", ClientPort: 8443, SNI: "www.microsoft.com", RealityPubKey: "pub", RealityShortID: "01"},
		{Priority: 2, Protocol: "hysteria2", Port: 1443, ClientHost: "38.47.123.203", ClientPort: 9443, SNI: "34.2.143.180", Insecure: true},
	}
	b, _ := json.Marshal(eps)
	node.EndpointsJSON = string(b)

	pub := toPublicNode(node, "办公专线")
	if pub.ProbeHost != "38.47.123.203" || pub.ProbePort != 8443 {
		t.Fatalf("expected probe override 38.47.123.203:8443, got %s:%d", pub.ProbeHost, pub.ProbePort)
	}
	raw, err := buildSingBoxClientConfig(node, eps, "11111111-1111-1111-1111-111111111111", "pw", "smart", "system_proxy", 17890)
	if err != nil {
		t.Fatalf("buildSingBoxClientConfig: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	obs := cfg["outbounds"].([]any)
	vl := obs[1].(map[string]any)
	hy := obs[2].(map[string]any)
	if vl["server"] != "38.47.123.203" || int(vl["server_port"].(float64)) != 8443 {
		t.Fatalf("unexpected vless relay target: %v:%v", vl["server"], vl["server_port"])
	}
	if hy["server"] != "38.47.123.203" || int(hy["server_port"].(float64)) != 9443 {
		t.Fatalf("unexpected hysteria2 relay target: %v:%v", hy["server"], hy["server_port"])
	}
}
