package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

func OpenDB(cfg *config.Config) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	}

	var (
		db  *gorm.DB
		err error
	)

	switch cfg.DBDriver {
	case "postgres", "postgresql":
		db, err = gorm.Open(postgres.Open(cfg.DatabaseURL), gormCfg)
	case "sqlite":
		if dir := filepath.Dir(cfg.SQLitePath); dir != "" && dir != "." {
			if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
				return nil, fmt.Errorf("create sqlite dir: %w", mkErr)
			}
		}
		db, err = gorm.Open(sqlite.Open(cfg.SQLitePath), gormCfg)
		if err == nil {
			// Harden SQLite for concurrent node-agent heartbeats + client session writes.
			_ = db.Exec("PRAGMA journal_mode=WAL;").Error
			_ = db.Exec("PRAGMA synchronous=NORMAL;").Error
			_ = db.Exec("PRAGMA busy_timeout=5000;").Error
			_ = db.Exec("PRAGMA foreign_keys=ON;").Error
			if sqlDB, poolErr := db.DB(); poolErr == nil {
				sqlDB.SetMaxOpenConns(1)
				sqlDB.SetMaxIdleConns(1)
			}
		}
	default:
		return nil, fmt.Errorf("unsupported DB_DRIVER: %s", cfg.DBDriver)
	}
	if err != nil {
		return nil, err
	}

	if err := db.AutoMigrate(
		&model.User{},
		&model.UserDevice{},
		&model.Subscription{},
		&model.Plan{},
		&model.Coupon{},
		&model.Order{},
		&model.PaymentTransaction{},
		&model.RedemptionCode{},
		&model.AgentProfile{},
		&model.CommissionLedger{},
		&model.WithdrawalRequest{},
		&model.InviteRewardLog{},
		&model.Ticket{},
		&model.TicketReply{},
		&model.NodeGroup{},
		&model.Node{},
		&model.VpsOffer{},
		&model.Announcement{},
		&model.AuditRule{},
		&model.AppRelease{},
		&model.SystemSetting{},
		&model.EmailVerificationCode{},
		&model.AiOpsAction{},
		&model.AiOpsDeployJob{},
		&model.AiOpsAuditLog{},
		&model.NodeHourlyMetric{},
	); err != nil {
		return nil, fmt.Errorf("automigrate: %w", err)
	}

	if err := SeedDefaults(db, cfg); err != nil {
		return nil, fmt.Errorf("seed defaults: %w", err)
	}
	return db, nil
}

// ProtocolEndpoint describes a private protocol endpoint served by a node.
type ProtocolEndpoint struct {
	Priority       int    `json:"priority"`
	Protocol       string `json:"protocol"` // vless_reality | hysteria2 | vless_ws_cdn
	Port           int    `json:"port"`
	SNI            string `json:"sni,omitempty"`
	RealityPubKey  string `json:"reality_pub_key,omitempty"`
	RealityShortID string `json:"reality_short_id,omitempty"`
	WSPath         string `json:"ws_path,omitempty"`
	CDNHost        string `json:"cdn_host,omitempty"`
	ObfsPassword   string `json:"obfs_password,omitempty"`
	Insecure       bool   `json:"insecure,omitempty"`
	// Optional client-side entry override (e.g. APAC CN2 relay forwarding to backend exit).
	// Ignored by node-agent so the backend node keeps listening on its native Port.
	ClientHost string `json:"client_host,omitempty"`
	ClientPort int    `json:"client_port,omitempty"`
}

