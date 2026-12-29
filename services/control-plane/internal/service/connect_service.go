package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/crypto"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

var (
	ErrSubscriptionInactive = errors.New("订阅已过期或未激活")
	ErrTrafficExhausted     = errors.New("本月流量配额已用尽")
	ErrDeviceLimitExceeded  = errors.New("同时在线设备数已达上限")
	ErrNodeUnavailable      = errors.New("所选节点暂不可用")
)

type PublicNode struct {
	ID                uint     `json:"id"`
	NodeUID           string   `json:"node_uid"`
	GroupID           uint     `json:"group_id"`
	GroupName         string   `json:"group_name"`
	Name              string   `json:"name"`
	CountryCode       string   `json:"country_code"`
	Region            string   `json:"region"`
	RouteType         string   `json:"route_type"`
	UDPFullCone       bool     `json:"udp_full_cone"`
	SceneTags         []string `json:"scene_tags"`
	ProbeHost         string   `json:"probe_host"`
	ProbePort         int      `json:"probe_port"`
	TrafficMultiplier float64  `json:"traffic_multiplier"`
	HealthScore       int      `json:"health_score"`
	LoadPercent       int      `json:"load_percent"`
	Status            string   `json:"status"`
}

type AcquireRequest struct {
	NodeUID            string `json:"node_uid"` // empty or "auto" => smart pick highest health
	SceneTag           string `json:"scene_tag"`
	RoutingMode        string `json:"routing_mode"` // smart | global
	ProxyMode          string `json:"proxy_mode"`   // system_proxy | tun
	DeviceUID          string `json:"device_uid" binding:"required"`
	DeviceName         string `json:"device_name"`
	Platform           string `json:"platform"`
	ClientEphemeralPub string `json:"client_ephemeral_pub" binding:"required"`
	LocalMixedPort     int    `json:"local_mixed_port"`
}

type AcquireResult struct {
	SessionID          string           `json:"session_id"`
	Node               PublicNode       `json:"node"`
	RoutingMode        string           `json:"routing_mode"`
	ProxyMode          string           `json:"proxy_mode"`
	Envelope           *crypto.Envelope `json:"envelope"`
	HeartbeatIntervalS int              `json:"heartbeat_interval_s"`
}

type DeviceLimitError struct {
	MaxDevices     int                   `json:"max_devices"`
	OnlineSessions []store.OnlineSession `json:"online_sessions"`
}

func (e *DeviceLimitError) Error() string { return ErrDeviceLimitExceeded.Error() }

type ConnectService struct {
	db     *gorm.DB
	state  store.StateStore
	signer *crypto.Signer
}

func NewConnectService(db *gorm.DB, state store.StateStore, signer *crypto.Signer) *ConnectService {
	return &ConnectService{db: db, state: state, signer: signer}
}

func (s *ConnectService) SigningPublicKeyBase64() string {
	return s.signer.PublicKeyBase64()
}

func (s *ConnectService) ListPublicNodes(sceneTag string) ([]PublicNode, error) {
	var groups []model.NodeGroup
	_ = s.db.Order("sort_order asc").Find(&groups).Error
	groupMap := make(map[uint]string, len(groups))
	for _, g := range groups {
		groupMap[g.ID] = g.Name
	}

	var nodes []model.Node
	if err := s.db.Where("status IN ?", []string{"online", "degraded"}).Find(&nodes).Error; err != nil {
		return nil, err
	}

	out := make([]PublicNode, 0, len(nodes))
	for _, n := range nodes {
		tags := splitTags(n.SceneTags)
		if sceneTag != "" && sceneTag != "smart" && !containsTag(tags, sceneTag) {
			continue
		}
		out = append(out, toPublicNode(&n, groupMap[n.GroupID]))
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Status == "online") != (out[j].Status == "online") {
			return out[i].Status == "online"
		}
		if out[i].HealthScore != out[j].HealthScore {
			return out[i].HealthScore > out[j].HealthScore
		}
		return out[i].LoadPercent < out[j].LoadPercent
	})
	return out, nil
}

