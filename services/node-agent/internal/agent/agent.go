package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	ControlPlaneURL   string
	NodeUID           string
	AgentSecret       string
	HeartbeatInterval time.Duration
	SingBoxBin        string
	RealityPrivKey    string
	TLSCertPath       string
	TLSKeyPath        string
	RelayConfigPath   string
	DryRun            bool
}

// RelayConfig lets an APAC entry node (e.g. Hong Kong CN2) forward selected overseas/AI
// domains through a clean backend exit node (e.g. Japan/Singapore/US) without altering
// audit-block rules or exposing relay credentials to clients.
type RelayConfig struct {
	Outbounds []map[string]any `json:"outbounds"`
	Rules     []map[string]any `json:"rules"`
}

func loadRelayConfig(path string) (*RelayConfig, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var rc RelayConfig
	if err := json.Unmarshal(raw, &rc); err != nil {
		return nil, err
	}
	return &rc, nil
}

type EphemeralCredential struct {
	SessionID string    `json:"session_id"`
	UserID    uint      `json:"user_id"`
	DeviceUID string    `json:"device_uid"`
	NodeUID   string    `json:"node_uid"`
	UUID      string    `json:"uuid"`
	Password  string    `json:"password"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ProtocolEndpoint struct {
	Priority       int    `json:"priority"`
	Protocol       string `json:"protocol"`
	Port           int    `json:"port"`
	SNI            string `json:"sni,omitempty"`
	RealityPubKey  string `json:"reality_pub_key,omitempty"`
	RealityShortID string `json:"reality_short_id,omitempty"`
	WSPath         string `json:"ws_path,omitempty"`
	ObfsPassword   string `json:"obfs_password,omitempty"`
}

type AuditRule struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	PatternType string `json:"pattern_type"`
	Pattern     string `json:"pattern"`
	Action      string `json:"action"`
}

type HeartbeatResponse struct {
	NodeUID           string                `json:"node_uid"`
	EndpointsJSON     string                `json:"endpoints_json"`
	ActiveCredentials []EphemeralCredential `json:"active_credentials"`
	KickSessionIDs    []string              `json:"kick_session_ids"`
	AuditRules        []AuditRule           `json:"audit_rules"`
	ServerTime        int64                 `json:"server_time"`
}

type TrafficRecord struct {
	UserID        uint  `json:"user_id"`
	UploadBytes   int64 `json:"upload_bytes"`
	DownloadBytes int64 `json:"download_bytes"`
}

type connTrafficSnapshot struct {
	userID uint
	up     int64
	down   int64
}

type Runner struct {
	cfg            Config
	client         *http.Client
	mu             sync.Mutex
	lastConfigHash    string
	activeSessions    map[string]EphemeralCredential
	connSeen          map[string]connTrafficSnapshot
	clashAPIAddr      string
	cmd               *exec.Cmd
	cmdExited         chan struct{}
	emptyConfirmCount int
	lastReloadAt      time.Time
	pendingReload     bool
	pendingConfig     []byte
}

func NewRunner(cfg Config) *Runner {
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 5 * time.Second
	}
	return &Runner{
		cfg:            cfg,
		client:         &http.Client{Timeout: 8 * time.Second},
		activeSessions: make(map[string]EphemeralCredential),
		connSeen:       make(map[string]connTrafficSnapshot),
		clashAPIAddr:   "http://127.0.0.1:9090",
	}
}

func (r *Runner) Run(ctx context.Context) error {
	log.Printf("[node-agent] starting node=%s control_plane=%s dry_run=%v",
		r.cfg.NodeUID, r.cfg.ControlPlaneURL, r.cfg.DryRun)

	if err := r.SyncOnce(ctx); err != nil {
		log.Printf("[node-agent] initial sync warning: %v", err)
	}

	ticker := time.NewTicker(r.cfg.HeartbeatInterval)
	defer ticker.Stop()
	defer r.stopSingBox()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[node-agent] shutting down node=%s", r.cfg.NodeUID)
			return nil
		case <-ticker.C:
			if err := r.SyncOnce(ctx); err != nil {
				log.Printf("[node-agent] heartbeat error: %v", err)
			}
		}
	}
}

func (r *Runner) SyncOnce(ctx context.Context) error {
	// Flush live traffic deltas before heartbeat & potential sing-box reload
	if !r.cfg.DryRun {
		r.collectAndReportTraffic(ctx)
	}

	r.mu.Lock()
	onlineCount := len(r.activeSessions)
	r.mu.Unlock()

	payload := map[string]any{
		"node_uid":     r.cfg.NodeUID,
		"load_percent": min(100, 10+onlineCount*2),
		"online_users": onlineCount,
		"health_score": 98,
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.cfg.ControlPlaneURL+"/api/v1/agent/heartbeat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Token", r.cfg.AgentSecret)

	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("heartbeat HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var hb HeartbeatResponse
	if err := json.NewDecoder(resp.Body).Decode(&hb); err != nil {
		return fmt.Errorf("decode heartbeat response: %w", err)
	}

	if len(hb.KickSessionIDs) > 0 {
		log.Printf("[node-agent] kicking %d revoked sessions: %v", len(hb.KickSessionIDs), hb.KickSessionIDs)
	}

	tlsCertPath, tlsKeyPath := r.cfg.TLSCertPath, r.cfg.TLSKeyPath
	if !r.cfg.DryRun && (tlsCertPath != "" || tlsKeyPath != "") {
		if _, err := os.Stat(tlsCertPath); err != nil {
			log.Printf("[node-agent] hysteria2 disabled: TLS cert missing (%s): %v", tlsCertPath, err)
			tlsCertPath, tlsKeyPath = "", ""
		} else if _, err := os.Stat(tlsKeyPath); err != nil {
			log.Printf("[node-agent] hysteria2 disabled: TLS key missing (%s): %v", tlsKeyPath, err)
			tlsCertPath, tlsKeyPath = "", ""
		}
	}

	var relayCfg *RelayConfig
	if r.cfg.RelayConfigPath != "" {
		var rerr error
		relayCfg, rerr = loadRelayConfig(r.cfg.RelayConfigPath)
		if rerr != nil {
			log.Printf("[node-agent] relay config ignored (%s): %v", r.cfg.RelayConfigPath, rerr)
			relayCfg = nil
		}
	}

	serverCfgBytes, err := BuildSingBoxServerConfigWithRelay(hb.EndpointsJSON, hb.ActiveCredentials, hb.AuditRules, r.cfg.RealityPrivKey, tlsCertPath, tlsKeyPath, relayCfg)
	if err != nil {
		return fmt.Errorf("build sing-box server config: %w", err)
	}

	sum := sha256.Sum256(serverCfgBytes)
	hash := hex.EncodeToString(sum[:])

	r.mu.Lock()
	prevActiveCount := len(r.activeSessions)
	coreDead := r.cmd == nil
	if r.cmdExited != nil {
		select {
		case <-r.cmdExited:
			coreDead = true
			r.cmd = nil
			r.cmdExited = nil
		default:
		}
	}
	// Guard against transient empty active_credentials responses wiping all live users on a node.
	if len(hb.ActiveCredentials) == 0 && prevActiveCount > 0 && len(hb.KickSessionIDs) == 0 && !coreDead {
		r.emptyConfirmCount++
		if r.emptyConfirmCount < 2 {
			log.Printf("[node-agent] deferring empty credential reload (%d/2) to protect %d active sessions", r.emptyConfirmCount, prevActiveCount)
			r.mu.Unlock()
			return nil
		}
	} else {
		r.emptyConfirmCount = 0
	}

	nextSessions := make(map[string]EphemeralCredential, len(hb.ActiveCredentials))
	for _, c := range hb.ActiveCredentials {
		nextSessions[c.SessionID] = c
	}
	r.activeSessions = nextSessions
	hashChanged := hash != r.lastConfigHash
	hasKicks := len(hb.KickSessionIDs) > 0
	if hashChanged {
		r.pendingConfig = serverCfgBytes
		r.pendingReload = true
		r.lastConfigHash = hash
	}
	// Debounce non-urgent restarts so rapid join/leave churn never keeps killing every user's connections.
	const minReloadGap = 6 * time.Second
	dueDebounce := r.pendingReload && (r.lastReloadAt.IsZero() || time.Since(r.lastReloadAt) >= minReloadGap)
	shouldReload := coreDead || hasKicks || dueDebounce
	cfgToApply := serverCfgBytes
	if shouldReload && r.pendingReload && len(r.pendingConfig) > 0 {
		cfgToApply = r.pendingConfig
	}
	if !shouldReload && r.pendingReload {
		log.Printf("[node-agent] coalescing config reload (active_creds=%d, pending hash=%s)", len(hb.ActiveCredentials), hash[:12])
	}
	r.mu.Unlock()

	if shouldReload {
		if !r.cfg.DryRun && r.cmd != nil {
			r.collectAndReportTraffic(ctx)
		}
		log.Printf("[node-agent] config updated (active_creds=%d, hash=%s, kicks=%d, core_dead=%v)", len(hb.ActiveCredentials), hash[:12], len(hb.KickSessionIDs), coreDead)
		if err := r.reloadSingBox(ctx, cfgToApply); err != nil {
			log.Printf("[node-agent] sing-box reload warning: %v", err)
		} else {
			r.mu.Lock()
			r.lastReloadAt = time.Now()
			r.pendingReload = false
			r.pendingConfig = nil
			r.mu.Unlock()
		}
	}
	return nil
}

func parseUserIDFromName(name string) uint {
	if !strings.HasPrefix(name, "u") {
		return 0
	}
	rest := name[1:]
	if idx := strings.IndexByte(rest, ':'); idx > 0 {
		rest = rest[:idx]
	}
	uid, err := strconv.ParseUint(rest, 10, 64)
	if err != nil {
		return 0
	}
	return uint(uid)
}

func (r *Runner) collectAndReportTraffic(ctx context.Context) {
	if r.clashAPIAddr == "" {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, r.clashAPIAddr+"/connections", nil)
	if err != nil {
		return
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var payload struct {
		Connections []struct {
			ID       string `json:"id"`
			Upload   int64  `json:"upload"`
			Download int64  `json:"download"`
			Metadata struct {
				User string `json:"user"`
			} `json:"metadata"`
		} `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return
	}

	r.mu.Lock()
	// Attribute cleanly when metadata.user is absent and all active sessions belong to the same user.
	var soleUserID uint
	distinctUsers := make(map[uint]struct{}, len(r.activeSessions))
	for _, c := range r.activeSessions {
		distinctUsers[c.UserID] = struct{}{}
		soleUserID = c.UserID
	}
	if len(distinctUsers) != 1 {
		soleUserID = 0
	}
	nextSeen := make(map[string]connTrafficSnapshot, len(payload.Connections))
	deltas := make(map[uint]*TrafficRecord)

	for _, conn := range payload.Connections {
		if conn.ID == "" {
			continue
		}
		uid := parseUserIDFromName(conn.Metadata.User)
		if uid == 0 {
			uid = soleUserID
		}
		if uid == 0 {
			continue
		}
		prev, ok := r.connSeen[conn.ID]
		upDelta := conn.Upload
		downDelta := conn.Download
		if ok {
			upDelta = conn.Upload - prev.up
			downDelta = conn.Download - prev.down
			if upDelta < 0 {
				upDelta = conn.Upload
			}
			if downDelta < 0 {
				downDelta = conn.Download
			}
		}
		nextSeen[conn.ID] = connTrafficSnapshot{userID: uid, up: conn.Upload, down: conn.Download}
		if upDelta > 0 || downDelta > 0 {
			rec := deltas[uid]
			if rec == nil {
				rec = &TrafficRecord{UserID: uid}
				deltas[uid] = rec
			}
			rec.UploadBytes += upDelta
			rec.DownloadBytes += downDelta
		}
	}
	r.connSeen = nextSeen
	r.mu.Unlock()

	if len(deltas) == 0 {
		return
	}
	records := make([]TrafficRecord, 0, len(deltas))
	for _, rec := range deltas {
		records = append(records, *rec)
	}
	if err := r.ReportTraffic(ctx, records); err != nil {
		log.Printf("[node-agent] traffic report error: %v", err)
		return
	}
	for _, rec := range records {
		log.Printf("[node-agent] traffic reported: user=%d up=%dB down=%dB", rec.UserID, rec.UploadBytes, rec.DownloadBytes)
	}
}