func SeedDefaults(db *gorm.DB, cfg *config.Config) error {
	// 1. Seed default admin account if none exists
	var adminCount int64
	if err := db.Model(&model.User{}).Where("role = ?", "admin").Count(&adminCount).Error; err != nil {
		return err
	}
	if adminCount == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte(cfg.SeedAdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		email := cfg.SeedAdminEmail
		admin := &model.User{
			Email:        &email,
			PasswordHash: string(hash),
			InviteCode:   "SBADMIN01",
			Role:         "admin",
			Status:       "active",
		}
		if err := db.Create(admin).Error; err != nil {
			return err
		}
	}

	// 2. Seed commercial plans
	var planCount int64
	if err := db.Model(&model.Plan{}).Count(&planCount).Error; err != nil {
		return err
	}
	var proMonthPlan model.Plan
	if planCount == 0 {
		const gb = int64(1024 * 1024 * 1024)
		var plans []model.Plan
		if strings.EqualFold(cfg.DefaultPlanCurrency, "USD") {
			plans = []model.Plan{
				{
					Code:                "pro_monthly",
					Name:                "Monthly",
					Description:         "30-day access, 150 GB/month, up to 3 devices online",
					DurationDays:        30,
					MaxDevices:          3,
					MonthlyTrafficBytes: 150 * gb,
					PriceCents:          999,
					Currency:            "USD",
					AppleProductID:      "com.hfdq.swiftbird.pro.monthly",
					GoogleSKUID:         "swiftbird_pro_monthly",
					SortOrder:           1,
					Enabled:             true,
				},
				{
					Code:                "pro_quarterly",
					Name:                "Quarterly",
					Description:         "90-day access, 200 GB/month, up to 3 devices online",
					DurationDays:        90,
					MaxDevices:          3,
					MonthlyTrafficBytes: 200 * gb,
					PriceCents:          2397,
					Currency:            "USD",
					AppleProductID:      "com.hfdq.swiftbird.pro.quarterly",
					GoogleSKUID:         "swiftbird_pro_quarterly",
					SortOrder:           2,
					Enabled:             true,
				},
				{
					Code:                "pro_yearly",
					Name:                "Annual",
					Description:         "365-day access, 250 GB/month, up to 4 devices online",
					DurationDays:        365,
					MaxDevices:          4,
					MonthlyTrafficBytes: 250 * gb,
					PriceCents:          5988,
					Currency:            "USD",
					AppleProductID:      "com.hfdq.swiftbird.pro.yearly",
					GoogleSKUID:         "swiftbird_pro_yearly",
					SortOrder:           3,
					Enabled:             true,
				},
			}
		} else {
			plans = []model.Plan{
				{
					Code:                "pro_monthly",
					Name:                "月卡",
					Description:         "30 天有效，每月 120 GB，支持 3 台设备同时在线",
					DurationDays:        30,
					MaxDevices:          3,
					MonthlyTrafficBytes: 120 * gb,
					PriceCents:          2800,
					Currency:            "CNY",
					AppleProductID:      "com.hfdq.swiftbird.pro.monthly",
					GoogleSKUID:         "swiftbird_pro_monthly",
					SortOrder:           1,
					Enabled:             true,
				},
				{
					Code:                "pro_quarterly",
					Name:                "季卡",
					Description:         "90 天有效，每月 160 GB，支持 3 台设备同时在线",
					DurationDays:        90,
					MaxDevices:          3,
					MonthlyTrafficBytes: 160 * gb,
					PriceCents:          7200,
					Currency:            "CNY",
					AppleProductID:      "com.hfdq.swiftbird.pro.quarterly",
					GoogleSKUID:         "swiftbird_pro_quarterly",
					SortOrder:           2,
					Enabled:             true,
				},
				{
					Code:                "pro_yearly",
					Name:                "年卡",
					Description:         "365 天有效，每月 200 GB，支持 4 台设备同时在线",
					DurationDays:        365,
					MaxDevices:          4,
					MonthlyTrafficBytes: 200 * gb,
					PriceCents:          21800,
					Currency:            "CNY",
					AppleProductID:      "com.hfdq.swiftbird.pro.yearly",
					GoogleSKUID:         "swiftbird_pro_yearly",
					SortOrder:           3,
					Enabled:             true,
				},
			}
		}
		if err := db.Create(&plans).Error; err != nil {
			return err
		}
		proMonthPlan = plans[0]
	} else {
		db.Order("sort_order asc").First(&proMonthPlan)
	}

	// 3. Seed sample redemption codes (idempotent)
	var codeCount int64
	if err := db.Model(&model.RedemptionCode{}).Count(&codeCount).Error; err != nil {
		return err
	}
	if codeCount == 0 && proMonthPlan.ID != 0 {
		exp := time.Now().UTC().Add(180 * 24 * time.Hour)
		sampleCodes := []string{
			"SB-DEMO-PRO30-0001",
			"SB-DEMO-PRO30-0002",
			"SB-DEMO-PRO30-0003",
		}
		for _, code := range sampleCodes {
			db.Create(&model.RedemptionCode{
				BatchNo:  "SEED-BATCH-01",
				Code:     code,
				PlanID:   proMonthPlan.ID,
				Status:   "unused",
				ExpireAt: &exp,
			})
		}
	}

	// 4. Seed node groups & multi-protocol nodes
	var groupCount int64
	if err := db.Model(&model.NodeGroup{}).Count(&groupCount).Error; err != nil {
		return err
	}
	if groupCount == 0 {
		groups := []model.NodeGroup{
			{Code: "ai-express", Name: "办公专线", SceneTag: "ai", Description: "稳定低延迟，适合海外办公与常用工具", SortOrder: 1},
			{Code: "streaming-4k", Name: "流媒体线路", SceneTag: "streaming", Description: "大带宽，支持高清视频流畅播放", SortOrder: 2},
			{Code: "global-fast", Name: "日常线路", SceneTag: "general", Description: "亚太低延迟节点，适合日常浏览", SortOrder: 3},
		}
		if err := db.Create(&groups).Error; err != nil {
			return err
		}

		mustEndpoints := func(host string, portBase int) string {
			eps := []ProtocolEndpoint{
				{
					Priority:       1,
					Protocol:       "vless_reality",
					Port:           portBase,
					SNI:            "www.microsoft.com",
					RealityPubKey:  "DEMO_REPLACE_WITH_REAL_REALITY_PUBKEY_43CH",
					RealityShortID: "6ba85179e30d4fc2",
				},
				{
					Priority:     2,
					Protocol:     "hysteria2",
					Port:         portBase + 1000,
					SNI:          host,
					ObfsPassword: "swiftbird-hy2-obfs-demo",
				},
				{
					Priority: 3,
					Protocol: "vless_ws_cdn",
					Port:     443,
					SNI:      host,
					CDNHost:  host,
					WSPath:   "/sb-edge-ws",
				},
			}
			b, _ := json.Marshal(eps)
			return string(b)
		}

		const tb = int64(1024 * 1024 * 1024 * 1024)
		now := time.Now().UTC()
		nodes := []model.Node{
			{
				NodeUID:                 "node-local-dev-01",
				GroupID:                 groups[2].ID,
				Name:                    "香港 01",
				CountryCode:             "HK",
				Region:                  "香港",
				Provider:                "Aliyun Intl",
				MonthlyCostCents:        4500,
				MonthlyTrafficCapBytes:  2 * tb,
				MonthlyTrafficUsedBytes: 280 * 1024 * 1024 * 1024,
				AutoThrottlePct:         92,
				MaxUserBandwidthMbps:    100,
				SceneTags:               "general,streaming",
				Host:                    "127.0.0.1",
				ProbePort:               10443,
				EndpointsJSON:           mustEndpoints("127.0.0.1", 10443),
				TrafficMultiplier:       1.0,
				HealthScore:             98,
				OnlineUsers:             12,
				LoadPercent:             18,
				Status:                  "online",
				LastHeartbeatAt:         &now,
			},
			{
				NodeUID:                 "node-sg-ai-01",
				GroupID:                 groups[0].ID,
				Name:                    "新加坡 01",
				CountryCode:             "SG",
				Region:                  "新加坡",
				Provider:                "AWS Lightsail",
				MonthlyCostCents:        3600,
				MonthlyTrafficCapBytes:  2 * tb,
				MonthlyTrafficUsedBytes: 420 * 1024 * 1024 * 1024,
				AutoThrottlePct:         92,
				MaxUserBandwidthMbps:    100,
				SceneTags:               "ai,general",
				Host:                    "sg01.edge.swiftbird.example",
				ProbePort:               443,
				EndpointsJSON:           mustEndpoints("sg01.edge.swiftbird.example", 443),
				TrafficMultiplier:       1.0,
				HealthScore:             96,
				OnlineUsers:             28,
				LoadPercent:             25,
				Status:                  "online",
				LastHeartbeatAt:         &now,
			},
			{
				NodeUID:                 "node-jp-stream-01",
				GroupID:                 groups[1].ID,
				Name:                    "日本东京 01",
				CountryCode:             "JP",
				Region:                  "日本",
				Provider:                "Vultr",
				MonthlyCostCents:        4200,
				MonthlyTrafficCapBytes:  2 * tb,
				MonthlyTrafficUsedBytes: 610 * 1024 * 1024 * 1024,
				AutoThrottlePct:         92,
				MaxUserBandwidthMbps:    100,
				SceneTags:               "streaming,ai,general",
				Host:                    "jp01.edge.swiftbird.example",
				ProbePort:               443,
				EndpointsJSON:           mustEndpoints("jp01.edge.swiftbird.example", 443),
				TrafficMultiplier:       1.0,
				HealthScore:             94,
				OnlineUsers:             41,
				LoadPercent:             34,
				Status:                  "online",
				LastHeartbeatAt:         &now,
			},
			{
				NodeUID:                 "node-us-ai-01",
				GroupID:                 groups[0].ID,
				Name:                    "美国硅谷 01",
				CountryCode:             "US",
				Region:                  "美国",
				Provider:                "Hetzner",
				MonthlyCostCents:        3200,
				MonthlyTrafficCapBytes:  20 * tb,
				MonthlyTrafficUsedBytes: 1100 * 1024 * 1024 * 1024,
				AutoThrottlePct:         92,
				MaxUserBandwidthMbps:    150,
				SceneTags:               "ai,streaming",
				Host:                    "us01.edge.swiftbird.example",
				ProbePort:               443,
				EndpointsJSON:           mustEndpoints("us01.edge.swiftbird.example", 443),
				TrafficMultiplier:       0.8,
				HealthScore:             92,
				OnlineUsers:             33,
				LoadPercent:             29,
				Status:                  "online",
				LastHeartbeatAt:         &now,
			},
		}
		if err := db.Create(&nodes).Error; err != nil {
			return err
		}
	}

	// Ensure the 4th scene group ("游戏专线") exists on both fresh and existing databases
	{
		var gameGroup model.NodeGroup
		if err := db.Where("code = ?", "game-low-latency").First(&gameGroup).Error; err == gorm.ErrRecordNotFound {
			_ = db.Create(&model.NodeGroup{
				Code:        "game-low-latency",
				Name:        "游戏专线",
				SceneTag:    "game",
				Description: "低延迟低抖动，适合实时联机与语音交互",
				SortOrder:   2,
			}).Error
		}
		// Idempotently backfill route_type & udp_full_cone on default seeded nodes
		_ = db.Model(&model.Node{}).Where("node_uid = ? AND (route_type = '' OR route_type = 'standard')", "node-local-dev-01").
			Updates(map[string]any{"route_type": "bgp", "udp_full_cone": true}).Error
		_ = db.Model(&model.Node{}).Where("node_uid = ? AND (route_type = '' OR route_type = 'standard')", "node-sg-ai-01").
			Updates(map[string]any{"route_type": "bgp"}).Error
		_ = db.Model(&model.Node{}).Where("node_uid = ? AND (route_type = '' OR route_type = 'standard')", "node-jp-stream-01").
			Updates(map[string]any{"route_type": "standard", "udp_full_cone": true}).Error
	}

	// 5. Seed announcement & audit rule
	var annCount int64
	db.Model(&model.Announcement{}).Count(&annCount)
	if annCount == 0 {
		db.Create(&model.Announcement{
			Title:   "欢迎使用飞羽加速",
			Content: "新设备赠送 24 小时试用，绑定邮箱后可在手机和电脑间同步套餐。",
			Popup:   false,
			Enabled: true,
		})
	}

	var ruleCount int64
	db.Model(&model.AuditRule{}).Count(&ruleCount)
	if ruleCount == 0 {
		defaultRules := []model.AuditRule{
			{Name: "禁止 BT/P2P 下载（防 DMCA 版权投诉封机）", PatternType: "protocol", Pattern: "bittorrent", Action: "reject", Enabled: true},
			{Name: "禁止 SMTP 25 端口（防垃圾邮件投诉封号）", PatternType: "port", Pattern: "25", Action: "reject", Enabled: true},
			{Name: "禁止邮件提交端口 465/587 滥用", PatternType: "port", Pattern: "465", Action: "reject", Enabled: true},
			{Name: "禁止扫描机房私有网段", PatternType: "ip_cidr", Pattern: "169.254.169.254/32", Action: "reject", Enabled: true},
		}
		db.Create(&defaultRules)
	}

	// 6. Seed default coupon WELCOME10 (10% off)
	var couponCount int64
	db.Model(&model.Coupon{}).Count(&couponCount)
	if couponCount == 0 {
		exp := time.Now().UTC().Add(365 * 24 * time.Hour)
		db.Create(&model.Coupon{
			Code:          "WELCOME10",
			Name:          "新客首单立享 9 折",
			DiscountType:  "percent",
			DiscountValue: 10,
			MinOrderCents: 1000,
			MaxUses:       10000,
			ExpireAt:      &exp,
			Enabled:       true,
		})
	}

	// 7. Seed default channel agent account (agent@swiftbird.local / Agent@123456)
	var agentCount int64
	db.Model(&model.AgentProfile{}).Count(&agentCount)
	if agentCount == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte("Agent@123456"), bcrypt.DefaultCost)
		if err == nil {
			email := "agent@swiftbird.local"
			agentUser := model.User{
				Email:        &email,
				PasswordHash: string(hash),
				InviteCode:   "AGENT001",
				Role:         "agent",
				Status:       "active",
			}
			if err := db.Create(&agentUser).Error; err == nil {
				db.Create(&model.AgentProfile{
					UserID:            agentUser.ID,
					ChannelCode:       "AGENT001",
					Level:             1,
					CommissionRateBps: 1800, // 18%
					Status:            "active",
				})
			}
		}
	}

	// 8. Seed & backfill 5-platform initial releases (and stage local compiled Android APK if present)
	{
		androidURL := "https://dl.swiftbird.example/releases/SwiftBird-1.0.0-arm64.apk"
		androidFile := "SwiftBird-1.0.0-arm64.apk"
		androidSize := int64(22007757)
		androidSHA := ""
		if size, hashHex, ok := stageLocalAndroidAPK(androidFile); ok {
			base := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/")
			if base == "" {
				base = "http://127.0.0.1:8088"
			}
			androidURL = base + "/downloads/" + androidFile
			androidSize = size
			androidSHA = hashHex
		}

		defaults := []model.AppRelease{
			{
				Platform:      "windows",
				Version:       "1.0.0",
				VersionCode:   100,
				Arch:          "x64",
				MinOSVersion:  "Windows 10 / 11 (64位)",
				FileName:      "SwiftBird-Setup-1.0.0-x64.exe",
				FileSizeBytes: 28450000,
				DownloadURL:   "https://dl.swiftbird.example/releases/SwiftBird-Setup-1.0.0-x64.exe",
				SHA256:        "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
				Changelog:     "首个正式版：一键连接、智能分流/全局切换、开机自启与托盘驻留",
				Published:     true,
			},
			{
				Platform:      "macos",
				Version:       "1.0.0",
				VersionCode:   100,
				Arch:          "universal",
				MinOSVersion:  "macOS 12+ (Apple Silicon / Intel)",
				FileName:      "SwiftBird-1.0.0-Universal.dmg",
				FileSizeBytes: 31200000,
				DownloadURL:   "https://dl.swiftbird.example/releases/SwiftBird-1.0.0-Universal.dmg",
				SHA256:        "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
				Changelog:     "首个正式版：原生支持 M 系列与 Intel 芯片、菜单栏快捷开关",
				Published:     true,
			},
			{
				Platform:      "android",
				Version:       "1.0.0",
				VersionCode:   100,
				Arch:          "arm64-v8a",
				MinOSVersion:  "Android 7.0+ (兼容 16KB 页对齐)",
				FileName:      androidFile,
				FileSizeBytes: androidSize,
				DownloadURL:   androidURL,
				SHA256:        androidSHA,
				Changelog:     "首个正式版（com.hfdq.swiftbird）：沉浸式首页、智能分流/全局一键切换、新设备 24 小时免费试用",
				Published:     true,
			},
			{
				Platform:      "ios",
				Version:       "1.0.0",
				VersionCode:   100,
				Arch:          "App Store",
				MinOSVersion:  "iOS 15.0+ / iPadOS",
				FileName:      "App Store 官方分发",
				FileSizeBytes: 0,
				DownloadURL:   "https://apps.apple.com/app/swiftbird-vpn/id000000000",
				SHA256:        "",
				Changelog:     "首个正式版：低内存网络扩展、支持 Apple 应用内购与跨设备同号同步",
				Published:     true,
			},
			{
				Platform:      "harmony",
				Version:       "1.0.0",
				VersionCode:   100,
				Arch:          "HarmonyOS NEXT",
				MinOSVersion:  "HarmonyOS NEXT 5.0+",
				FileName:      "SwiftBird-1.0.0-HarmonyNEXT.hap",
				FileSizeBytes: 18600000,
				DownloadURL:   "https://appgallery.huawei.com/app/swiftbird-next",
				SHA256:        "",
				Changelog:     "鸿蒙原生正式版：ArkTS 界面与系统 VPN 扩展深度适配",
				Published:     true,
			},
		}

		for _, def := range defaults {
			var existing model.AppRelease
			err := db.Where("platform = ? AND version_code = ?", def.Platform, def.VersionCode).First(&existing).Error
			if err == gorm.ErrRecordNotFound {
				_ = db.Create(&def).Error
			} else if err == nil {
				changed := false
				if existing.Arch == "" {
					existing.Arch = def.Arch
					changed = true
				}
				if existing.MinOSVersion == "" {
					existing.MinOSVersion = def.MinOSVersion
					changed = true
				}
				if existing.FileName == "" {
					existing.FileName = def.FileName
					changed = true
				}
				if existing.FileSizeBytes == 0 && def.FileSizeBytes > 0 {
					existing.FileSizeBytes = def.FileSizeBytes
					changed = true
				}
				if def.Platform == "android" && androidSHA != "" && (strings.Contains(existing.DownloadURL, "dl.swiftbird.example") || strings.Contains(existing.DownloadURL, "127.0.0.1:8080/downloads/")) {
					existing.DownloadURL = androidURL
					existing.SHA256 = androidSHA
					existing.FileSizeBytes = androidSize
					existing.Changelog = def.Changelog
					changed = true
				}
				if changed {
					_ = db.Save(&existing).Error
				}
			}
		}
	}

	// 9. Seed curated legitimate Free-Tier, Startup-Credit, Yearly-Budget & Low-Cost VPS Sourcing Pool (idempotent upsert by Provider+PlanTitle)
	{
		const tb = int64(1024 * 1024 * 1024 * 1024)
		const gb = int64(1024 * 1024 * 1024)
		offers := []model.VpsOffer{
			// --- 1. 官方永久/新客免费层 (free_tier) ---
			{
				Provider:               "Oracle Cloud",
				PlanTitle:              "Always Free ARM (Ampere A1)",
				Category:               "free_tier",
				BillingCycle:           "free",
				Region:                 "日本 / 新加坡 / 美西",
				CountryCode:            "JP",
				Specs:                  "最高 4C / 24G / 10TB 月出站",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 10 * tb,
				ApplyURL:               "https://signup.cloud.oracle.com/",
				PollURL:                "https://www.oracle.com/cloud/free/",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "limited",
				Notes:                  "永久免费层；ARM 热门区域常缺货，建议升级按量付费(Pay-As-You-Go)在免费额度内使用以防回收",
				Enabled:                true,
			},
			{
				Provider:               "Google Cloud",
				PlanTitle:              "Free Tier e2-micro (US)",
				Category:               "free_tier",
				BillingCycle:           "free",
				Region:                 "美国俄勒冈 / 爱荷华",
				CountryCode:            "US",
				Specs:                  "2 vCPU (共享) / 1G / 30G HDD",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 200 * gb,
				ApplyURL:               "https://console.cloud.google.com/freetrial",
				PollURL:                "https://cloud.google.com/free",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "标准层级流量前 200GB/月免费（限美区非中澳方向）；适合做备用落地或控制面",
				Enabled:                true,
			},
			{
				Provider:               "Microsoft Azure",
				PlanTitle:              "新客 $200 额度 + B1s 12个月免费",
				Category:               "free_tier",
				BillingCycle:           "free",
				Region:                 "日本 / 新加坡 / 美西",
				CountryCode:            "JP",
				Specs:                  "1 vCPU / 1G / 64G SSD（合规学生另有 $100/年）",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 100 * gb,
				ApplyURL:               "https://signup.azure.com/",
				PollURL:                "https://azure.microsoft.com/en-us/pricing/purchase-options/azure-account",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "正规大厂免费配额；注意管控出站流量，超过免费额度按量计费",
				Enabled:                true,
			},
			{
				Provider:               "AWS EC2",
				PlanTitle:              "AWS Free Tier 新客免费额度 / 体验金",
				Category:               "free_tier",
				BillingCycle:           "free",
				Region:                 "东京 / 新加坡 / 俄勒冈",
				CountryCode:            "JP",
				Specs:                  "t3.micro / t4g.micro（按当期新客免费政策）",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 100 * gb,
				ApplyURL:               "https://portal.aws.amazon.com/billing/signup",
				PollURL:                "https://aws.amazon.com/free/",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "新版注册请勾选「Free Plan（免费计划）」，享最长 6 个月或最高 $200 抵扣金（注册 $100 + 探索任务 $100），额度用尽自动停机防意外账单；实际政策以 AWS 官网为准",
				Enabled:                true,
			},

			// --- 2. 创业扶持 / 官方抵扣金 (startup_credit) ---
			{
				Provider:               "AWS Activate",
				PlanTitle:              "初创企业云代金券 ($1,000 - $25,000)",
				Category:               "startup_credit",
				BillingCycle:           "credit",
				Region:                 "全球多区域（含亚太）",
				CountryCode:            "SG",
				Specs:                  "可抵扣 Lightsail / EC2 / 流量账单",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 10 * tb,
				ApplyURL:               "https://aws.amazon.com/startups/credits/",
				PollURL:                "https://aws.amazon.com/startups/credits/",
				PollMode:               "http",
				PollIntervalMin:        120,
				StockStatus:            "available",
				Notes:                  "正规公司主体可申请，合规抵扣 1–2 年服务器账单，最稳零封号风险",
				Enabled:                true,
			},
			{
				Provider:               "Google Cloud Startups",
				PlanTitle:              "初创扶持计划（官方云代金券）",
				Category:               "startup_credit",
				BillingCycle:           "credit",
				Region:                 "全球（含香港/台湾/东京）",
				CountryCode:            "HK",
				Specs:                  "可抵扣 GCE Premium/Standard 线路费用",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 10 * tb,
				ApplyURL:               "https://cloud.google.com/startup/apply",
				PollURL:                "https://cloud.google.com/startup",
				PollMode:               "http",
				PollIntervalMin:        120,
				StockStatus:            "available",
				Notes:                  "面向合规初创团队，适合前期冷启动覆盖亚太优质线路成本",
				Enabled:                true,
			},
			{
				Provider:               "Microsoft Founders Hub",
				PlanTitle:              "微软初创扶持（$1,000 起步云额度）",
				Category:               "startup_credit",
				BillingCycle:           "credit",
				Region:                 "日本 / 新加坡 / 欧美",
				CountryCode:            "SG",
				Specs:                  "可用于 Azure 虚拟机与托管数据库",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 5 * tb,
				ApplyURL:               "https://portal.startups.microsoft.com/signup",
				PollURL:                "https://www.microsoft.com/en-us/startups",
				PollMode:               "http",
				PollIntervalMin:        120,
				StockStatus:            "available",
				Notes:                  "个人开发者或小微团队也可申请初阶档位，合规稳定",
				Enabled:                true,
			},
			{
				Provider:               "DigitalOcean / Linode",
				PlanTitle:              "新客 $100-$200 体验金（60天）",
				Category:               "startup_credit",
				BillingCycle:           "credit",
				Region:                 "新加坡 / 东京 / 美西",
				CountryCode:            "SG",
				Specs:                  "常规 $4-$5/月机型（含 1TB 流量）",
				MonthlyCostCents:       0,
				MonthlyTrafficCapBytes: 2 * tb,
				ApplyURL:               "https://cloud.digitalocean.com/registrations/new",
				PollURL:                "https://www.digitalocean.com/pricing/droplets",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "适合新地区压测、冷启动或 GitHub Student Pack 合规抵扣",
				Enabled:                true,
			},

			// --- 3. 年付超低价（月均 ¥6–¥15，支持 WHMCS 库存探测） (yearly_budget) ---
			{
				Provider:               "RackNerd",
				PlanTitle:              "KVM 促销年付 $10.98-$18/年（月均¥8）",
				Category:               "yearly_budget",
				BillingCycle:           "yearly",
				Region:                 "美国洛杉矶 / 圣何塞",
				CountryCode:            "US",
				Specs:                  "1 vCPU / 1G / 20G SSD / 2-4TB 流量",
				MonthlyCostCents:       800,
				MonthlyTrafficCapBytes: 3 * tb,
				ApplyURL:               "https://www.racknerd.com/specials/",
				PollURL:                "https://www.racknerd.com/specials/",
				PollMode:               "whmcs_stock",
				InStockKeyword:         "Order Now,Deploy,Add to Cart",
				OutOfStockKeyword:      "Out of Stock,Sold Out",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "老牌超低价美西机，支持支付宝，适合低成本欧美落地与备用节点",
				Enabled:                true,
			},
			{
				Provider:               "CloudCone",
				PlanTitle:              "洛杉矶 MC 促销年付 $13-$20/年（月均¥10）",
				Category:               "yearly_budget",
				BillingCycle:           "yearly",
				Region:                 "美国洛杉矶 MC",
				CountryCode:            "US",
				Specs:                  "2 vCPU / 1G / 30G / 3TB 流量",
				MonthlyCostCents:       1000,
				MonthlyTrafficCapBytes: 3 * tb,
				ApplyURL:               "https://cloudcone.com/vps/#plans",
				PollURL:                "https://cloudcone.com/vps/",
				PollMode:               "keyword",
				InStockKeyword:         "Deploy,Order,Available",
				OutOfStockKeyword:      "Out of Stock,Sold Out",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "按小时计费可删机重开，遇到被墙 IP 可低成本快速替换",
				Enabled:                true,
			},
			{
				Provider:               "Netcup",
				PlanTitle:              "VPS 250 / 500 欧洲超低价（€1-€4/月）",
				Category:               "yearly_budget",
				BillingCycle:           "yearly",
				Region:                 "德国纽伦堡 / 维也纳 / 美东",
				CountryCode:            "DE",
				Specs:                  "2-4 vCPU / 2-4G / 大额公平流量",
				MonthlyCostCents:       1500,
				MonthlyTrafficCapBytes: 20 * tb,
				ApplyURL:               "https://www.netcup.com/en/server/vps-lite",
				PollURL:                "https://www.netcup.com/en/server/vps-lite",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "德国老牌大厂极少跑路，性价比与稳定性兼备；注意合同续约周期",
				Enabled:                true,
			},
			{
				Provider:               "IONOS",
				PlanTitle:              "VPS Linux XS $2/月（不限流量）",
				Category:               "yearly_budget",
				BillingCycle:           "monthly",
				Region:                 "德国 / 英国 / 美国",
				CountryCode:            "US",
				Specs:                  "1 vCPU / 1G / 10G NVMe / 不限流量",
				MonthlyCostCents:       1500,
				MonthlyTrafficCapBytes: 10 * tb,
				ApplyURL:               "https://www.ionos.com/servers/vps#plans",
				PollURL:                "https://www.ionos.com/servers/vps",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "上市老牌欧洲大厂，价格极低适合放控制面、探针或轻载备用机",
				Enabled:                true,
			},
			{
				Provider:               "GreenCloud",
				PlanTitle:              "绿云亚太/美西年付促销 $15-$25/年",
				Category:               "yearly_budget",
				BillingCycle:           "yearly",
				Region:                 "日本 / 新加坡 / 香港 / 美西",
				CountryCode:            "JP",
				Specs:                  "2 vCPU / 2G / 1-2TB 亚太流量",
				MonthlyCostCents:       1400,
				MonthlyTrafficCapBytes: 2 * tb,
				ApplyURL:               "https://greencloudvps.com/billing/store/budget-kvm-sale",
				PollURL:                "https://greencloudvps.com/billing/store/budget-kvm-sale",
				PollMode:               "whmcs_stock",
				InStockKeyword:         "Order Now,Add to Cart",
				OutOfStockKeyword:      "Out of Stock,Currently Unavailable",
				PollIntervalMin:        20,
				StockStatus:            "limited",
				Notes:                  "WHMCS 商店促销款常缺货，建议开启轮询自动盯日本/新加坡补货",
				Enabled:                true,
			},

			// --- 4. 大流量落地 / 补货蹲守 (high_bandwidth) ---
			{
				Provider:               "Hetzner Cloud",
				PlanTitle:              "CX22 / CAX11 欧洲高性价比",
				Category:               "high_bandwidth",
				BillingCycle:           "monthly",
				Region:                 "德国法兰克福 / 芬兰",
				CountryCode:            "DE",
				Specs:                  "2 vCPU / 4G / 20TB 流量",
				MonthlyCostCents:       3200,
				MonthlyTrafficCapBytes: 20 * tb,
				ApplyURL:               "https://console.hetzner.com/",
				PollURL:                "https://www.hetzner.com/cloud/",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "单 TB 成本极低，20TB 大流量包，极适合做欧美落地出口机；严禁 BT 防版权投诉",
				Enabled:                true,
			},
			{
				Provider:               "OVHcloud",
				PlanTitle:              "VPS Starter（不限流量/400Mbps）",
				Category:               "high_bandwidth",
				BillingCycle:           "monthly",
				Region:                 "新加坡 / 欧洲 / 美东",
				CountryCode:            "SG",
				Specs:                  "4 vCPU / 8G / 75G NVMe",
				MonthlyCostCents:       3800,
				MonthlyTrafficCapBytes: 10 * tb,
				ApplyURL:               "https://www.ovhcloud.com/en/vps/configurator/?planCode=vps-2027-model1",
				PollURL:                "https://www.ovhcloud.com/en/vps/",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "老牌欧洲大厂，自带基础抗 DDoS，性价比高且账单稳定",
				Enabled:                true,
			},
			{
				Provider:               "BuyVM (FranTech)",
				PlanTitle:              "Slice 1024 $3.5/月（1Gbps 真不限流量）",
				Category:               "high_bandwidth",
				BillingCycle:           "monthly",
				Region:                 "美国拉斯维加斯 / 卢森堡 / 纽约",
				CountryCode:            "US",
				Specs:                  "1 vCPU (Ryzen) / 1G / 20G NVMe / 不限流量",
				MonthlyCostCents:       2600,
				MonthlyTrafficCapBytes: 30 * tb,
				ApplyURL:               "https://my.frantech.ca/cart.php?gid=37",
				PollURL:                "https://my.frantech.ca/cart.php?gid=37",
				PollMode:               "whmcs_stock",
				InStockKeyword:         "Order Now,Available",
				OutOfStockKeyword:      "Out of Stock,0 Available",
				PollIntervalMin:        15,
				StockStatus:            "limited",
				Notes:                  "口碑极佳的真不限流量大口子，常年缺货，靠 WHMCS 库存轮询蹲补货",
				Enabled:                true,
			},
			{
				Provider:               "Contabo",
				PlanTitle:              "Cloud VPS 10（4C/6G/32TB 流量）",
				Category:               "high_bandwidth",
				BillingCycle:           "monthly",
				Region:                 "德国 / 美国 / 新加坡",
				CountryCode:            "DE",
				Specs:                  "4 vCPU / 6G / 100G NVMe / 32TB 出站",
				MonthlyCostCents:       4200,
				MonthlyTrafficCapBytes: 32 * tb,
				ApplyURL:               "https://contabo.com/en-us/vps/cloud-vps-core-4/",
				PollURL:                "https://contabo.com/en-us/vps/cloud-vps-core-4/",
				PollMode:               "http",
				PollIntervalMin:        60,
				StockStatus:            "available",
				Notes:                  "超大流量包与内存，单 TB 成本极低，适合做流媒体落地出口机",
				Enabled:                true,
			},

			// --- 5. 亚太直连 / 晚高峰精品主力 (asia_direct) ---
			{
				Provider:               "AWS Lightsail",
				PlanTitle:              "轻量套餐 $5/月（前3个月免费试用）",
				Category:               "asia_direct",
				BillingCycle:           "monthly",
				Region:                 "新加坡 / 东京",
				CountryCode:            "SG",
				Specs:                  "2 vCPU / 512M-1G / 2TB 流量",
				MonthlyCostCents:       3600,
				MonthlyTrafficCapBytes: 2 * tb,
				ApplyURL:               "https://lightsail.aws.amazon.com/ls/webapp/create/instance",
				PollURL:                "https://aws.amazon.com/lightsail/pricing/",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "大厂固定月付流量包，极稳不跑路；开启预算告警避免超额流量费",
				Enabled:                true,
			},
			{
				Provider:               "Aliyun Intl",
				PlanTitle:              "国际版轻量应用服务器 $4.5/月",
				Category:               "asia_direct",
				BillingCycle:           "monthly",
				Region:                 "香港 / 新加坡",
				CountryCode:            "HK",
				Specs:                  "2 vCPU / 1G / 1TB 流量",
				MonthlyCostCents:       3400,
				MonthlyTrafficCapBytes: 1 * tb,
				ApplyURL:               "https://common-buy-intl.alibabacloud.com/?commodityCode=swas_intl",
				PollURL:                "https://www.alibabacloud.com/product/swas",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "亚太低延迟表现优异，固定套餐避免按量爆账单",
				Enabled:                true,
			},
			{
				Provider:               "Tencent Cloud Intl",
				PlanTitle:              "国际版轻量服务器 $4.5/月",
				Category:               "asia_direct",
				BillingCycle:           "monthly",
				Region:                 "香港 / 新加坡 / 东京",
				CountryCode:            "HK",
				Specs:                  "2 vCPU / 1G / 1TB 流量",
				MonthlyCostCents:       3400,
				MonthlyTrafficCapBytes: 1 * tb,
				ApplyURL:               "https://buy.tencentcloud.com/lighthouse",
				PollURL:                "https://www.tencentcloud.com/products/lighthouse",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "与阿里云国际互为多云备援，降低单厂商依赖风险",
				Enabled:                true,
			},
			{
				Provider:               "DMIT",
				PlanTitle:              "LAX Pro / Wee 美西 CN2 GIA 精品线",
				Category:               "asia_direct",
				BillingCycle:           "yearly",
				Region:                 "美国洛杉矶 CN2 GIA / 香港 / 东京",
				CountryCode:            "US",
				Specs:                  "1 vCPU / 1G / 1TB 优质回程（晚高峰稳）",
				MonthlyCostCents:       2400,
				MonthlyTrafficCapBytes: 1 * tb,
				ApplyURL:               "https://www.dmit.io/cart.php?gid=1",
				PollURL:                "https://www.dmit.io/cart.php?gid=1",
				PollMode:               "whmcs_stock",
				InStockKeyword:         "Order Now,Configure",
				OutOfStockKeyword:      "Out of Stock,Sold Out",
				PollIntervalMin:        20,
				StockStatus:            "limited",
				Notes:                  "晚高峰抗丢包精品线，适合挂在「办公专线」高溢价分组；促销款常缺货可轮询蹲守",
				Enabled:                true,
			},
			{
				Provider:               "BandwagonHOST",
				PlanTitle:              "搬瓦工 CN2 GIA-E / The Plan 精品线",
				Category:               "asia_direct",
				BillingCycle:           "yearly",
				Region:                 "美西 CN2 GIA-E / 日本软银 / 香港",
				CountryCode:            "US",
				Specs:                  "2 vCPU / 1G / 1TB 双向 CN2 GIA",
				MonthlyCostCents:       3100,
				MonthlyTrafficCapBytes: 1 * tb,
				ApplyURL:               "https://bwh81.net/cart.php?gid=1",
				PollURL:                "https://bwh81.net/cart.php?gid=1",
				PollMode:               "whmcs_stock",
				InStockKeyword:         "Order Now,Add to Cart",
				OutOfStockKeyword:      "Out of Stock,Sold Out",
				PollIntervalMin:        30,
				StockStatus:            "limited",
				Notes:                  "十年老牌稳定不折腾，后台可一键切机房；适合作为核心 VIP 稳定主力",
				Enabled:                true,
			},

			// --- 6. 弹性按小时 / 促销 RSS 订阅源 (low_cost) ---
			{
				Provider:               "Vultr",
				PlanTitle:              "Cloud Compute Regular $5-6/月",
				Category:               "low_cost",
				BillingCycle:           "monthly",
				Region:                 "东京 / 新加坡 / 洛杉矶",
				CountryCode:            "JP",
				Specs:                  "1 vCPU / 1G / 2TB 流量",
				MonthlyCostCents:       4200,
				MonthlyTrafficCapBytes: 2 * tb,
				ApplyURL:               "https://my.vultr.com/deploy/",
				PollURL:                "https://www.vultr.com/pricing/",
				PollMode:               "http",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "按小时计费可随时销毁重建，适合快速扩缩容与弹性补节点",
				Enabled:                true,
			},
			{
				Provider:               "LowEndBox 促销源",
				PlanTitle:              "全球低价 VPS 实时促销 RSS 订阅监控",
				Category:               "low_cost",
				BillingCycle:           "yearly",
				Region:                 "全球多机房（欧美 / 亚太）",
				CountryCode:            "US",
				Specs:                  "自动抓取最新年付特价与高性价比补货情报",
				MonthlyCostCents:       1000,
				MonthlyTrafficCapBytes: 2 * tb,
				ApplyURL:               "https://lowendbox.com/category/virtual-servers/",
				PollURL:                "https://lowendbox.com/feed/",
				PollMode:               "rss_feed",
				PollIntervalMin:        30,
				StockStatus:            "available",
				Notes:                  "RSS 自动轮询源：每次巡检拉取最新一期低价 VPS 促销标题，发现好车直接点击入库",
				Enabled:                true,
			},
		}
		type routeMeta struct {
			routeType string
			ipCost    string
		}
		offerRouteMeta := map[string]routeMeta{
			"Oracle Cloud":           {routeType: "bgp", ipCost: "免费（释放重建）"},
			"Google Cloud":           {routeType: "bgp", ipCost: "免费（临时 IP 重启）"},
			"Microsoft Azure":        {routeType: "bgp", ipCost: "免费（释放重建）"},
			"AWS EC2":                {routeType: "bgp", ipCost: "免费（弹性 IP 释放）"},
			"AWS Activate":           {routeType: "bgp", ipCost: "免费（代金券抵扣）"},
			"Google Cloud Startups":  {routeType: "bgp", ipCost: "免费（代金券抵扣）"},
			"Microsoft Founders Hub": {routeType: "bgp", ipCost: "免费（代金券抵扣）"},
			"DigitalOcean / Linode":  {routeType: "bgp", ipCost: "免费（按小时重建）"},
			"RackNerd":               {routeType: "standard", ipCost: "$3/次"},
			"CloudCone":              {routeType: "standard", ipCost: "$2/次 或按小时重建"},
			"Netcup":                 {routeType: "standard", ipCost: "按合同/付费增购"},
			"IONOS":                  {routeType: "standard", ipCost: "免费（重建实例）"},
			"GreenCloud":             {routeType: "standard", ipCost: "$3/次"},
			"Hetzner Cloud":          {routeType: "standard", ipCost: "免费（按小时重建）"},
			"OVHcloud":               {routeType: "bgp", ipCost: "付费增购额外 IP"},
			"BuyVM (FranTech)":       {routeType: "standard", ipCost: "$3/次 或工单"},
			"Contabo":                {routeType: "standard", ipCost: "按月付费增购 IP"},
			"AWS Lightsail":          {routeType: "bgp", ipCost: "免费（静态 IP 更换）"},
			"Aliyun Intl":            {routeType: "bgp", ipCost: "免费（重建实例）"},
			"Tencent Cloud Intl":     {routeType: "bgp", ipCost: "免费（支持自助换 IP）"},
			"DMIT":                   {routeType: "cn2_gia", ipCost: "$5/次（周期内参考）"},
			"BandwagonHOST":          {routeType: "cn2_gia", ipCost: "$8.79/次（后台一键）"},
			"Vultr":                  {routeType: "standard", ipCost: "免费（按小时重建）"},
			"LowEndBox 促销源":         {routeType: "standard", ipCost: "视具体促销商家"},
		}
		offerConsoleURLs := map[string]string{
			"Oracle Cloud":           "https://cloud.oracle.com/compute/instances",
			"Google Cloud":           "https://console.cloud.google.com/billing",
			"Microsoft Azure":        "https://portal.azure.com/#view/Microsoft_Azure_Billing/SubscriptionsBlade",
			"AWS EC2":                "https://us-east-1.console.aws.amazon.com/billing/home",
			"AWS Activate":           "https://us-east-1.console.aws.amazon.com/billing/home#/credits",
			"Google Cloud Startups":  "https://console.cloud.google.com/billing",
			"Microsoft Founders Hub": "https://portal.startups.microsoft.com/",
			"DigitalOcean / Linode":  "https://cloud.digitalocean.com/account/billing",
			"RackNerd":               "https://my.racknerd.com/clientarea.php?action=addfunds",
			"CloudCone":              "https://app.cloudcone.com/billing",
			"Netcup":                 "https://www.customercontrolpanel.de/",
			"IONOS":                  "https://my.ionos.com/",
			"GreenCloud":             "https://greencloudvps.com/billing/clientarea.php?action=addfunds",
			"Hetzner Cloud":          "https://console.hetzner.com/",
			"OVHcloud":               "https://www.ovhcloud.com/manager/",
			"BuyVM (FranTech)":       "https://my.frantech.ca/clientarea.php?action=addfunds",
			"Contabo":                "https://my.contabo.com/",
			"AWS Lightsail":          "https://lightsail.aws.amazon.com/ls/webapp/home/instances",
			"Aliyun Intl":            "https://billing-cost.console.alibabacloud.com/home",
			"Tencent Cloud Intl":     "https://console.tencentcloud.com/lighthouse/instance/index",
			"DMIT":                   "https://www.dmit.io/clientarea.php?action=addfunds",
			"BandwagonHOST":          "https://bwh81.net/clientarea.php?action=addfunds",
			"Vultr":                  "https://my.vultr.com/billing/",
			"LowEndBox 促销源":         "https://lowendbox.com/category/virtual-servers/",
		}
		for _, off := range offers {
			if m, ok := offerRouteMeta[off.Provider]; ok {
				if off.RouteType == "" {
					off.RouteType = m.routeType
				}
				if off.IPChangeCostNote == "" {
					off.IPChangeCostNote = m.ipCost
				}
			}
			if cu, ok := offerConsoleURLs[off.Provider]; ok && off.ConsoleURL == "" {
				off.ConsoleURL = cu
			}
			var existing model.VpsOffer
			err := db.Where("provider = ? AND plan_title = ?", off.Provider, off.PlanTitle).First(&existing).Error
			if err == gorm.ErrRecordNotFound {
				_ = db.Create(&off).Error
			} else if err == nil {
				changed := false
				if existing.ConsoleURL == "" && off.ConsoleURL != "" {
					existing.ConsoleURL = off.ConsoleURL
					changed = true
				}
				if existing.PollMode == "" {
					existing.PollMode = off.PollMode
					changed = true
				}
				if existing.BillingCycle == "" {
					existing.BillingCycle = off.BillingCycle
					changed = true
				}
				if existing.InStockKeyword == "" && off.InStockKeyword != "" {
					existing.InStockKeyword = off.InStockKeyword
					changed = true
				}
				if existing.OutOfStockKeyword == "" && off.OutOfStockKeyword != "" {
					existing.OutOfStockKeyword = off.OutOfStockKeyword
					changed = true
				}
				if (existing.RouteType == "" || existing.RouteType == "standard") && off.RouteType != "" && off.RouteType != "standard" {
					existing.RouteType = off.RouteType
					changed = true
				} else if existing.RouteType == "" && off.RouteType != "" {
					existing.RouteType = off.RouteType
					changed = true
				}
				if (existing.IPChangeCostNote == "" || existing.IPChangeCostNote == "按厂商政策") && off.IPChangeCostNote != "" {
					existing.IPChangeCostNote = off.IPChangeCostNote
					changed = true
				}
				if off.Provider == "AWS EC2" && existing.Notes == "大厂免费起步资源，务必配置 AWS Budgets 零超支告警" {
					existing.Notes = off.Notes
					changed = true
				}
				legacyApplyURLs := map[string]bool{
					"https://www.oracle.com/cloud/free/":           true,
					"https://cloud.google.com/free":                true,
					"https://azure.microsoft.com/free/":            true,
					"https://aws.amazon.com/free/":                 true,
					"https://aws.amazon.com/activate/":             true,
					"https://cloud.google.com/startup":             true,
					"https://www.microsoft.com/en-us/startups":     true,
					"https://www.digitalocean.com/pricing/droplets": true,
					"https://www.racknerd.com/BlackFriday/":        true,
					"https://app.cloudcone.com/vps/offers":         true,
					"https://www.netcup.com/en/server/vps":         true,
					"https://www.ionos.com/servers/vps":            true,
					"https://www.hetzner.com/cloud/":               true,
					"https://www.ovhcloud.com/en/vps/":             true,
					"https://contabo.com/en/vps/":                  true,
					"https://aws.amazon.com/lightsail/pricing/":    true,
					"https://www.alibabacloud.com/product/swas":    true,
					"https://www.tencentcloud.com/products/lighthouse": true,
					"https://bwh81.net/cart.php":                   true,
					"https://www.vultr.com/pricing/":               true,
					"https://lowendbox.com/":                       true,
				}
				if legacyApplyURLs[existing.ApplyURL] && existing.ApplyURL != off.ApplyURL {
					existing.ApplyURL = off.ApplyURL
					changed = true
				}
				legacyPollURLs := map[string]bool{
					"https://azure.microsoft.com/free/":     true,
					"https://aws.amazon.com/activate/":      true,
					"https://www.racknerd.com/BlackFriday/": true,
					"https://app.cloudcone.com/vps/offers":  true,
					"https://www.netcup.com/en/server/vps":  true,
					"https://contabo.com/en/vps/":           true,
					"https://bwh81.net/cart.php":            true,
				}
				if legacyPollURLs[existing.PollURL] && existing.PollURL != off.PollURL {
					existing.PollURL = off.PollURL
					changed = true
				}
				if changed {
					_ = db.Save(&existing).Error
				}
			}
		}
	}

	return nil
}

