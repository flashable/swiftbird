package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

type AnalyticsService struct {
	db    *gorm.DB
	state store.StateStore
}

func NewAnalyticsService(db *gorm.DB, state store.StateStore) *AnalyticsService {
	return &AnalyticsService{db: db, state: state}
}

type geoPoint struct {
	NameZH string
	Lat    float64
	Lon    float64
}

var countryGeoMap = map[string]geoPoint{
	"HK": {NameZH: "中国香港", Lat: 22.32, Lon: 114.17},
	"TW": {NameZH: "中国台湾", Lat: 25.03, Lon: 121.56},
	"MO": {NameZH: "中国澳门", Lat: 22.19, Lon: 113.54},
	"CN": {NameZH: "中国大陆", Lat: 31.23, Lon: 121.47},
	"SG": {NameZH: "新加坡", Lat: 1.35, Lon: 103.82},
	"JP": {NameZH: "日本", Lat: 35.68, Lon: 139.69},
	"KR": {NameZH: "韩国", Lat: 37.57, Lon: 126.98},
	"US": {NameZH: "美国", Lat: 37.39, Lon: -122.08},
	"CA": {NameZH: "加拿大", Lat: 43.65, Lon: -79.38},
	"GB": {NameZH: "英国", Lat: 51.51, Lon: -0.13},
	"UK": {NameZH: "英国", Lat: 51.51, Lon: -0.13},
	"DE": {NameZH: "德国", Lat: 50.11, Lon: 8.68},
	"FR": {NameZH: "法国", Lat: 48.86, Lon: 2.35},
	"NL": {NameZH: "荷兰", Lat: 52.37, Lon: 4.90},
	"CH": {NameZH: "瑞士", Lat: 47.37, Lon: 8.54},
	"SE": {NameZH: "瑞典", Lat: 59.33, Lon: 18.07},
	"FI": {NameZH: "芬兰", Lat: 60.17, Lon: 24.94},
	"IE": {NameZH: "爱尔兰", Lat: 53.35, Lon: -6.26},
	"IT": {NameZH: "意大利", Lat: 45.46, Lon: 9.19},
	"ES": {NameZH: "西班牙", Lat: 40.42, Lon: -3.70},
	"PL": {NameZH: "波兰", Lat: 52.23, Lon: 21.01},
	"AU": {NameZH: "澳大利亚", Lat: -33.87, Lon: 151.21},
	"NZ": {NameZH: "新西兰", Lat: -36.85, Lon: 174.76},
	"IN": {NameZH: "印度", Lat: 19.08, Lon: 72.88},
	"MY": {NameZH: "马来西亚", Lat: 3.14, Lon: 101.69},
	"TH": {NameZH: "泰国", Lat: 13.76, Lon: 100.50},
	"VN": {NameZH: "越南", Lat: 10.82, Lon: 106.63},
	"PH": {NameZH: "菲律宾", Lat: 14.60, Lon: 120.98},
	"ID": {NameZH: "印度尼西亚", Lat: -6.21, Lon: 106.85},
	"TR": {NameZH: "土耳其", Lat: 41.01, Lon: 28.98},
	"AE": {NameZH: "阿联酋", Lat: 25.20, Lon: 55.27},
	"RU": {NameZH: "俄罗斯", Lat: 55.76, Lon: 37.62},
	"BR": {NameZH: "巴西", Lat: -23.55, Lon: -46.63},
	"MX": {NameZH: "墨西哥", Lat: 19.43, Lon: -99.13},
	"ZA": {NameZH: "南非", Lat: -26.20, Lon: 28.05},
}

func lookupCountryGeo(code string) geoPoint {
	cc := strings.ToUpper(strings.TrimSpace(code))
	if pt, ok := countryGeoMap[cc]; ok {
		return pt
	}
	if cc == "" {
		cc = "UN"
	}
	return geoPoint{NameZH: cc, Lat: 20, Lon: 0}
}

func RecordNodeHourlyTraffic(db *gorm.DB, node *model.Node, uploadBytes, downloadBytes int64) {
	if db == nil || node == nil || node.ID == 0 {
		return
	}
	total := uploadBytes + downloadBytes
	if total <= 0 {
		return
	}
	now := time.Now().UTC()
	bucket := now.Truncate(time.Hour)
	row := model.NodeHourlyMetric{
		BucketHour:    bucket,
		NodeID:        node.ID,
		NodeUID:       node.NodeUID,
		CountryCode:   strings.ToUpper(strings.TrimSpace(node.CountryCode)),
		Region:        node.Region,
		UploadBytes:   uploadBytes,
		DownloadBytes: downloadBytes,
		TotalBytes:    total,
		UpdatedAt:     now,
	}
	_ = db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "bucket_hour"}, {Name: "node_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"upload_bytes":   gorm.Expr("upload_bytes + ?", uploadBytes),
			"download_bytes": gorm.Expr("download_bytes + ?", downloadBytes),
			"total_bytes":    gorm.Expr("total_bytes + ?", total),
			"country_code":   row.CountryCode,
			"region":         row.Region,
			"updated_at":     now,
		}),
	}).Create(&row).Error
}

func RecordNodeHourlyHeartbeat(db *gorm.DB, node *model.Node) {
	if db == nil || node == nil || node.ID == 0 {
		return
	}
	now := time.Now().UTC()
	bucket := now.Truncate(time.Hour)
	latSample := int64(0)
	if node.LatencyMs > 0 {
		latSample = int64(node.LatencyMs)
	}
	row := model.NodeHourlyMetric{
		BucketHour:   bucket,
		NodeID:       node.ID,
		NodeUID:      node.NodeUID,
		CountryCode:  strings.ToUpper(strings.TrimSpace(node.CountryCode)),
		Region:       node.Region,
		PeakOnline:   node.OnlineUsers,
		PeakLoadPct:  node.LoadPercent,
		LatencySumMs: latSample,
		SampleCount:  1,
		UpdatedAt:    now,
	}
	_ = db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "bucket_hour"}, {Name: "node_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"peak_online":    gorm.Expr("CASE WHEN peak_online < ? THEN ? ELSE peak_online END", node.OnlineUsers, node.OnlineUsers),
			"peak_load_pct":  gorm.Expr("CASE WHEN peak_load_pct < ? THEN ? ELSE peak_load_pct END", node.LoadPercent, node.LoadPercent),
			"latency_sum_ms": gorm.Expr("latency_sum_ms + ?", latSample),
			"sample_count":   gorm.Expr("sample_count + 1"),
			"country_code":   row.CountryCode,
			"region":         row.Region,
			"updated_at":     now,
		}),
	}).Create(&row).Error
}