func (r *Runner) ReportTraffic(ctx context.Context, records []TrafficRecord) error {
	if len(records) == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]any{
		"node_uid": r.cfg.NodeUID,
		"records":  records,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.cfg.ControlPlaneURL+"/api/v1/agent/traffic", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Token", r.cfg.AgentSecret)

	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("traffic report HTTP %d", resp.StatusCode)
	}
	return nil
}

func (r *Runner) reloadSingBox(ctx context.Context, cfgBytes []byte) error {
	if r.cfg.DryRun || r.cfg.SingBoxBin == "" {
		return nil
	}
	if _, err := exec.LookPath(r.cfg.SingBoxBin); err != nil {
		return fmt.Errorf("sing-box binary %q not found (running in dry-run sync mode)", r.cfg.SingBoxBin)
	}
	// Validate candidate config before tearing down the currently serving sing-box process.
	checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
	checkCmd := exec.CommandContext(checkCtx, r.cfg.SingBoxBin, "check", "-c", "stdin")
	checkCmd.Stdin = bytes.NewReader(cfgBytes)
	var checkOut bytes.Buffer
	checkCmd.Stdout = &checkOut
	checkCmd.Stderr = &checkOut
	checkErr := checkCmd.Run()
	checkCancel()
	if checkErr != nil {
		return fmt.Errorf("sing-box config check failed (keeping previous process): %v: %s", checkErr, strings.TrimSpace(checkOut.String()))
	}

	r.stopSingBox()

	cmd := exec.CommandContext(ctx, r.cfg.SingBoxBin, "run", "-c", "stdin")
	cmd.Stdin = bytes.NewReader(cfgBytes)
	var stderrBuf tailBuffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() {
		err := cmd.Wait()
		if err != nil && ctx.Err() == nil {
			if msg := strings.TrimSpace(stderrBuf.String()); msg != "" {
				log.Printf("[node-agent] sing-box exited (%v): %s", err, msg)
			}
		}
		close(exited)
	}()
	r.mu.Lock()
	r.cmd = cmd
	r.cmdExited = exited
	r.mu.Unlock()
	return nil
}