func (s *ConnectService) AcquireConnection(ctx context.Context, userID uint, req AcquireRequest, clientIP string) (*AcquireResult, error) {
	var sub model.Subscription
	if err := s.db.Where("user_id = ?", userID).First(&sub).Error; err != nil {
		return nil, ErrSubscriptionInactive
	}
	now := time.Now().UTC()
	if sub.Status == "trial" && sub.TrafficQuotaBytes > 0 {
		if sub.TrafficUsedBytes >= sub.TrafficQuotaBytes {
			return nil, ErrTrafficExhausted
		}
	} else {
		if sub.Status != "active" && sub.Status != "trial" {
			return nil, ErrSubscriptionInactive
		}
		if now.After(sub.ExpireAt) {
			return nil, ErrSubscriptionInactive
		}
		if sub.TrafficQuotaBytes > 0 && sub.TrafficUsedBytes >= sub.TrafficQuotaBytes {
			return nil, ErrTrafficExhausted
		}
	}

	// Enforce concurrent device limit in StateStore: auto-evict oldest login(s) (VPN + JWT).
	online, err := s.state.GetUserOnlineSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	var existing *store.OnlineSession
	others := make([]store.OnlineSession, 0, len(online))
	for i := range online {
		if online[i].DeviceUID == req.DeviceUID {
			existing = &online[i]
		} else {
			others = append(others, online[i])
		}
	}
	if existing == nil && len(others) >= sub.MaxDevices {
		loginTimes := make(map[string]time.Time, len(others))
		var devs []model.UserDevice
		_ = s.db.Where("user_id = ?", userID).Find(&devs).Error
		for _, d := range devs {
			if !d.LoginAt.IsZero() {
				loginTimes[d.DeviceUID] = d.LoginAt
			} else {
				loginTimes[d.DeviceUID] = d.LastActiveAt
			}
		}
		sort.Slice(others, func(i, j int) bool {
			ti := loginTimes[others[i].DeviceUID]
			if ti.IsZero() {
				ti = others[i].ConnectedAt
			}
			tj := loginTimes[others[j].DeviceUID]
			if tj.IsZero() {
				tj = others[j].ConnectedAt
			}
			if !ti.Equal(tj) {
				return ti.Before(tj)
			}
			return others[i].ConnectedAt.Before(others[j].ConnectedAt)
		})
		evictCount := len(others) - sub.MaxDevices + 1
		for i := 0; i < evictCount; i++ {
			victim := others[i]
			_, _ = s.state.RemoveOnlineSession(ctx, userID, victim.DeviceUID)
			_ = s.state.RevokeCredentialBySession(ctx, victim.NodeUID, victim.SessionID)
			_ = s.state.QueueNodeKick(ctx, victim.NodeUID, victim.SessionID)
			_ = s.db.Model(&model.UserDevice{}).
				Where("user_id = ? AND device_uid = ?", userID, victim.DeviceUID).
				Updates(map[string]any{"revoked": true, "auth_token_id": ""}).Error
		}
	}

	// Pick target node (explicit or smart auto-select)
	node, groupName, err := s.resolveTargetNode(req.NodeUID, req.SceneTag)
	if err != nil {
		return nil, err
	}

	// Reuse existing credentials for the same device on the target node when possible so
	// reconnects / app restarts / transient recovery do NOT force node-agent to kill and
	// restart sing-box for every other connected user on that node.
	var (
		sessionID     string
		ephemeralUUID string
		ephemeralPass string
	)
	if existing != nil && existing.NodeUID == node.NodeUID && existing.SessionID != "" {
		if creds, cerr := s.state.ListNodeActiveCredentials(ctx, node.NodeUID); cerr == nil {
			for _, c := range creds {
				if c.SessionID == existing.SessionID && c.DeviceUID == req.DeviceUID && c.UUID != "" && c.Password != "" {
					sessionID = c.SessionID
					ephemeralUUID = c.UUID
					ephemeralPass = c.Password
					break
				}
			}
		}
	}
	if sessionID == "" {
		if existing != nil {
			_ = s.state.RevokeCredentialBySession(ctx, existing.NodeUID, existing.SessionID)
			if existing.NodeUID != node.NodeUID {
				_ = s.state.QueueNodeKick(ctx, existing.NodeUID, existing.SessionID)
			}
		}
		sessionID = uuid.NewString()
		ephemeralUUID = uuid.NewString()
		ephemeralPass = strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
	}
	ttl := 24 * time.Hour

	routingMode := req.RoutingMode
	if routingMode != "global" {
		routingMode = "smart"
	}
	proxyMode := req.ProxyMode
	if proxyMode != "tun" {
		proxyMode = "system_proxy"
	}
	mixedPort := req.LocalMixedPort
	if mixedPort < 1024 || mixedPort > 65530 {
		mixedPort = 17890
	}

	var endpoints []store.ProtocolEndpoint
	if err := json.Unmarshal([]byte(node.EndpointsJSON), &endpoints); err != nil || len(endpoints) == 0 {
		return nil, ErrNodeUnavailable
	}
	sort.Slice(endpoints, func(i, j int) bool { return endpoints[i].Priority < endpoints[j].Priority })

	singboxPayload, err := buildSingBoxClientConfigForPlatform(node, endpoints, ephemeralUUID, ephemeralPass, routingMode, proxyMode, mixedPort, req.Platform)
	if err != nil {
		return nil, err
	}

	envelope, err := s.signer.Seal(req.ClientEphemeralPub, singboxPayload, ttl)
	if err != nil {
		return nil, fmt.Errorf("seal config envelope: %w", err)
	}

	// Persist online session + ephemeral node credential
	if err := s.state.SetOnlineSession(ctx, store.OnlineSession{
		SessionID:  sessionID,
		UserID:     userID,
		DeviceUID:  req.DeviceUID,
		DeviceName: req.DeviceName,
		Platform:   req.Platform,
		NodeUID:    node.NodeUID,
		ClientIP:   clientIP,
	}, ttl); err != nil {
		return nil, err
	}
	if err := s.state.StoreEphemeralCredential(ctx, store.EphemeralCredential{
		SessionID: sessionID,
		UserID:    userID,
		DeviceUID: req.DeviceUID,
		NodeUID:   node.NodeUID,
		UUID:      ephemeralUUID,
		Password:  ephemeralPass,
	}, ttl); err != nil {
		return nil, err
	}

	RecordNodeHourlyConnection(s.db, node)

	return &AcquireResult{
		SessionID:          sessionID,
		Node:               toPublicNode(node, groupName),
		RoutingMode:        routingMode,
		ProxyMode:          proxyMode,
		Envelope:           envelope,
		HeartbeatIntervalS: 60,
	}, nil
}