func RecordNodeHourlyConnection(db *gorm.DB, node *model.Node) {
	if db == nil || node == nil || node.ID == 0 {
		return
	}
	now := time.Now().UTC()
	bucket := now.Truncate(time.Hour)
	row := model.NodeHourlyMetric{
		BucketHour:  bucket,
		NodeID:      node.ID,
		NodeUID:     node.NodeUID,
		CountryCode: strings.ToUpper(strings.TrimSpace(node.CountryCode)),
		Region:      node.Region,
		Connections: 1,
		UpdatedAt:   now,
	}
	_ = db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "bucket_hour"}, {Name: "node_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"connections":  gorm.Expr("connections + 1"),
			"country_code": row.CountryCode,
			"region":       row.Region,
			"updated_at":   now,
		}),
	}).Create(&row).Error
}

// --- Response DTOs ---

type DailyTrendPoint struct {
	Date         string `json:"date"`
	NewUsers     int    `json:"new_users"`
	PaidOrders   int    `json:"paid_orders"`
	RevenueCents int64  `json:"revenue_cents"`
	TrafficBytes int64  `json:"traffic_bytes"`
	Connections  int64  `json:"connections"`
}

type PlatformStat struct {
	Platform string `json:"platform"`
	Count    int    `json:"count"`
}

type FunnelStep struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Count int     `json:"count"`
	Rate  float64 `json:"rate"`
}

type UserAnalytics struct {
	Total             int               `json:"total"`
	NewInRange        int               `json:"new_in_range"`
	PrevNewInRange    int               `json:"prev_new_in_range"`
	EmailBound        int               `json:"email_bound"`
	GuestOnly         int               `json:"guest_only"`
	PaidActive        int               `json:"paid_active"`
	TrialActive       int               `json:"trial_active"`
	Expired           int               `json:"expired"`
	Banned            int               `json:"banned"`
	ConversionRatePct float64           `json:"conversion_rate_pct"`
	OnlineDevices     int               `json:"online_devices"`
	DailyTrend        []DailyTrendPoint `json:"daily_trend"`
	Platforms         []PlatformStat    `json:"platforms"`
	Funnel            []FunnelStep      `json:"funnel"`
}

type NodeAnalyticsItem struct {
	ID                      uint    `json:"id"`
	NodeUID                 string  `json:"node_uid"`
	Name                    string  `json:"name"`
	CountryCode             string  `json:"country_code"`
	CountryName             string  `json:"country_name"`
	Region                  string  `json:"region"`
	Provider                string  `json:"provider"`
	RouteType               string  `json:"route_type"`
	Status                  string  `json:"status"`
	Lat                     float64 `json:"lat"`
	Lon                     float64 `json:"lon"`
	MonthlyCostCents        int64   `json:"monthly_cost_cents"`
	MonthlyTrafficCapBytes  int64   `json:"monthly_traffic_cap_bytes"`
	MonthlyTrafficUsedBytes int64   `json:"monthly_traffic_used_bytes"`
	RangeTrafficBytes       int64   `json:"range_traffic_bytes"`
	RangeConnections        int64   `json:"range_connections"`
	TrafficUsagePct         int     `json:"traffic_usage_pct"`
	CostPerGBCents          float64 `json:"cost_per_gb_cents"`
	TrafficMultiplier       float64 `json:"traffic_multiplier"`
	OnlineUsers             int     `json:"online_users"`
	LoadPercent             int     `json:"load_percent"`
	LatencyMs               int     `json:"latency_ms"`
	HealthScore             int     `json:"health_score"`
}

type RegionAnalyticsItem struct {
	CountryCode             string  `json:"country_code"`
	CountryName             string  `json:"country_name"`
	Lat                     float64 `json:"lat"`
	Lon                     float64 `json:"lon"`
	NodeCount               int     `json:"node_count"`
	OnlineNodeCount         int     `json:"online_node_count"`
	OnlineUsers             int     `json:"online_users"`
	RangeTrafficBytes       int64   `json:"range_traffic_bytes"`
	MonthlyTrafficUsedBytes int64   `json:"monthly_traffic_used_bytes"`
	RangeConnections        int64   `json:"range_connections"`
	AvgLoadPct              int     `json:"avg_load_pct"`
	AvgLatencyMs            int     `json:"avg_latency_ms"`
	MonthlyCostCents        int64   `json:"monthly_cost_cents"`
	PrimaryStatus           string  `json:"primary_status"` // online | degraded | offline | maintenance
}

type HourlyTrafficPoint struct {
	Hour        int    `json:"hour"`
	Label       string `json:"label"`
	TotalBytes  int64  `json:"total_bytes"`
	AvgBytes    int64  `json:"avg_bytes"`
	Connections int64  `json:"connections"`
	PeakOnline  int    `json:"peak_online"`
	PeakLoadPct int    `json:"peak_load_pct"`
	IsPeak      bool   `json:"is_peak"`
	IsOffPeak   bool   `json:"is_off_peak"`
}

type HourlyTrafficProfile struct {
	HasTrafficSamples bool                 `json:"has_traffic_samples"`
	TotalRangeBytes   int64                `json:"total_range_bytes"`
	PeakHours         []int                `json:"peak_hours"`
	OffPeakHours      []int                `json:"off_peak_hours"`
	PeakWindowLabel   string               `json:"peak_window_label"`
	OffPeakLabel      string               `json:"off_peak_label"`
	PeakToTroughRatio float64              `json:"peak_to_trough_ratio"`
	Hours             []HourlyTrafficPoint `json:"hours"`
}

type PlanAnalyticsItem struct {
	ID             uint   `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	PriceCents     int64  `json:"price_cents"`
	DurationDays   int    `json:"duration_days"`
	Enabled        bool   `json:"enabled"`
	OrderCount     int    `json:"order_count"`
	RevenueCents   int64  `json:"revenue_cents"`
	ActiveSubCount int    `json:"active_sub_count"`
}

type CouponAnalyticsItem struct {
	ID                 uint   `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	DiscountType       string `json:"discount_type"`
	DiscountValue      int64  `json:"discount_value"`
	UsedCount          int    `json:"used_count"`
	MaxUses            int    `json:"max_uses"`
	Enabled            bool   `json:"enabled"`
	RevenueCents       int64  `json:"revenue_cents"`
	DiscountGivenCents int64  `json:"discount_given_cents"`
}

type ChannelStat struct {
	Channel      string `json:"channel"`
	Count        int    `json:"count"`
	RevenueCents int64  `json:"revenue_cents"`
}

type CommerceAnalytics struct {
	RangeRevenueCents     int64                 `json:"range_revenue_cents"`
	PrevRangeRevenueCents int64                 `json:"prev_range_revenue_cents"`
	RangeOrders           int                   `json:"range_orders"`
	ArpuCents             int64                 `json:"arpu_cents"`
	MonthlyNodeCostCents  int64                 `json:"monthly_node_cost_cents"`
	GrossMarginPct        float64               `json:"gross_margin_pct"`
	Plans                 []PlanAnalyticsItem   `json:"plans"`
	Coupons               []CouponAnalyticsItem `json:"coupons"`
	Channels              []ChannelStat         `json:"channels"`
}

