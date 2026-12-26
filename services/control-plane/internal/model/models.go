package model

import "time"

type User struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Email         *string   `gorm:"uniqueIndex;size:191" json:"email"`
	GuestDeviceID *string   `gorm:"uniqueIndex;size:128" json:"guest_device_id"`
	PasswordHash  string    `gorm:"size:255" json:"-"`
	InviteCode    string    `gorm:"uniqueIndex;size:32;not null" json:"invite_code"`
	ReferrerID       *uint     `gorm:"index" json:"referrer_id"`
	StripeCustomerID string    `gorm:"index;size:128" json:"-"`
	Role             string    `gorm:"size:24;not null;default:user" json:"role"` // user | agent | admin
	Status        string    `gorm:"size:24;not null;default:active" json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	Subscription *Subscription `gorm:"foreignKey:UserID" json:"subscription,omitempty"`
	AgentProfile *AgentProfile `gorm:"foreignKey:UserID" json:"agent_profile,omitempty"`
}

type UserDevice struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserID       uint      `gorm:"index;not null" json:"user_id"`
	DeviceUID    string    `gorm:"uniqueIndex;size:128;not null" json:"device_uid"`
	Platform     string    `gorm:"size:32;not null" json:"platform"` // windows | macos | android | ios | harmony
	DeviceName   string    `gorm:"size:128" json:"device_name"`
	AppVersion   string    `gorm:"size:32" json:"app_version"`
	LastIP       string    `gorm:"size:64" json:"last_ip"`
	LastActiveAt time.Time `json:"last_active_at"`
	LoginAt      time.Time `json:"login_at"`
	AuthTokenID  string    `gorm:"size:64;index" json:"-"`
	Revoked      bool      `gorm:"default:false" json:"revoked"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Subscription struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	UserID            uint      `gorm:"uniqueIndex;not null" json:"user_id"`
	PlanID            *uint     `gorm:"index" json:"plan_id"`
	PlanName          string    `gorm:"size:128" json:"plan_name"`
	MaxDevices        int       `gorm:"not null;default:2" json:"max_devices"`
	TrafficQuotaBytes int64     `gorm:"not null;default:0" json:"traffic_quota_bytes"`
	TrafficUsedBytes  int64     `gorm:"not null;default:0" json:"traffic_used_bytes"`
	ExpireAt               time.Time  `gorm:"index" json:"expire_at"`
	RenewalReminderSentFor *time.Time `json:"-"`
	StripeSubscriptionID   string     `gorm:"index;size:128" json:"-"`
	CancelAtPeriodEnd      bool       `gorm:"default:false" json:"cancel_at_period_end"`
	TrafficResetAt         time.Time  `json:"traffic_reset_at"`
	Status            string    `gorm:"size:24;not null;default:trial" json:"status"` // trial | active | expired | suspended
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Plan struct {
	ID                  uint      `gorm:"primaryKey" json:"id"`
	Code                string    `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Name                string    `gorm:"size:128;not null" json:"name"`
	Description         string    `gorm:"size:512" json:"description"`
	DurationDays        int       `gorm:"not null" json:"duration_days"`
	MaxDevices          int       `gorm:"not null;default:3" json:"max_devices"`
	MonthlyTrafficBytes int64     `gorm:"not null" json:"monthly_traffic_bytes"`
	PriceCents          int64     `gorm:"not null" json:"price_cents"`
	Currency            string    `gorm:"size:8;not null;default:CNY" json:"currency"`
	AppleProductID      string    `gorm:"size:128" json:"apple_product_id"`
	GoogleSKUID         string    `gorm:"size:128" json:"google_sku_id"`
	SortOrder           int       `gorm:"default:0" json:"sort_order"`
	Enabled             bool      `gorm:"default:true" json:"enabled"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type Coupon struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Code          string     `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Name          string     `gorm:"size:128;not null" json:"name"`
	DiscountType  string     `gorm:"size:24;not null" json:"discount_type"` // percent | fixed_cents
	DiscountValue int64      `gorm:"not null" json:"discount_value"`        // percent: 1..90, fixed_cents: cents
	MinOrderCents int64      `gorm:"default:0" json:"min_order_cents"`
	MaxUses       int        `gorm:"default:1000" json:"max_uses"`
	UsedCount     int        `gorm:"default:0" json:"used_count"`
	BoundAgentID  *uint      `gorm:"index" json:"bound_agent_id,omitempty"` // dedicated creator/KOL promo code
	ExpireAt      *time.Time `json:"expire_at"`
	Enabled       bool       `gorm:"default:true" json:"enabled"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Order struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	OrderNo       string     `gorm:"uniqueIndex;size:64;not null" json:"order_no"`
	UserID        uint       `gorm:"index;not null" json:"user_id"`
	PlanID        uint       `gorm:"index;not null" json:"plan_id"`
	CouponCode    string     `gorm:"size:64" json:"coupon_code"`
	Channel       string     `gorm:"size:32;not null" json:"channel"` // apple_iap | google_play | stripe | alipay | wechat | usdt | redeem | sandbox
	AmountCents   int64      `gorm:"not null" json:"amount_cents"`
	DiscountCents int64      `gorm:"default:0" json:"discount_cents"`
	Currency      string     `gorm:"size:8;not null;default:CNY" json:"currency"`
	Status        string     `gorm:"size:24;not null;default:pending" json:"status"` // pending | paid | provisioned | refunded | disputed
	ExternalRef   string     `gorm:"size:191;index" json:"external_ref"`
	PaidAt        *time.Time `json:"paid_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type PaymentTransaction struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	OrderNo      string    `gorm:"index;size:64;not null" json:"order_no"`
	Channel      string    `gorm:"size:32;not null" json:"channel"`
	ExternalTxID string    `gorm:"uniqueIndex;size:191;not null" json:"external_tx_id"`
	EventType    string    `gorm:"size:48;not null" json:"event_type"` // charge | renew | refund | chargeback
	AmountCents  int64     `json:"amount_cents"`
	RawPayload   string    `gorm:"type:text" json:"raw_payload"`
	Verified     bool      `gorm:"default:false" json:"verified"`
	CreatedAt    time.Time `json:"created_at"`
}

type RedemptionCode struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	BatchNo   string     `gorm:"index;size:64;not null" json:"batch_no"`
	Code      string     `gorm:"uniqueIndex;size:64;not null" json:"code"`
	PlanID    uint       `gorm:"index;not null" json:"plan_id"`
	Status    string     `gorm:"size:24;not null;default:unused" json:"status"` // unused | used | revoked
	UsedByUID *uint      `gorm:"index" json:"used_by_uid"`
	UsedAt    *time.Time `json:"used_at"`
	ExpireAt  *time.Time `json:"expire_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type AgentProfile struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	UserID            uint      `gorm:"uniqueIndex;not null" json:"user_id"`
	ChannelCode       string    `gorm:"uniqueIndex;size:64;not null" json:"channel_code"`
	Level             int       `gorm:"default:1" json:"level"`
	CommissionRateBps int       `gorm:"default:2000" json:"commission_rate_bps"` // 2000 = 20%
	Status            string    `gorm:"size:24;default:active" json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type CommissionLedger struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	BeneficiaryID uint      `gorm:"index;not null" json:"beneficiary_id"`
	SourceUserID  uint      `gorm:"index;not null" json:"source_user_id"`
	OrderID       uint      `gorm:"index;not null" json:"order_id"`
	Level         int       `gorm:"not null;default:1" json:"level"`
	RateBps       int       `gorm:"not null" json:"rate_bps"`
	AmountCents   int64     `gorm:"not null" json:"amount_cents"`
	Currency      string    `gorm:"size:8;not null;default:USD" json:"currency"`
	Status        string    `gorm:"size:24;not null;default:frozen" json:"status"` // frozen | available | withdrawn | clawed_back
	UnfreezeAt    time.Time `gorm:"index" json:"unfreeze_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type WithdrawalRequest struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	AgentUserID   uint       `gorm:"index;not null" json:"agent_user_id"`
	AmountCents   int64      `gorm:"not null" json:"amount_cents"`
	PayoutMethod  string     `gorm:"size:32;not null" json:"payout_method"` // alipay | usdt_trc20 | bank
	PayoutAccount string     `gorm:"size:255;not null" json:"payout_account"`
	Status        string     `gorm:"size:24;not null;default:pending" json:"status"` // pending | approved | paid | rejected
	ReviewerNote  string     `gorm:"size:512" json:"reviewer_note"`
	ProcessedAt   *time.Time `json:"processed_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type InviteRewardLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	InviterID   uint      `gorm:"index;not null" json:"inviter_id"`
	InviteeID   uint      `gorm:"uniqueIndex;not null" json:"invitee_id"`
	RewardDays  int       `gorm:"not null;default:3" json:"reward_days"`
	OrderID     uint      `gorm:"index" json:"order_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type Ticket struct {
	ID        uint          `gorm:"primaryKey" json:"id"`
	UserID    uint          `gorm:"index;not null" json:"user_id"`
	Subject   string        `gorm:"size:191;not null" json:"subject"`
	Category  string        `gorm:"size:32;not null;default:connection" json:"category"` // connection | billing | account | other
	Priority  string        `gorm:"size:16;not null;default:normal" json:"priority"`
	Status    string        `gorm:"size:24;not null;default:open" json:"status"` // open | answered | closed
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	Replies   []TicketReply `gorm:"foreignKey:TicketID" json:"replies,omitempty"`
}