type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	const maxLen = 4096
	if b.buf.Len()+len(p) > maxLen {
		b.buf.Reset()
	}
	if len(p) > maxLen {
		p = p[len(p)-maxLen:]
	}
	return b.buf.Write(p)
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (r *Runner) stopSingBox() {
	r.mu.Lock()
	cmd := r.cmd
	exited := r.cmdExited
	r.cmd = nil
	r.cmdExited = nil
	r.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		if exited != nil {
			select {
			case <-exited:
				return
			case <-time.After(1 * time.Second):
			}
		}
		_ = cmd.Process.Kill()
		if exited != nil {
			select {
			case <-exited:
			case <-time.After(2 * time.Second):
			}
		} else {
			_ = cmd.Wait()
		}
	}
}

// BuildSingBoxServerConfig builds an in-memory sing-box server configuration
// binding only active ephemeral credentials and live audit rules.
// Hysteria2 inbounds are omitted unless BuildSingBoxServerConfigWithTLS is given cert/key paths.
func BuildSingBoxServerConfig(endpointsJSON string, creds []EphemeralCredential, rules []AuditRule, realityPrivKey string) ([]byte, error) {
	return BuildSingBoxServerConfigWithTLS(endpointsJSON, creds, rules, realityPrivKey, "", "")
}