func (s *ConnectService) Heartbeat(ctx context.Context, userID uint, deviceUID, sessionID string) (bool, error) {
	sessions, err := s.state.GetUserOnlineSessions(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, sess := range sessions {
		if sess.DeviceUID == deviceUID && sess.SessionID == sessionID {
			ttl := 24 * time.Hour
			if err := s.state.SetOnlineSession(ctx, sess, ttl); err != nil {
				return false, err
			}
			// Also renew ephemeral cred TTL on node
			creds, _ := s.state.ListNodeActiveCredentials(ctx, sess.NodeUID)
			for _, c := range creds {
				if c.SessionID == sessionID {
					_ = s.state.StoreEphemeralCredential(ctx, c, ttl)
					break
				}
			}
			return true, nil
		}
	}
	return false, nil
}

func (s *ConnectService) DisconnectDevice(ctx context.Context, userID uint, deviceUID string) error {
	removed, err := s.state.RemoveOnlineSession(ctx, userID, deviceUID)
	if err != nil {
		return err
	}
	if removed != nil {
		_ = s.state.RevokeCredentialBySession(ctx, removed.NodeUID, removed.SessionID)
		_ = s.state.QueueNodeKick(ctx, removed.NodeUID, removed.SessionID)
	}
	return nil
}

func (s *ConnectService) resolveTargetNode(nodeUID, sceneTag string) (*model.Node, string, error) {
	var node model.Node
	if nodeUID != "" && nodeUID != "auto" {
		if err := s.db.Where("node_uid = ? AND status IN ?", nodeUID, []string{"online", "degraded"}).First(&node).Error; err != nil {
			return nil, "", ErrNodeUnavailable
		}
	} else {
		var nodes []model.Node
		if err := s.db.Where("status IN ?", []string{"online", "degraded"}).Find(&nodes).Error; err != nil || len(nodes) == 0 {
			return nil, "", ErrNodeUnavailable
		}
		var candidates []model.Node
		for _, n := range nodes {
			if sceneTag == "" || sceneTag == "smart" || containsTag(splitTags(n.SceneTags), sceneTag) {
				candidates = append(candidates, n)
			}
		}
		if len(candidates) == 0 {
			candidates = nodes
		}
		sort.Slice(candidates, func(i, j int) bool {
			if (candidates[i].Status == "online") != (candidates[j].Status == "online") {
				return candidates[i].Status == "online"
			}
			if candidates[i].HealthScore != candidates[j].HealthScore {
				return candidates[i].HealthScore > candidates[j].HealthScore
			}
			return candidates[i].LoadPercent < candidates[j].LoadPercent
		})
		node = candidates[0]
	}

	var group model.NodeGroup
	_ = s.db.First(&group, node.GroupID).Error
	return &node, group.Name, nil
}

// buildSingBoxClientConfig builds a clean sing-box 1.14+ JSON configuration with multi-protocol failover.
func buildSingBoxClientConfig(
	node *model.Node,
	endpoints []store.ProtocolEndpoint,
	ephemeralUUID, ephemeralPass, routingMode, proxyMode string,
	mixedPort int,
) ([]byte, error) {
	return buildSingBoxClientConfigForPlatform(node, endpoints, ephemeralUUID, ephemeralPass, routingMode, proxyMode, mixedPort, "")
}

func buildSingBoxClientConfigForPlatform(
	node *model.Node,
	endpoints []store.ProtocolEndpoint,
	ephemeralUUID, ephemeralPass, routingMode, proxyMode string,
	mixedPort int,
	platform string,
) ([]byte, error) {
	inbounds := []map[string]any{
		{
			"type":        "mixed",
			"tag":         "mixed-in",
			"listen":      "127.0.0.1",
			"listen_port": mixedPort,
		},
	}
	if proxyMode == "tun" {
		tunInbound := map[string]any{
			"type":                  "tun",
			"tag":                   "tun-in",
			"address":               []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
			"auto_route":            true,
			"strict_route":          true,
			"route_exclude_address": []string{"43.131.56.208/32"},
			"stack":                 "mixed",
		}
		// macOS/iOS BSD utun devices require kernel-assigned utunN names; fixed non-utun names fail on macOS.
		if !strings.EqualFold(platform, "macos") && !strings.EqualFold(platform, "ios") {
			tunInbound["interface_name"] = "swiftbird0"
		}
		inbounds = append(inbounds, tunInbound)
	}

	outbounds := make([]map[string]any, 0, len(endpoints)+4)
	proxyTags := make([]string, 0, len(endpoints))

	for idx, ep := range endpoints {
		tag := fmt.Sprintf("ep-%d-%s", idx+1, ep.Protocol)
		dialHost := node.Host
		if strings.TrimSpace(ep.ClientHost) != "" {
			dialHost = strings.TrimSpace(ep.ClientHost)
		}
		dialPort := ep.Port
		if ep.ClientPort > 0 {
			dialPort = ep.ClientPort
		}
		switch ep.Protocol {
		case "vless_reality":
			proxyTags = append(proxyTags, tag)
			outbounds = append(outbounds, map[string]any{
				"type":            "vless",
				"tag":             tag,
				"server":          dialHost,
				"server_port":     dialPort,
				"uuid":            ephemeralUUID,
				"flow":            "xtls-rprx-vision",
				"packet_encoding": "xudp",
				"tls": map[string]any{
					"enabled":     true,
					"server_name": ep.SNI,
					"utls": map[string]any{
						"enabled":     true,
						"fingerprint": "chrome",
					},
					"reality": map[string]any{
						"enabled":    true,
						"public_key": ep.RealityPubKey,
						"short_id":   ep.RealityShortID,
					},
				},
			})
		case "hysteria2":
			proxyTags = append(proxyTags, tag)
			tlsCfg := map[string]any{
				"enabled":     true,
				"server_name": ep.SNI,
			}
			if ep.Insecure {
				tlsCfg["insecure"] = true
			}
			hy := map[string]any{
				"type":        "hysteria2",
				"tag":         tag,
				"server":      dialHost,
				"server_port": dialPort,
				"password":    ephemeralPass,
				"tls":         tlsCfg,
			}
			if ep.ObfsPassword != "" {
				hy["obfs"] = map[string]any{
					"type":     "salamander",
					"password": ep.ObfsPassword,
				}
			}
			outbounds = append(outbounds, hy)
		case "vless_ws_cdn":
			proxyTags = append(proxyTags, tag)
			hostHeader := ep.CDNHost
			if hostHeader == "" {
				hostHeader = node.Host
			}
			outbounds = append(outbounds, map[string]any{
				"type":        "vless",
				"tag":         tag,
				"server":      dialHost,
				"server_port": dialPort,
				"uuid":        ephemeralUUID,
				"tls": map[string]any{
					"enabled":     true,
					"server_name": ep.SNI,
				},
				"transport": map[string]any{
					"type": "ws",
					"path": ep.WSPath,
					"headers": map[string]any{
						"Host": hostHeader,
					},
				},
			})
		}
	}

	if len(proxyTags) == 0 {
		return nil, ErrNodeUnavailable
	}

	// Auto-failover urltest group across primary/fallback protocols
	outbounds = append([]map[string]any{
		{
			"type":         "urltest",
			"tag":          "proxy",
			"outbounds":    proxyTags,
			"url":          "https://www.gstatic.com/generate_204",
			"interval":     "30s",
			"tolerance":    50,
			"idle_timeout": "15m",
		},
	}, outbounds...)

	outbounds = append(outbounds,
		map[string]any{"type": "direct", "tag": "direct"},
		map[string]any{"type": "block", "tag": "block"},
	)

	routeRules := []map[string]any{
		{"action": "sniff"},
		{"protocol": "dns", "action": "hijack-dns"},
		{"ip_is_private": true, "outbound": "direct"},
		{"ip_cidr": []string{"43.131.56.208/32"}, "outbound": "direct"},
	}
	dnsRules := []map[string]any{}
	routeRuleSets := []map[string]any{}
	if routingMode == "smart" {
		cnDirectDomains := []string{
			".cn", "qq.com", "weixin.qq.com", "wechat.com", "gtimg.com", "qpic.cn", "qlogo.cn",
			"baidu.com", "bdstatic.com", "bdimg.com", "baidubce.com", "taobao.com", "tmall.com", "alicdn.com",
			"alipay.com", "aliyun.com", "aliyuncs.com", "alibaba.com", "1688.com", "jd.com", "360buyimg.com",
			"bilibili.com", "bilivideo.com", "hdslb.com", "douyin.com", "toutiao.com",
			"ixigua.com", "snssdk.com", "bytedance.com", "byteimg.com", "doubao.com",
			"xiaohongshu.com", "xhscdn.com", "meituan.com", "dianping.com", "pinduoduo.com",
			"yangkeduo.com", "zhihu.com", "zhimg.com", "weibo.com", "sina.com.cn",
			"163.com", "126.com", "netease.com", "iqiyi.com", "youku.com", "mgtv.com",
			"kuaishou.com", "amap.com", "autonavi.com", "ctrip.com", "didichuxing.com",
			"sf-express.com", "mi.com", "xiaomi.com", "huawei.com", "huaweicloud.com",
			"qcloud.com", "myqcloud.com", "volcengine.com", "deepseek.com", "dingtalk.com",
			"apple.com.cn", "icloud.com.cn", "cn.bing.com", "sogou.com", "sohu.com",
			"csdn.net", "gitee.com", "douban.com", "eastmoney.com",
			"ipip.net", "cip.cc", "ip138.com", "3322.net",
			"cmbchina.com", "icbc.com.cn", "ccb.com", "abchina.com", "boc.cn",
			"bankcomm.com", "unionpay.com",
		}
		// 1. Match China domains & geosite-cn BEFORE geosite-geolocation-!cn so 500+ CN-specific
		//    subdomains (Apple/Microsoft/Aliyun/Bing/Steam CN) are never shadowed to proxy.
		// 2. Match geosite-geolocation-!cn straight to proxy with zero local DNS lookup.
		// 3. For all remaining unlisted domains, resolve via smart DNS (local-dns validated by
		//    geoip-cn, falling back to remote-dns for non-CN/poisoned IPs) and then route CN IPs direct.
		routeRules = append(routeRules,
			map[string]any{"domain_suffix": cnDirectDomains, "outbound": "direct"},
			map[string]any{"rule_set": "geosite-cn", "outbound": "direct"},
			map[string]any{"rule_set": "geosite-geolocation-!cn", "outbound": "proxy"},
			map[string]any{"action": "resolve", "strategy": "ipv4_only"},
			map[string]any{"ip_is_private": true, "outbound": "direct"},
			map[string]any{"rule_set": "geoip-cn", "outbound": "direct"},
		)
		dnsRules = append(dnsRules,
			map[string]any{"domain_suffix": cnDirectDomains, "server": "local-dns"},
			map[string]any{"rule_set": "geosite-cn", "server": "local-dns"},
			map[string]any{"rule_set": "geosite-geolocation-!cn", "server": "remote-dns"},
			map[string]any{"action": "evaluate", "server": "local-dns"},
			map[string]any{"match_response": true, "rule_set": "geoip-cn", "action": "respond"},
		)
		routeRuleSets = append(routeRuleSets,
			map[string]any{
				"tag":             "geosite-geolocation-!cn",
				"type":            "remote",
				"format":          "binary",
				"url":             "http://43.131.56.208:8088/rules/geosite-geolocation-not-cn.srs",
				"http_client":     "direct-http",
				"update_interval": "7d",
			},
			map[string]any{
				"tag":             "geosite-cn",
				"type":            "remote",
				"format":          "binary",
				"url":             "http://43.131.56.208:8088/rules/geosite-cn.srs",
				"http_client":     "direct-http",
				"update_interval": "7d",
			},
			map[string]any{
				"tag":             "geoip-cn",
				"type":            "remote",
				"format":          "binary",
				"url":             "http://43.131.56.208:8088/rules/geoip-cn.srs",
				"http_client":     "direct-http",
				"update_interval": "7d",
			},
		)
	}

	routeBlock := map[string]any{
		"rules":                   routeRules,
		"final":                   "proxy",
		"default_domain_resolver": "local-dns",
	}
	if proxyMode == "tun" {
		routeBlock["auto_detect_interface"] = true
	}
	if len(routeRuleSets) > 0 {
		routeBlock["rule_set"] = routeRuleSets
	}

	cfg := map[string]any{
		"log": map[string]any{
			"level":     "warn",
			"timestamp": true,
		},
		"dns": map[string]any{
			"servers": []map[string]any{
				{"type": "https", "tag": "remote-dns", "server": "1.1.1.1", "detour": "proxy"},
				{"type": "udp", "tag": "local-dns", "server": "223.5.5.5"},
			},
			"rules":    dnsRules,
			"final":    "remote-dns",
			"strategy": "ipv4_only",
		},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route":     routeBlock,
	}
	if routingMode == "smart" {
		// Leave detour unset on direct-http: sing-box 1.14+ defaults http_clients to direct
		// and fatals at runtime with "detour to an empty direct outbound makes no sense" if set.
		cfg["http_clients"] = []map[string]any{
			{
				"tag": "direct-http",
			},
		}
		cfg["experimental"] = map[string]any{
			"cache_file": map[string]any{
				"enabled": true,
			},
		}
	}

	return json.Marshal(cfg)
}

func toPublicNode(n *model.Node, groupName string) PublicNode {
	probeHost := n.Host
	probePort := n.ProbePort
	var eps []store.ProtocolEndpoint
	if json.Unmarshal([]byte(n.EndpointsJSON), &eps) == nil && len(eps) > 0 {
		sort.Slice(eps, func(i, j int) bool { return eps[i].Priority < eps[j].Priority })
		for _, ep := range eps {
			if strings.TrimSpace(ep.ClientHost) != "" && ep.ClientPort > 0 {
				probeHost = strings.TrimSpace(ep.ClientHost)
				probePort = ep.ClientPort
				break
			}
		}
	}
	return PublicNode{
		ID:                n.ID,
		NodeUID:           n.NodeUID,
		GroupID:           n.GroupID,
		GroupName:         groupName,
		Name:              n.Name,
		CountryCode:       n.CountryCode,
		Region:            n.Region,
		RouteType:         n.RouteType,
		UDPFullCone:       n.UDPFullCone,
		SceneTags:         splitTags(n.SceneTags),
		ProbeHost:         probeHost,
		ProbePort:         probePort,
		TrafficMultiplier: n.TrafficMultiplier,
		HealthScore:       n.HealthScore,
		LoadPercent:       n.LoadPercent,
		Status:            n.Status,
	}
}

func splitTags(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func containsTag(tags []string, target string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, target) {
			return true
		}
	}
	return false
}