type AnalyticsRecommendation struct {
	ID          string         `json:"id"`
	Category    string         `json:"category"` // node | pricing | coupon | capacity
	Severity    string         `json:"severity"` // critical | warning | info
	Title       string         `json:"title"`
	Reason      string         `json:"reason"`
	MetricBadge string         `json:"metric_badge"`
	ActionLabel string         `json:"action_label"`
	ActionType  string         `json:"action_type"` // update_node | update_plan | create_coupon | toggle_coupon | open_vps_pool | open_nodes | open_plans
	TargetID    uint           `json:"target_id,omitempty"`
	Payload     map[string]any `json:"payload,omitempty"`
}

type UserLocationItem struct {
	Key            string   `json:"key"`
	CountryCode    string   `json:"country_code"`
	CountryName    string   `json:"country_name"`
	City           string   `json:"city"`
	Lat            float64  `json:"lat"`
	Lon            float64  `json:"lon"`
	DeviceCount    int      `json:"device_count"`
	OnlineCount    int      `json:"online_count"`
	UserCount      int      `json:"user_count"`
	ConnectedNodes []string `json:"connected_nodes,omitempty"`
	Platforms      []string `json:"platforms,omitempty"`
	SampleIP       string   `json:"sample_ip,omitempty"`
	LastActiveAt   string   `json:"last_active_at"`
}

type geoIPResult struct {
	OK          bool
	CountryCode string
	CountryName string
	City        string
	Lat         float64
	Lon         float64
	ExpiresAt   time.Time
}

var (
	geoIPMu    sync.RWMutex
	geoIPCache = map[string]geoIPResult{}
	geoIPHTTP  = &http.Client{Timeout: 2500 * time.Millisecond}
)

func isPublicRoutableIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return true
}

func maskIP(raw string) string {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("%d.%d.*.*", v4[0], v4[1])
	}
	parts := strings.Split(ip.String(), ":")
	if len(parts) >= 2 {
		return parts[0] + ":" + parts[1] + "::*"
	}
	return ""
}

