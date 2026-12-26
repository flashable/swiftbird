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
}