// BuildSingBoxServerConfigWithTLS builds an in-memory sing-box server configuration,
// enabling Hysteria2 UDP inbounds when valid TLS certificate and key paths are provided.
func BuildSingBoxServerConfigWithTLS(endpointsJSON string, creds []EphemeralCredential, rules []AuditRule, realityPrivKey, tlsCertPath, tlsKeyPath string) ([]byte, error) {
	return BuildSingBoxServerConfigWithRelay(endpointsJSON, creds, rules, realityPrivKey, tlsCertPath, tlsKeyPath, nil)
}

// BuildSingBoxServerConfigWithRelay builds an in-memory sing-box server configuration
// with optional relay outbounds/rules appended AFTER audit block rules.
func BuildSingBoxServerConfigWithRelay(endpointsJSON string, creds []EphemeralCredential, rules []AuditRule, realityPrivKey, tlsCertPath, tlsKeyPath string, relay *RelayConfig) ([]byte, error) {
	var endpoints []ProtocolEndpoint
	if err := json.Unmarshal([]byte(endpointsJSON), &endpoints); err != nil {
		return nil, err
	}

	sortedCreds := make([]EphemeralCredential, len(creds))
	copy(sortedCreds, creds)
	sort.Slice(sortedCreds, func(i, j int) bool {
		return sortedCreds[i].SessionID < sortedCreds[j].SessionID
	})

	vlessUsers := make([]map[string]any, 0, len(sortedCreds))
	hy2Users := make([]map[string]any, 0, len(sortedCreds))
	for _, c := range sortedCreds {
		userName := fmt.Sprintf("u%d:%s", c.UserID, c.SessionID)
		vlessUsers = append(vlessUsers, map[string]any{
			"name": userName,
			"uuid": c.UUID,
			"flow": "xtls-rprx-vision",
		})
		if c.Password != "" {
			hy2Users = append(hy2Users, map[string]any{
				"name":     userName,
				"password": c.Password,
			})
		}
	}

	inbounds := make([]map[string]any, 0, len(endpoints))
	usedTCPPorts := make(map[int]bool, len(endpoints))
	usedUDPPorts := make(map[int]bool, len(endpoints))
	for idx, ep := range endpoints {
		tag := fmt.Sprintf("in-%d-%s", idx+1, ep.Protocol)
		switch ep.Protocol {
		case "vless_reality":
			if ep.Port <= 0 || usedTCPPorts[ep.Port] || realityPrivKey == "" || realityPrivKey == "REPLACE_WITH_NODE_REALITY_PRIVATE_KEY" {
				continue
			}
			usedTCPPorts[ep.Port] = true
			inbounds = append(inbounds, map[string]any{
				"type":        "vless",
				"tag":         tag,
				"listen":      "::",
				"listen_port": ep.Port,
				"users":       vlessUsers,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": ep.SNI,
					"reality": map[string]any{
						"enabled": true,
						"handshake": map[string]any{
							"server":      ep.SNI,
							"server_port": 443,
						},
						"private_key": realityPrivKey,
						"short_id":    []string{ep.RealityShortID},
					},
				},
			})
		case "hysteria2":
			if ep.Port <= 0 || usedUDPPorts[ep.Port] || tlsCertPath == "" || tlsKeyPath == "" {
				continue
			}
			usedUDPPorts[ep.Port] = true
			tlsCfg := map[string]any{
				"enabled":          true,
				"certificate_path": tlsCertPath,
				"key_path":         tlsKeyPath,
			}
			if ep.SNI != "" {
				tlsCfg["server_name"] = ep.SNI
			}
			hy := map[string]any{
				"type":        "hysteria2",
				"tag":         tag,
				"listen":      "::",
				"listen_port": ep.Port,
				"users":       hy2Users,
				"tls":         tlsCfg,
			}
			if ep.ObfsPassword != "" {
				hy["obfs"] = map[string]any{
					"type":     "salamander",
					"password": ep.ObfsPassword,
				}
			}
			inbounds = append(inbounds, hy)
		case "vless_ws_cdn":
			if ep.Port <= 0 || usedTCPPorts[ep.Port] {
				continue
			}
			usedTCPPorts[ep.Port] = true
			wsUsers := make([]map[string]any, 0, len(creds))
			for _, c := range creds {
				wsUsers = append(wsUsers, map[string]any{
					"name": fmt.Sprintf("u%d:%s", c.UserID, c.SessionID),
					"uuid": c.UUID,
				})
			}
			inbounds = append(inbounds, map[string]any{
				"type":        "vless",
				"tag":         tag,
				"listen":      "::",
				"listen_port": ep.Port,
				"users":       wsUsers,
				"transport": map[string]any{
					"type": "ws",
					"path": ep.WSPath,
				},
			})
		}
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].ID < rules[j].ID
	})
	routeRules := []map[string]any{
		{"action": "sniff"},
	}
	for _, ar := range rules {
		switch ar.PatternType {
		case "protocol":
			routeRules = append(routeRules, map[string]any{"protocol": []string{ar.Pattern}, "outbound": "block"})
		case "domain_suffix":
			routeRules = append(routeRules, map[string]any{"domain_suffix": []string{ar.Pattern}, "outbound": "block"})
		case "ip_cidr":
			routeRules = append(routeRules, map[string]any{"ip_cidr": []string{ar.Pattern}, "outbound": "block"})
		case "port":
			var p int
			if _, err := fmt.Sscanf(ar.Pattern, "%d", &p); err == nil && p > 0 {
				routeRules = append(routeRules, map[string]any{"port": []int{p}, "outbound": "block"})
			}
		}
	}

	outbounds := []map[string]any{
		{"type": "direct", "tag": "direct"},
		{"type": "block", "tag": "block"},
	}
	if relay != nil {
		if len(relay.Rules) > 0 {
			routeRules = append(routeRules, relay.Rules...)
		}
		if len(relay.Outbounds) > 0 {
			outbounds = append(outbounds, relay.Outbounds...)
		}
	}

	cfg := map[string]any{
		"log": map[string]any{"level": "warn", "timestamp": true},
		"experimental": map[string]any{
			"clash_api": map[string]any{
				"external_controller": "127.0.0.1:9090",
			},
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"rules": routeRules,
			"final": "direct",
		},
	}
	return json.Marshal(cfg)
}