// stageLocalAndroidAPK copies the locally built release APK into ./data/releases so both
// the Admin Console and Official Website serve a real SHA256-verified downloadable APK.
func stageLocalAndroidAPK(targetName string) (int64, string, bool) {
	candidates := []string{
		filepath.Join("..", "..", "apps", "client-flutter", "build", "app", "outputs", "flutter-apk", "app-release.apk"),
		filepath.Join("data", "releases", targetName),
	}
	var srcPath string
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 1024*1024 {
			srcPath = p
			break
		}
	}
	if srcPath == "" {
		return 0, "", false
	}
	dstDir := filepath.Join("data", "releases")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return 0, "", false
	}
	dstPath := filepath.Join(dstDir, targetName)
	if filepath.Clean(srcPath) != filepath.Clean(dstPath) {
		in, err := os.Open(srcPath)
		if err != nil {
			return 0, "", false
		}
		out, err := os.Create(dstPath)
		if err != nil {
			_ = in.Close()
			return 0, "", false
		}
		_, copyErr := io.Copy(out, in)
		_ = in.Close()
		_ = out.Close()
		if copyErr != nil {
			return 0, "", false
		}
	}
	f, err := os.Open(dstPath)
	if err != nil {
		return 0, "", false
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", false
	}
	return n, hex.EncodeToString(h.Sum(nil)), true
}