func lookupIPGeos(ctx context.Context, ips []string) map[string]geoIPResult {
	now := time.Now().UTC()
	out := make(map[string]geoIPResult, len(ips))
	var missing []string
	seen := make(map[string]struct{}, len(ips))
	geoIPMu.RLock()
	for _, raw := range ips {
		ip := strings.TrimSpace(raw)
		if !isPublicRoutableIP(ip) {
			continue
		}
		if _, dup := seen[ip]; dup {
			continue
		}
		seen[ip] = struct{}{}
		if cached, ok := geoIPCache[ip]; ok && cached.ExpiresAt.After(now) {
			if cached.OK {
				out[ip] = cached
			}
			continue
		}
		missing = append(missing, ip)
	}
	geoIPMu.RUnlock()

	if len(missing) == 0 {
		return out
	}

	// Query up to 100 unique IPs per batch via ip-api.com (non-blocking 2.5s timeout).
	for i := 0; i < len(missing); i += 100 {
		end := i + 100
		if end > len(missing) {
			end = len(missing)
		}
		chunk := missing[i:end]
		bodyBytes, err := json.Marshal(chunk)
		if err != nil {
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://ip-api.com/batch?lang=zh-CN&fields=status,country,countryCode,regionName,city,lat,lon,query", bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := geoIPHTTP.Do(req)
		if err != nil {
			cancel()
			geoIPMu.Lock()
			for _, ip := range chunk {
				geoIPCache[ip] = geoIPResult{OK: false, ExpiresAt: now.Add(15 * time.Minute)}
			}
			geoIPMu.Unlock()
			continue
		}
		var rows []struct {
			Status      string  `json:"status"`
			Country     string  `json:"country"`
			CountryCode string  `json:"countryCode"`
			RegionName  string  `json:"regionName"`
			City        string  `json:"city"`
			Lat         float64 `json:"lat"`
			Lon         float64 `json:"lon"`
			Query       string  `json:"query"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&rows)
		_ = resp.Body.Close()
		cancel()
		if decodeErr != nil || resp.StatusCode != http.StatusOK {
			geoIPMu.Lock()
			for _, ip := range chunk {
				geoIPCache[ip] = geoIPResult{OK: false, ExpiresAt: now.Add(15 * time.Minute)}
			}
			geoIPMu.Unlock()
			continue
		}
		geoIPMu.Lock()
		for _, r := range rows {
			ip := strings.TrimSpace(r.Query)
			if ip == "" {
				continue
			}
			if r.Status == "success" && (r.Lat != 0 || r.Lon != 0) {
				city := strings.TrimSpace(r.City)
				if city == "" {
					city = strings.TrimSpace(r.RegionName)
				}
				country := strings.TrimSpace(r.Country)
				if country == "" {
					country = lookupCountryGeo(r.CountryCode).NameZH
				}
				res := geoIPResult{
					OK:          true,
					CountryCode: strings.ToUpper(strings.TrimSpace(r.CountryCode)),
					CountryName: country,
					City:        city,
					Lat:         r.Lat,
					Lon:         r.Lon,
					ExpiresAt:   now.Add(24 * time.Hour),
				}
				geoIPCache[ip] = res
				out[ip] = res
			} else {
				geoIPCache[ip] = geoIPResult{OK: false, ExpiresAt: now.Add(30 * time.Minute)}
			}
		}
		geoIPMu.Unlock()
	}
	return out
}

func buildUserLocations(ctx context.Context, devices []model.UserDevice, sessions []store.OnlineSession, cutoff time.Time) []UserLocationItem {
	type devRec struct {
		userID     uint
		deviceUID  string
		platform   string
		ip         string
		online     bool
		nodeUID    string
		lastActive time.Time
	}
	byDevice := make(map[string]*devRec)
	var ips []string
	for _, d := range devices {
		if d.Revoked {
			continue
		}
		ip := strings.TrimSpace(d.LastIP)
		if !isPublicRoutableIP(ip) || d.LastActiveAt.Before(cutoff) {
			continue
		}
		key := fmt.Sprintf("%d:%s", d.UserID, d.DeviceUID)
		byDevice[key] = &devRec{
			userID:     d.UserID,
			deviceUID:  d.DeviceUID,
			platform:   strings.ToLower(strings.TrimSpace(d.Platform)),
			ip:         ip,
			lastActive: d.LastActiveAt,
		}
		ips = append(ips, ip)
	}
	for _, s := range sessions {
		ip := strings.TrimSpace(s.ClientIP)
		key := fmt.Sprintf("%d:%s", s.UserID, s.DeviceUID)
		if rec, ok := byDevice[key]; ok {
			rec.online = true
			rec.nodeUID = s.NodeUID
			if isPublicRoutableIP(ip) {
				rec.ip = ip
				ips = append(ips, ip)
			}
			if s.ConnectedAt.After(rec.lastActive) {
				rec.lastActive = s.ConnectedAt
			}
		} else if isPublicRoutableIP(ip) {
			byDevice[key] = &devRec{
				userID:     s.UserID,
				deviceUID:  s.DeviceUID,
				platform:   strings.ToLower(strings.TrimSpace(s.Platform)),
				ip:         ip,
				online:     true,
				nodeUID:    s.NodeUID,
				lastActive: s.ConnectedAt,
			}
			ips = append(ips, ip)
		}
	}
	if len(ips) == 0 {
		return []UserLocationItem{}
	}

	geoMap := lookupIPGeos(ctx, ips)
	type agg struct {
		item      UserLocationItem
		users     map[uint]struct{}
		platforms map[string]struct{}
		nodes     map[string]struct{}
		latest    time.Time
	}
	groups := make(map[string]*agg)
	for _, rec := range byDevice {
		geo, ok := geoMap[rec.ip]
		if !ok {
			continue
		}
		cityLabel := geo.City
		if cityLabel == "" {
			cityLabel = geo.CountryName
		}
		gKey := geo.CountryCode + "|" + cityLabel
		a, exists := groups[gKey]
		if !exists {
			a = &agg{
				item: UserLocationItem{
					Key:         gKey,
					CountryCode: geo.CountryCode,
					CountryName: geo.CountryName,
					City:        cityLabel,
					Lat:         geo.Lat,
					Lon:         geo.Lon,
					SampleIP:    maskIP(rec.ip),
				},
				users:     make(map[uint]struct{}),
				platforms: make(map[string]struct{}),
				nodes:     make(map[string]struct{}),
			}
			groups[gKey] = a
		}
		a.item.DeviceCount++
		if rec.online {
			a.item.OnlineCount++
		}
		a.users[rec.userID] = struct{}{}
		if rec.platform != "" {
			a.platforms[rec.platform] = struct{}{}
		}
		if rec.nodeUID != "" {
			a.nodes[rec.nodeUID] = struct{}{}
		}
		if rec.lastActive.After(a.latest) {
			a.latest = rec.lastActive
			a.item.LastActiveAt = rec.lastActive.UTC().Format(time.RFC3339)
			a.item.SampleIP = maskIP(rec.ip)
		}
	}

	result := make([]UserLocationItem, 0, len(groups))
	for _, a := range groups {
		a.item.UserCount = len(a.users)
		for p := range a.platforms {
			a.item.Platforms = append(a.item.Platforms, p)
		}
		sort.Strings(a.item.Platforms)
		for n := range a.nodes {
			a.item.ConnectedNodes = append(a.item.ConnectedNodes, n)
		}
		sort.Strings(a.item.ConnectedNodes)
		result = append(result, a.item)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].OnlineCount != result[j].OnlineCount {
			return result[i].OnlineCount > result[j].OnlineCount
		}
		if result[i].DeviceCount != result[j].DeviceCount {
			return result[i].DeviceCount > result[j].DeviceCount
		}
		return result[i].LastActiveAt > result[j].LastActiveAt
	})
	return result
}

type AdminAnalytics struct {
	RangeDays       int                       `json:"range_days"`
	TZOffsetMin     int                       `json:"tz_offset_min"`
	GeneratedAt     time.Time                 `json:"generated_at"`
	Users           UserAnalytics             `json:"users"`
	Nodes           []NodeAnalyticsItem       `json:"nodes"`
	Regions         []RegionAnalyticsItem     `json:"regions"`
	UserLocations   []UserLocationItem        `json:"user_locations"`
	HourlyProfile   HourlyTrafficProfile      `json:"hourly_profile"`
	Commerce        CommerceAnalytics         `json:"commerce"`
	Recommendations []AnalyticsRecommendation `json:"recommendations"`
}

func (s *AnalyticsService) GetAnalytics(ctx context.Context, rangeDays int, tzOffsetMin int) (*AdminAnalytics, error) {
	if rangeDays != 7 && rangeDays != 14 && rangeDays != 30 {
		rangeDays = 7
	}
	if tzOffsetMin < -720 || tzOffsetMin > 840 {
		tzOffsetMin = 480
	}
	loc := time.FixedZone("LOCAL", tzOffsetMin*60)
	nowUTC := time.Now().UTC()
	nowLocal := nowUTC.In(loc)
	todayLocal := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	startLocal := todayLocal.AddDate(0, 0, -(rangeDays - 1))
	prevStartLocal := startLocal.AddDate(0, 0, -rangeDays)
	startUTC := startLocal.UTC()

	// Prepare daily trend map
	dailyIdx := make(map[string]int, rangeDays)
	dailyTrend := make([]DailyTrendPoint, rangeDays)
	for i := 0; i < rangeDays; i++ {
		d := startLocal.AddDate(0, 0, i).Format("01-02")
		dailyTrend[i] = DailyTrendPoint{Date: d}
		dailyIdx[startLocal.AddDate(0, 0, i).Format("2006-01-02")] = i
	}

	// 1. Users & Subscriptions & Devices
	var users []model.User
	_ = s.db.Where("role <> ?", "admin").Find(&users).Error
	var subs []model.Subscription
	_ = s.db.Find(&subs).Error
	var devices []model.UserDevice
	_ = s.db.Find(&devices).Error

	ua := UserAnalytics{Total: len(users), DailyTrend: dailyTrend}
	for _, u := range users {
		if u.Email != nil && strings.TrimSpace(*u.Email) != "" {
			ua.EmailBound++
		} else {
			ua.GuestOnly++
		}
		if u.Status == "banned" {
			ua.Banned++
		}
		localCreated := u.CreatedAt.In(loc)
		if !localCreated.Before(startLocal) {
			ua.NewInRange++
			if idx, ok := dailyIdx[localCreated.Format("2006-01-02")]; ok {
				ua.DailyTrend[idx].NewUsers++
			}
		} else if !localCreated.Before(prevStartLocal) {
			ua.PrevNewInRange++
		}
	}

	planActiveSubs := make(map[uint]int)
	for _, sub := range subs {
		if sub.Status == "active" && sub.ExpireAt.After(nowUTC) {
			ua.PaidActive++
			if sub.PlanID != nil {
				planActiveSubs[*sub.PlanID]++
			}
		} else if sub.Status == "trial" && sub.ExpireAt.After(nowUTC) {
			ua.TrialActive++
		} else {
			ua.Expired++
		}
	}

	platCounts := make(map[string]int)
	for _, dev := range devices {
		p := strings.ToLower(strings.TrimSpace(dev.Platform))
		if p == "" {
			p = "unknown"
		}
		platCounts[p]++
	}
	for p, cnt := range platCounts {
		ua.Platforms = append(ua.Platforms, PlatformStat{Platform: p, Count: cnt})
	}
	sort.Slice(ua.Platforms, func(i, j int) bool { return ua.Platforms[i].Count > ua.Platforms[j].Count })
	if ua.Platforms == nil {
		ua.Platforms = []PlatformStat{}
	}

	onlineSessions, _ := s.state.ListAllOnlineSessions(ctx)
	ua.OnlineDevices = len(onlineSessions)
	liveOnlineByNode := make(map[string]int)
	for _, sess := range onlineSessions {
		liveOnlineByNode[sess.NodeUID]++
	}

	// 2. Orders, Plans, Coupons
	var orders []model.Order
	_ = s.db.Find(&orders).Error
	var plans []model.Plan
	_ = s.db.Order("sort_order asc, id asc").Find(&plans).Error
	var coupons []model.Coupon
	_ = s.db.Order("id desc").Find(&coupons).Error

	ca := CommerceAnalytics{}
	orderedUsers := make(map[uint]struct{})
	paidUsers := make(map[uint]struct{})
	planOrderCount := make(map[uint]int)
	planRevenue := make(map[uint]int64)
	couponRevenue := make(map[string]int64)
	couponDiscount := make(map[string]int64)
	channelMap := make(map[string]*ChannelStat)

	for _, o := range orders {
		orderedUsers[o.UserID] = struct{}{}
		isPaid := o.Status == "provisioned" || o.Status == "paid"
		if isPaid {
			paidUsers[o.UserID] = struct{}{}
		}
		refTime := o.CreatedAt
		if o.PaidAt != nil {
			refTime = *o.PaidAt
		}
		localT := refTime.In(loc)
		if isPaid && !localT.Before(startLocal) {
			ca.RangeOrders++
			ca.RangeRevenueCents += o.AmountCents
			planOrderCount[o.PlanID]++
			planRevenue[o.PlanID] += o.AmountCents
			if code := strings.ToUpper(strings.TrimSpace(o.CouponCode)); code != "" {
				couponRevenue[code] += o.AmountCents
				couponDiscount[code] += o.DiscountCents
			}
			ch := o.Channel
			if ch == "" {
				ch = "other"
			}
			if _, ok := channelMap[ch]; !ok {
				channelMap[ch] = &ChannelStat{Channel: ch}
			}
			channelMap[ch].Count++
			channelMap[ch].RevenueCents += o.AmountCents
			if idx, ok := dailyIdx[localT.Format("2006-01-02")]; ok {
				ua.DailyTrend[idx].PaidOrders++
				ua.DailyTrend[idx].RevenueCents += o.AmountCents
			}
		} else if isPaid && !localT.Before(prevStartLocal) {
			ca.PrevRangeRevenueCents += o.AmountCents
		}
	}

	if ua.Total > 0 {
		ua.ConversionRatePct = round1(float64(len(paidUsers)) * 100 / float64(ua.Total))
	}
	if len(paidUsers) > 0 {
		ca.ArpuCents = ca.RangeRevenueCents / int64(len(paidUsers))
	}

	pctOf := func(n int) float64 {
		if ua.Total == 0 {
			return 0
		}
		return round1(float64(n) * 100 / float64(ua.Total))
	}
	ua.Funnel = []FunnelStep{
		{Key: "registered", Label: "总注册用户", Count: ua.Total, Rate: 100},
		{Key: "email_bound", Label: "已绑定邮箱", Count: ua.EmailBound, Rate: pctOf(ua.EmailBound)},
		{Key: "ordered", Label: "发起过下单", Count: len(orderedUsers), Rate: pctOf(len(orderedUsers))},
		{Key: "paid", Label: "完成付费", Count: len(paidUsers), Rate: pctOf(len(paidUsers))},
	}

	ca.Plans = make([]PlanAnalyticsItem, 0, len(plans))
	for _, p := range plans {
		ca.Plans = append(ca.Plans, PlanAnalyticsItem{
			ID:             p.ID,
			Code:           p.Code,
			Name:           p.Name,
			PriceCents:     p.PriceCents,
			DurationDays:   p.DurationDays,
			Enabled:        p.Enabled,
			OrderCount:     planOrderCount[p.ID],
			RevenueCents:   planRevenue[p.ID],
			ActiveSubCount: planActiveSubs[p.ID],
		})
	}
	ca.Coupons = make([]CouponAnalyticsItem, 0, len(coupons))
	for _, cp := range coupons {
		code := strings.ToUpper(strings.TrimSpace(cp.Code))
		ca.Coupons = append(ca.Coupons, CouponAnalyticsItem{
			ID:                 cp.ID,
			Code:               cp.Code,
			Name:               cp.Name,
			DiscountType:       cp.DiscountType,
			DiscountValue:      cp.DiscountValue,
			UsedCount:          cp.UsedCount,
			MaxUses:            cp.MaxUses,
			Enabled:            cp.Enabled,
			RevenueCents:       couponRevenue[code],
			DiscountGivenCents: couponDiscount[code],
		})
	}
	for _, cs := range channelMap {
		ca.Channels = append(ca.Channels, *cs)
	}
	sort.Slice(ca.Channels, func(i, j int) bool { return ca.Channels[i].RevenueCents > ca.Channels[j].RevenueCents })
	if ca.Channels == nil {
		ca.Channels = []ChannelStat{}
	}

	// 3. Hourly metrics & Nodes & Regions
	var metrics []model.NodeHourlyMetric
	_ = s.db.Where("bucket_hour >= ?", startUTC).Find(&metrics).Error

	nodeRangeTraffic := make(map[uint]int64)
	nodeRangeConns := make(map[uint]int64)
	hours := make([]HourlyTrafficPoint, 24)
	for h := 0; h < 24; h++ {
		hours[h] = HourlyTrafficPoint{
			Hour:  h,
			Label: fmt.Sprintf("%02d:00", h),
		}
	}

	var totalRangeBytes int64
	hasSamples := false
	for _, m := range metrics {
		nodeRangeTraffic[m.NodeID] += m.TotalBytes
		nodeRangeConns[m.NodeID] += m.Connections
		totalRangeBytes += m.TotalBytes
		if m.TotalBytes > 0 || m.Connections > 0 || m.SampleCount > 0 {
			hasSamples = true
		}
		lt := m.BucketHour.In(loc)
		h := lt.Hour()
		hours[h].TotalBytes += m.TotalBytes
		hours[h].Connections += m.Connections
		if m.PeakOnline > hours[h].PeakOnline {
			hours[h].PeakOnline = m.PeakOnline
		}
		if m.PeakLoadPct > hours[h].PeakLoadPct {
			hours[h].PeakLoadPct = m.PeakLoadPct
		}
		if idx, ok := dailyIdx[lt.Format("2006-01-02")]; ok {
			ua.DailyTrend[idx].TrafficBytes += m.TotalBytes
			ua.DailyTrend[idx].Connections += m.Connections
		}
	}
	for h := 0; h < 24; h++ {
		hours[h].AvgBytes = hours[h].TotalBytes / int64(rangeDays)
	}

	profile := HourlyTrafficProfile{
		HasTrafficSamples: hasSamples,
		TotalRangeBytes:   totalRangeBytes,
		PeakHours:         []int{},
		OffPeakHours:      []int{},
		Hours:             hours,
	}
	if hasSamples {
		type hScore struct {
			hour  int
			score float64
		}
		scores := make([]hScore, 24)
		var maxScore, minScore float64
		for h := 0; h < 24; h++ {
			sc := float64(hours[h].TotalBytes)
			if totalRangeBytes == 0 {
				sc = float64(hours[h].Connections)*1000 + float64(hours[h].PeakOnline)*100
			}
			scores[h] = hScore{hour: h, score: sc}
			if h == 0 || sc > maxScore {
				maxScore = sc
			}
			if h == 0 || sc < minScore {
				minScore = sc
			}
		}
		sort.Slice(scores, func(i, j int) bool {
			if scores[i].score != scores[j].score {
				return scores[i].score > scores[j].score
			}
			return scores[i].hour < scores[j].hour
		})
		for i := 0; i < 3 && i < len(scores); i++ {
			if scores[i].score > 0 {
				profile.PeakHours = append(profile.PeakHours, scores[i].hour)
				profile.Hours[scores[i].hour].IsPeak = true
			}
		}
		for i := len(scores) - 1; i >= len(scores)-3 && i >= 0; i-- {
			if !profile.Hours[scores[i].hour].IsPeak {
				profile.OffPeakHours = append(profile.OffPeakHours, scores[i].hour)
				profile.Hours[scores[i].hour].IsOffPeak = true
			}
		}
		sort.Ints(profile.PeakHours)
		sort.Ints(profile.OffPeakHours)
		profile.PeakWindowLabel = formatHourSet(profile.PeakHours)
		profile.OffPeakLabel = formatHourSet(profile.OffPeakHours)
		if minScore > 0 {
			profile.PeakToTroughRatio = round1(maxScore / minScore)
		} else if maxScore > 0 {
			profile.PeakToTroughRatio = round1(maxScore)
		}
	}

	var nodes []model.Node
	_ = s.db.Order("id asc").Find(&nodes).Error

	nodeItems := make([]NodeAnalyticsItem, 0, len(nodes))
	type regionAcc struct {
		item       RegionAnalyticsItem
		loadSum    int
		latSum     int
		latCount   int
		statusRank int
	}
	regMap := make(map[string]*regionAcc)
	providers := make(map[string]int)

	for _, n := range nodes {
		ca.MonthlyNodeCostCents += n.MonthlyCostCents
		prov := strings.TrimSpace(n.Provider)
		if prov == "" {
			prov = "Unknown"
		}
		providers[prov]++

		cc := strings.ToUpper(strings.TrimSpace(n.CountryCode))
		geo := lookupCountryGeo(cc)
		online := n.OnlineUsers
		if live := liveOnlineByNode[n.NodeUID]; live > online {
			online = live
		}
		usagePct := 0
		if n.MonthlyTrafficCapBytes > 0 {
			usagePct = int(n.MonthlyTrafficUsedBytes * 100 / n.MonthlyTrafficCapBytes)
			if usagePct > 100 {
				usagePct = 100
			}
		}
		costPerGB := 0.0
		if n.MonthlyTrafficCapBytes > 0 && n.MonthlyCostCents > 0 {
			gb := float64(n.MonthlyTrafficCapBytes) / (1024 * 1024 * 1024)
			if gb > 0 {
				costPerGB = round2(float64(n.MonthlyCostCents) / gb)
			}
		}
		mult := n.TrafficMultiplier
		if mult <= 0 {
			mult = 1.0
		}

		ni := NodeAnalyticsItem{
			ID:                      n.ID,
			NodeUID:                 n.NodeUID,
			Name:                    n.Name,
			CountryCode:             cc,
			CountryName:             geo.NameZH,
			Region:                  n.Region,
			Provider:                prov,
			RouteType:               n.RouteType,
			Status:                  n.Status,
			Lat:                     geo.Lat,
			Lon:                     geo.Lon,
			MonthlyCostCents:        n.MonthlyCostCents,
			MonthlyTrafficCapBytes:  n.MonthlyTrafficCapBytes,
			MonthlyTrafficUsedBytes: n.MonthlyTrafficUsedBytes,
			RangeTrafficBytes:       nodeRangeTraffic[n.ID],
			RangeConnections:        nodeRangeConns[n.ID],
			TrafficUsagePct:         usagePct,
			CostPerGBCents:          costPerGB,
			TrafficMultiplier:       mult,
			OnlineUsers:             online,
			LoadPercent:             n.LoadPercent,
			LatencyMs:               n.LatencyMs,
			HealthScore:             n.HealthScore,
		}
		nodeItems = append(nodeItems, ni)

		acc, ok := regMap[cc]
		if !ok {
			acc = &regionAcc{
				item: RegionAnalyticsItem{
					CountryCode:   cc,
					CountryName:   geo.NameZH,
					Lat:           geo.Lat,
					Lon:           geo.Lon,
					PrimaryStatus: "offline",
				},
			}
			regMap[cc] = acc
		}
		acc.item.NodeCount++
		if n.Status == "online" || n.Status == "degraded" {
			acc.item.OnlineNodeCount++
		}
		acc.item.OnlineUsers += online
		acc.item.RangeTrafficBytes += ni.RangeTrafficBytes
		acc.item.MonthlyTrafficUsedBytes += ni.MonthlyTrafficUsedBytes
		acc.item.RangeConnections += ni.RangeConnections
		acc.item.MonthlyCostCents += ni.MonthlyCostCents
		acc.loadSum += n.LoadPercent
		if n.LatencyMs > 0 {
			acc.latSum += n.LatencyMs
			acc.latCount++
		}
		rank := statusPriority(n.Status)
		if rank > acc.statusRank {
			acc.statusRank = rank
			acc.item.PrimaryStatus = n.Status
		}
	}

	if ca.RangeRevenueCents > 0 {
		proratedCost := float64(ca.MonthlyNodeCostCents) * float64(rangeDays) / 30.0
		ca.GrossMarginPct = round1((float64(ca.RangeRevenueCents) - proratedCost) * 100 / float64(ca.RangeRevenueCents))
	} else if ca.MonthlyNodeCostCents > 0 {
		ca.GrossMarginPct = -100
	}

	regions := make([]RegionAnalyticsItem, 0, len(regMap))
	for _, acc := range regMap {
		if acc.item.NodeCount > 0 {
			acc.item.AvgLoadPct = acc.loadSum / acc.item.NodeCount
		}
		if acc.latCount > 0 {
			acc.item.AvgLatencyMs = acc.latSum / acc.latCount
		}
		regions = append(regions, acc.item)
	}
	sort.Slice(regions, func(i, j int) bool {
		if regions[i].RangeTrafficBytes != regions[j].RangeTrafficBytes {
			return regions[i].RangeTrafficBytes > regions[j].RangeTrafficBytes
		}
		if regions[i].OnlineUsers != regions[j].OnlineUsers {
			return regions[i].OnlineUsers > regions[j].OnlineUsers
		}
		return regions[i].NodeCount > regions[j].NodeCount
	})

	// 4. Real user location clusters (live online sessions + recent devices)
	userCutoff := nowUTC.AddDate(0, 0, -maxInt(rangeDays, 30))
	userLocations := buildUserLocations(ctx, devices, onlineSessions, userCutoff)

	// 5. Decision recommendations
	recs := buildRecommendations(rangeDays, &ua, nodeItems, &profile, &ca, len(providers))

	return &AdminAnalytics{
		RangeDays:       rangeDays,
		TZOffsetMin:     tzOffsetMin,
		GeneratedAt:     nowUTC,
		Users:           ua,
		Nodes:           nodeItems,
		Regions:         regions,
		UserLocations:   userLocations,
		HourlyProfile:   profile,
		Commerce:        ca,
		Recommendations: recs,
	}, nil
}

func buildRecommendations(
	rangeDays int,
	ua *UserAnalytics,
	nodes []NodeAnalyticsItem,
	profile *HourlyTrafficProfile,
	ca *CommerceAnalytics,
	providerCount int,
) []AnalyticsRecommendation {
	recs := make([]AnalyticsRecommendation, 0, 10)

	// Node congestion & latency & idle cost
	for _, n := range nodes {
		if n.Status == "online" && (n.TrafficUsagePct >= 80 || n.LoadPercent >= 80) {
			nextMult := round1(n.TrafficMultiplier + 0.3)
			if nextMult > 2.0 {
				nextMult = 2.0
			}
			recs = append(recs, AnalyticsRecommendation{
				ID:          fmt.Sprintf("node-hot-%d", n.ID),
				Category:    "node",
				Severity:    "critical",
				Title:       fmt.Sprintf("节点「%s」负载/流量偏高", n.Name),
				Reason:      fmt.Sprintf("当前月流量水位 %d%%、负载 %d%%。建议调高流量倍率至 %.1fx 引导分流，或前往货源池补充同区（%s）节点。", n.TrafficUsagePct, n.LoadPercent, nextMult, n.CountryName),
				MetricBadge: fmt.Sprintf("水位 %d%% · 负载 %d%%", n.TrafficUsagePct, n.LoadPercent),
				ActionLabel: "调整节点",
				ActionType:  "update_node",
				TargetID:    n.ID,
				Payload: map[string]any{
					"status":             "degraded",
					"traffic_multiplier": nextMult,
					"health_score":       maxInt(50, n.HealthScore-20),
				},
			})
		} else if n.Status == "online" && n.LatencyMs >= 220 {
			recs = append(recs, AnalyticsRecommendation{
				ID:          fmt.Sprintf("node-lat-%d", n.ID),
				Category:    "node",
				Severity:    "warning",
				Title:       fmt.Sprintf("节点「%s」探活延迟偏高", n.Name),
				Reason:      fmt.Sprintf("实测延迟 %d ms，可能影响用户连接体验。建议临时切为维护排查或下调健康分。", n.LatencyMs),
				MetricBadge: fmt.Sprintf("%d ms", n.LatencyMs),
				ActionLabel: "切为维护",
				ActionType:  "update_node",
				TargetID:    n.ID,
				Payload: map[string]any{
					"status":       "maintenance",
					"health_score": maxInt(40, n.HealthScore-30),
				},
			})
		} else if n.Status == "online" && n.MonthlyCostCents >= 3000 && n.TrafficUsagePct < 10 && n.OnlineUsers == 0 && n.RangeTrafficBytes == 0 && len(nodes) > 2 {
			recs = append(recs, AnalyticsRecommendation{
				ID:          fmt.Sprintf("node-idle-%d", n.ID),
				Category:    "capacity",
				Severity:    "info",
				Title:       fmt.Sprintf("节点「%s」长期低利用", n.Name),
				Reason:      fmt.Sprintf("月费 ¥%.0f，但近 %d 天无流量上报且当前 0 在线。可降倍率至 0.8x 吸引分流，或在到期前替换为低价方案。", float64(n.MonthlyCostCents)/100, rangeDays),
				MetricBadge: fmt.Sprintf("¥%.0f/月 · 0 在线", float64(n.MonthlyCostCents)/100),
				ActionLabel: "下调倍率引流",
				ActionType:  "update_node",
				TargetID:    n.ID,
				Payload: map[string]any{
					"traffic_multiplier": 0.8,
				},
			})
		}
	}

	// Peak/trough traffic insight
	if profile.HasTrafficSamples && profile.PeakToTroughRatio >= 2.5 && profile.TotalRangeBytes > 0 {
		recs = append(recs, AnalyticsRecommendation{
			ID:          "traffic-peak-ratio",
			Category:    "node",
			Severity:    "warning",
			Title:       fmt.Sprintf("流量峰谷差达 %.1f 倍", profile.PeakToTroughRatio),
			Reason:      fmt.Sprintf("高峰集中在 %s，低谷在 %s。建议高峰时段关注热门地区带宽上限，并对冷门/大流量节点设置 0.8x 倍率平衡负载。", profile.PeakWindowLabel, profile.OffPeakLabel),
			MetricBadge: fmt.Sprintf("高峰 %s", profile.PeakWindowLabel),
			ActionLabel: "查看货源扩容",
			ActionType:  "open_vps_pool",
		})
	}

	// Provider diversification
	if len(nodes) > 0 && providerCount < 3 {
		recs = append(recs, AnalyticsRecommendation{
			ID:          "provider-diversity",
			Category:    "capacity",
			Severity:    "warning",
			Title:       fmt.Sprintf("云商过于集中（仅 %d 家）", providerCount),
			Reason:      "建议将节点分散至至少 3 家不同正规云商，避免单厂账号或机房波动影响全局可用性。",
			MetricBadge: fmt.Sprintf("%d 家云商", providerCount),
			ActionLabel: "去货源池选机",
			ActionType:  "open_vps_pool",
		})
	}

	// Expired users win-back coupon
	hasActiveBackCoupon := false
	hasActiveWelcomeCoupon := false
	for _, cp := range ca.Coupons {
		up := strings.ToUpper(cp.Code)
		if cp.Enabled && strings.HasPrefix(up, "BACK") {
			hasActiveBackCoupon = true
		}
		if cp.Enabled && (strings.HasPrefix(up, "NEW") || strings.HasPrefix(up, "WELCOME")) {
			hasActiveWelcomeCoupon = true
		}
		if cp.Enabled && cp.MaxUses > 0 && float64(cp.UsedCount)/float64(cp.MaxUses) >= 0.8 {
			recs = append(recs, AnalyticsRecommendation{
				ID:          fmt.Sprintf("coupon-low-%d", cp.ID),
				Category:    "coupon",
				Severity:    "info",
				Title:       fmt.Sprintf("优惠券「%s」余量不足", cp.Code),
				Reason:      fmt.Sprintf("已使用 %d / %d 张（%.0f%%）。建议及时补充新券或停用旧券，避免活动中断。", cp.UsedCount, cp.MaxUses, float64(cp.UsedCount)*100/float64(cp.MaxUses)),
				MetricBadge: fmt.Sprintf("%d/%d", cp.UsedCount, cp.MaxUses),
				ActionLabel: "新建续期券",
				ActionType:  "create_coupon",
				Payload: map[string]any{
					"code":            fmt.Sprintf("%sR2", cp.Code),
					"name":            fmt.Sprintf("%s（续期）", cp.Name),
					"discount_type":   cp.DiscountType,
					"discount_value":  cp.DiscountValue,
					"min_order_cents": 0,
					"max_uses":        cp.MaxUses,
					"valid_days":      30,
				},
			})
		}
	}

	if ua.Expired > 0 && !hasActiveBackCoupon {
		recs = append(recs, AnalyticsRecommendation{
			ID:          "coupon-winback",
			Category:    "coupon",
			Severity:    "warning",
			Title:       fmt.Sprintf("存在 %d 位已到期用户可唤醒", ua.Expired),
			Reason:      "建议发放限时 8 折回流券，配合公告或邮件触达，拉回已过试用期/过期订阅的老用户。",
			MetricBadge: fmt.Sprintf("%d 人已到期", ua.Expired),
			ActionLabel: "创建 8 折回流券",
			ActionType:  "create_coupon",
			Payload: map[string]any{
				"code":            "BACK20",
				"name":            "老用户回归 8 折券",
				"discount_type":   "percent",
				"discount_value":  20,
				"min_order_cents": 1500,
				"max_uses":        100,
				"valid_days":      14,
			},
		})
	}

	if ua.TrialActive > 0 && ua.ConversionRatePct < 15 && !hasActiveWelcomeCoupon {
		recs = append(recs, AnalyticsRecommendation{
			ID:          "coupon-welcome",
			Category:    "coupon",
			Severity:    "info",
			Title:       "试用转付费率偏低",
			Reason:      fmt.Sprintf("当前 %d 位试用中，整体付费转化率 %.1f%%。建议发放 9 折新人首单券降低首次付费门槛。", ua.TrialActive, ua.ConversionRatePct),
			MetricBadge: fmt.Sprintf("转化率 %.1f%%", ua.ConversionRatePct),
			ActionLabel: "创建新人 9 折券",
			ActionType:  "create_coupon",
			Payload: map[string]any{
				"code":            "WELCOME10",
				"name":            "新人首单 9 折券",
				"discount_type":   "percent",
				"discount_value":  10,
				"min_order_cents": 0,
				"max_uses":        200,
				"valid_days":      30,
			},
		})
	}

	// Pricing / Margin check
	proratedCost := int64(float64(ca.MonthlyNodeCostCents) * float64(rangeDays) / 30.0)
	if ca.MonthlyNodeCostCents > 0 && ca.RangeRevenueCents < proratedCost && len(ca.Plans) > 0 {
		target := ca.Plans[0]
		for _, p := range ca.Plans {
			if p.Enabled {
				target = p
				break
			}
		}
		recs = append(recs, AnalyticsRecommendation{
			ID:          "pricing-margin",
			Category:    "pricing",
			Severity:    "warning",
			Title:       fmt.Sprintf("近 %d 天营收未覆盖折算节点成本", rangeDays),
			Reason:      fmt.Sprintf("区间营收 ¥%.2f，折算节点成本 ¥%.2f。建议检查主推套餐「%s」定价，或优先停用闲置高价 VPS。", float64(ca.RangeRevenueCents)/100, float64(proratedCost)/100, target.Name),
			MetricBadge: fmt.Sprintf("差额 ¥%.0f", float64(proratedCost-ca.RangeRevenueCents)/100),
			ActionLabel: "调整套餐定价",
			ActionType:  "update_plan",
			TargetID:    target.ID,
			Payload: map[string]any{
				"price_cents": target.PriceCents,
			},
		})
	}

	// Zero-sales enabled plan (only suggest if there are at least some paid orders overall)
	if ca.RangeOrders >= 3 {
		for _, p := range ca.Plans {
			if p.Enabled && p.OrderCount == 0 {
				suggested := int64(math.Round(float64(p.PriceCents)*0.9/100.0)) * 100
				if suggested < 100 {
					suggested = p.PriceCents
				}
				recs = append(recs, AnalyticsRecommendation{
					ID:          fmt.Sprintf("plan-zero-%d", p.ID),
					Category:    "pricing",
					Severity:    "info",
					Title:       fmt.Sprintf("套餐「%s」近 %d 天零成交", p.Name, rangeDays),
					Reason:      fmt.Sprintf("当前售价 ¥%.2f，同期其余套餐已成交 %d 单。建议微调至 ¥%.2f 测试转化，或搭配专属优惠券促销。", float64(p.PriceCents)/100, ca.RangeOrders, float64(suggested)/100),
					MetricBadge: "0 成交",
					ActionLabel: "快速调价",
					ActionType:  "update_plan",
					TargetID:    p.ID,
					Payload: map[string]any{
						"price_cents": suggested,
					},
				})
				break
			}
		}
	}

	if len(recs) == 0 {
		recs = append(recs, AnalyticsRecommendation{
			ID:          "all-healthy",
			Category:    "capacity",
			Severity:    "info",
			Title:       "各项运营指标暂无异常",
			Reason:      "当前节点水位、云商分散度与转化状态均处于正常区间，可定期关注流量峰谷变化。",
			MetricBadge: "健康",
			ActionLabel: "查看节点",
			ActionType:  "open_nodes",
		})
	}

	// Sort: critical -> warning -> info
	sevRank := func(s string) int {
		switch s {
		case "critical":
			return 3
		case "warning":
			return 2
		default:
			return 1
		}
	}
	sort.SliceStable(recs, func(i, j int) bool {
		return sevRank(recs[i].Severity) > sevRank(recs[j].Severity)
	})
	if len(recs) > 8 {
		recs = recs[:8]
	}
	return recs
}

func formatHourSet(hours []int) string {
	if len(hours) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(hours))
	for _, h := range hours {
		parts = append(parts, fmt.Sprintf("%02d:00", h))
	}
	return strings.Join(parts, "、")
}

func statusPriority(st string) int {
	switch st {
	case "online":
		return 4
	case "degraded":
		return 3
	case "maintenance":
		return 2
	case "offline":
		return 1
	default:
		return 0
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
