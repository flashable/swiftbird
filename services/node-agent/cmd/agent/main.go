package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/node-agent/internal/agent"
)

func main() {
	hbSec := 5
	if raw := strings.TrimSpace(os.Getenv("HEARTBEAT_INTERVAL_SEC")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 2 && n <= 60 {
			hbSec = n
		}
	}
	cfg := agent.Config{
		ControlPlaneURL:   strings.TrimRight(getEnv("CONTROL_PLANE_URL", "http://127.0.0.1:8088"), "/"),
		NodeUID:           getEnv("NODE_UID", "node-local-dev-01"),
		AgentSecret:       getEnv("NODE_AGENT_SHARED_SECRET", "dev-only-node-agent-secret-change-me"),
		HeartbeatInterval: time.Duration(hbSec) * time.Second,
		SingBoxBin:        getEnv("SING_BOX_BIN", "sing-box"),
		RealityPrivKey:    getEnv("REALITY_PRIVATE_KEY", "REPLACE_WITH_NODE_REALITY_PRIVATE_KEY"),
		TLSCertPath:       getEnv("TLS_CERT_PATH", ""),
		TLSKeyPath:        getEnv("TLS_KEY_PATH", ""),
		RelayConfigPath:   getEnv("RELAY_CONFIG_PATH", ""),
		DryRun:            getEnv("NODE_AGENT_DRY_RUN", "true") == "true",
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	runner := agent.NewRunner(cfg)
	if err := runner.Run(ctx); err != nil {
		log.Fatalf("node-agent exited with error: %v", err)
	}
}

func getEnv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