type TicketReply struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TicketID  uint      `gorm:"index;not null" json:"ticket_id"`
	SenderID  uint      `gorm:"not null" json:"sender_id"`
	IsAdmin   bool      `gorm:"default:false" json:"is_admin"`
	Message   string    `gorm:"type:text;not null" json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type NodeGroup struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	SceneTag    string    `gorm:"size:64;not null;default:general" json:"scene_tag"` // smart | ai | streaming | game | general
	Description string    `gorm:"size:255" json:"description"`
	SortOrder   int       `gorm:"default:0" json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
}

type Node struct {
	ID                      uint       `gorm:"primaryKey" json:"id"`
	NodeUID                 string     `gorm:"uniqueIndex;size:64;not null" json:"node_uid"`
	GroupID                 uint       `gorm:"index;not null" json:"group_id"`
	Name                    string     `gorm:"size:128;not null" json:"name"`
	CountryCode             string     `gorm:"size:8;not null" json:"country_code"`
	Region                  string     `gorm:"size:64" json:"region"`
	Provider                string     `gorm:"size:64;default:AWS Lightsail" json:"provider"`
	MonthlyCostCents        int64      `gorm:"default:0" json:"monthly_cost_cents"`
	MonthlyTrafficCapBytes  int64      `gorm:"default:0" json:"monthly_traffic_cap_bytes"`
	MonthlyTrafficUsedBytes int64      `gorm:"default:0" json:"monthly_traffic_used_bytes"`
	AutoThrottlePct         int        `gorm:"default:95" json:"auto_throttle_pct"`
	MaxUserBandwidthMbps    int        `gorm:"default:100" json:"max_user_bandwidth_mbps"`
	RouteType               string     `gorm:"size:32;default:standard" json:"route_type"` // cn2_gia | as9929 | cmin2 | bgp | iplc | standard
	UDPFullCone             bool       `gorm:"default:false" json:"udp_full_cone"`
	SceneTags               string     `gorm:"size:128" json:"scene_tags"`
	Host                    string     `gorm:"size:191;not null" json:"host"`
	ProbePort               int        `gorm:"default:443" json:"probe_port"`
	EndpointsJSON           string     `gorm:"type:text;not null" json:"endpoints_json"`
	TrafficMultiplier       float64    `gorm:"default:1.0" json:"traffic_multiplier"`
	HealthScore             int        `gorm:"default:100" json:"health_score"`
	LatencyMs               int        `gorm:"default:0" json:"latency_ms"`
	OnlineUsers             int        `gorm:"default:0" json:"online_users"`
	LoadPercent             int        `gorm:"default:0" json:"load_percent"`
	Status                  string     `gorm:"size:24;not null;default:online" json:"status"` // online | degraded | offline | maintenance
	ExpireAt                *time.Time `json:"expire_at"`
	LastHeartbeatAt         *time.Time `json:"last_heartbeat_at"`
	LastProbeAt             *time.Time `json:"last_probe_at"`
	CreatedAt               time.Time  `json:"created_at"`
	UpdatedAt               time.Time  `json:"updated_at"`
}

// VpsOffer stores curated legitimate free-tier & cost-effective VPS offers and pollable source configs.
type VpsOffer struct {
	ID                     uint       `gorm:"primaryKey" json:"id"`
	Provider               string     `gorm:"size:64;not null" json:"provider"`
	PlanTitle              string     `gorm:"size:128;not null" json:"plan_title"`
	Category               string     `gorm:"size:32;not null;default:low_cost" json:"category"` // free_tier | startup_credit | yearly_budget | high_bandwidth | asia_direct | low_cost
	BillingCycle           string     `gorm:"size:24;not null;default:monthly" json:"billing_cycle"` // free | credit | yearly | monthly
	RouteType              string     `gorm:"size:32;default:standard" json:"route_type"`            // cn2_gia | as9929 | cmin2 | bgp | iplc | standard
	IPChangeCostNote       string     `gorm:"size:64;default:按厂商政策" json:"ip_change_cost_note"`   // e.g. "免费（删机重建）" | "$3/次" | "$8.79/次" | "不支持"
	Region                 string     `gorm:"size:64;not null" json:"region"`
	CountryCode            string     `gorm:"size:8;not null" json:"country_code"`
	Specs                  string     `gorm:"size:128" json:"specs"` // e.g. "2C / 1G / 40G NVMe"
	MonthlyCostCents       int64      `gorm:"default:0" json:"monthly_cost_cents"`
	MonthlyTrafficCapBytes int64      `gorm:"default:0" json:"monthly_traffic_cap_bytes"`
	ApplyURL               string     `gorm:"size:512" json:"apply_url"`
	ConsoleURL             string     `gorm:"size:512" json:"console_url"`                        // post-login direct billing/recharge/deploy console URL
	Authorized             bool       `gorm:"default:false" json:"authorized"`                    // operator marked provider as logged-in / authorized
	PollURL                string     `gorm:"size:512" json:"poll_url"`                           // HTTP/WHMCS/JSON/RSS endpoint polled periodically
	PollMode               string     `gorm:"size:24;not null;default:http" json:"poll_mode"`     // http | whmcs_stock | keyword | json_feed | rss_feed
	InStockKeyword         string     `gorm:"size:255" json:"in_stock_keyword"`                   // comma-separated keywords indicating in stock
	OutOfStockKeyword      string     `gorm:"size:255" json:"out_of_stock_keyword"`               // comma-separated keywords indicating out of stock
	PollIntervalMin        int        `gorm:"default:30" json:"poll_interval_min"`
	StockStatus            string     `gorm:"size:24;not null;default:available" json:"stock_status"` // available | limited | out_of_stock | error
	LastPolledAt           *time.Time `json:"last_polled_at"`
	LastPollHTTP           int        `gorm:"default:0" json:"last_poll_http"`
	LastPollLatencyMs      int        `gorm:"default:0" json:"last_poll_latency_ms"`
	LastPollMessage        string     `gorm:"size:255" json:"last_poll_message"`
	LastFeedTitle          string     `gorm:"size:255" json:"last_feed_title"`
	Notes                  string     `gorm:"size:512" json:"notes"`
	Enabled                bool       `gorm:"default:true" json:"enabled"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type Announcement struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Title     string    `gorm:"size:191;not null" json:"title"`
	Content   string    `gorm:"type:text;not null" json:"content"`
	Popup     bool      `gorm:"default:false" json:"popup"`
	Enabled   bool      `gorm:"default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditRule struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	PatternType string    `gorm:"size:32;not null" json:"pattern_type"` // domain_suffix | ip_cidr | protocol
	Pattern     string    `gorm:"size:255;not null" json:"pattern"`
	Action      string    `gorm:"size:24;not null;default:reject" json:"action"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

type AppRelease struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Platform      string    `gorm:"index;size:32;not null" json:"platform"` // windows | macos | android | ios | harmony
	Version       string    `gorm:"size:32;not null" json:"version"`
	VersionCode   int       `gorm:"not null" json:"version_code"`
	Arch          string    `gorm:"size:32;default:''" json:"arch"`           // x64 | universal | arm64 | appstore | appgallery
	MinOSVersion  string    `gorm:"size:64;default:''" json:"min_os_version"` // e.g. "Windows 10/11 (x64)"
	FileName      string    `gorm:"size:255;default:''" json:"file_name"`
	FileSizeBytes int64     `gorm:"default:0" json:"file_size_bytes"`
	ForceUpdate   bool      `gorm:"default:false" json:"force_update"`
	DownloadURL   string    `gorm:"size:512;not null" json:"download_url"`
	SHA256        string    `gorm:"size:128" json:"sha256"`
	Changelog     string    `gorm:"type:text" json:"changelog"`
	Published     bool      `gorm:"default:true" json:"published"`
	DownloadCount int64     `gorm:"default:0" json:"download_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SystemSetting stores runtime admin-configurable settings (secrets are AES-256-GCM encrypted).
type SystemSetting struct {
	Key       string    `gorm:"primaryKey;size:96" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"value"`
	Encrypted bool      `gorm:"default:false" json:"encrypted"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EmailVerificationCode stores short-lived 6-digit email OTP codes for unified auth.
type EmailVerificationCode struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Email     string    `gorm:"index;size:191;not null" json:"email"`
	CodeHash  string    `gorm:"size:128;not null" json:"-"`
	ClientIP  string    `gorm:"index;size:64" json:"client_ip"`
	Attempts  int       `gorm:"default:0" json:"attempts"`
	Used      bool      `gorm:"default:false" json:"used"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expires_at"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// AiOpsAction represents a detected operational alert / recommended remediation action.
type AiOpsAction struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Fingerprint  string     `gorm:"index;size:128;not null" json:"fingerprint"`
	Category     string     `gorm:"size:32;not null" json:"category"` // node | traffic | expiry | ticket | withdrawal | security | vps_pool
	Severity     string     `gorm:"size:16;not null" json:"severity"` // info | warning | critical
	RiskLevel    string     `gorm:"size:16;not null" json:"risk_level"` // low | high
	Title        string     `gorm:"size:191;not null" json:"title"`
	Detail       string     `gorm:"type:text" json:"detail"`
	Suggestion   string     `gorm:"type:text" json:"suggestion"`
	ActionType   string     `gorm:"size:48;not null" json:"action_type"` // set_node_status | run_vps_poll | draft_ticket_reply | remind_only | approve_withdrawal | delete_node
	TargetType   string     `gorm:"size:32" json:"target_type"`
	TargetID     string     `gorm:"size:64" json:"target_id"`
	PayloadJSON  string     `gorm:"type:text" json:"payload_json"`
	Status       string     `gorm:"index;size:24;not null;default:pending" json:"status"` // pending | executed | dismissed | failed
	AutoExecuted bool       `gorm:"default:false" json:"auto_executed"`
	Result       string     `gorm:"type:text" json:"result"`
	ResolvedAt   *time.Time `json:"resolved_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// AiOpsDeployJob tracks an asynchronous SSH remote node installation/maintenance job.
type AiOpsDeployJob struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	NodeID     uint       `gorm:"index" json:"node_id"`
	NodeUID    string     `gorm:"size:64" json:"node_uid"`
	Host       string     `gorm:"size:191;not null" json:"host"`
	Port       int        `gorm:"default:22" json:"port"`
	Username   string     `gorm:"size:64;default:root" json:"username"`
	Status     string     `gorm:"index;size:24;not null;default:running" json:"status"` // running | success | failed
	Command    string     `gorm:"type:text" json:"command"`
	LogOutput  string     `gorm:"type:text" json:"log_output"`
	ErrorMsg   string     `gorm:"type:text" json:"error_msg"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AiOpsAuditLog records every automated or admin-approved AI operations event.
type AiOpsAuditLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Actor     string    `gorm:"size:32;not null" json:"actor"` // ai_auto | admin
	Action    string    `gorm:"size:64;not null" json:"action"`
	Target    string    `gorm:"size:128" json:"target"`
	Summary   string    `gorm:"size:255;not null" json:"summary"`
	Detail    string    `gorm:"type:text" json:"detail"`
	Success   bool      `gorm:"default:true" json:"success"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// NodeHourlyMetric stores UTC hourly traffic, connection, and load aggregates per node.
type NodeHourlyMetric struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	BucketHour    time.Time `gorm:"uniqueIndex:idx_node_hourly_bucket;index;not null" json:"bucket_hour"`
	NodeID        uint      `gorm:"uniqueIndex:idx_node_hourly_bucket;index;not null" json:"node_id"`
	NodeUID       string    `gorm:"size:64;index;not null" json:"node_uid"`
	CountryCode   string    `gorm:"size:8;index;not null" json:"country_code"`
	Region        string    `gorm:"size:64" json:"region"`
	UploadBytes   int64     `gorm:"default:0" json:"upload_bytes"`
	DownloadBytes int64     `gorm:"default:0" json:"download_bytes"`
	TotalBytes    int64     `gorm:"default:0" json:"total_bytes"`
	Connections   int64     `gorm:"default:0" json:"connections"`
	PeakOnline    int       `gorm:"default:0" json:"peak_online"`
	PeakLoadPct   int       `gorm:"default:0" json:"peak_load_pct"`
	LatencySumMs  int64     `gorm:"default:0" json:"latency_sum_ms"`
	SampleCount   int64     `gorm:"default:0" json:"sample_count"`
	UpdatedAt     time.Time `json:"updated_at"`
}
