export interface Subscription {
  id: number;
  user_id: number;
  plan_id?: number | null;
  plan_name: string;
  max_devices: number;
  traffic_quota_bytes: number;
  traffic_used_bytes: number;
  expire_at: string;
  cancel_at_period_end?: boolean;
  traffic_reset_at: string;
  status: 'trial' | 'active' | 'expired' | 'suspended' | string;
}

export interface User {
  id: number;
  email?: string | null;
  guest_device_id?: string | null;
  invite_code: string;
  referrer_id?: number | null;
  role: 'user' | 'agent' | 'admin' | string;
  status: string;
  created_at: string;
  subscription?: Subscription | null;
}

export interface Plan {
  id: number;
  code: string;
  name: string;
  description: string;
  duration_days: number;
  max_devices: number;
  monthly_traffic_bytes: number;
  price_cents: number;
  currency: string;
  apple_product_id: string;
  google_sku_id: string;
  sort_order: number;
  enabled: boolean;
}

export interface Coupon {
  id: number;
  code: string;
  name: string;
  discount_type: 'percent' | 'fixed_cents' | string;
  discount_value: number;
  min_order_cents: number;
  max_uses: number;
  used_count: number;
  bound_agent_id?: number | null;
  expire_at?: string | null;
  enabled: boolean;
}

export interface NodeGroup {
  id: number;
  code: string;
  name: string;
  scene_tag: string;
  description: string;
  sort_order: number;
}

export interface AdminNode {
  id: number;
  node_uid: string;
  group_id: number;
  name: string;
  country_code: string;
  region: string;
  provider?: string;
  monthly_cost_cents?: number;
  monthly_traffic_cap_bytes?: number;
  monthly_traffic_used_bytes?: number;
  auto_throttle_pct?: number;
  max_user_bandwidth_mbps?: number;
  route_type?: 'cn2_gia' | 'as9929' | 'cmin2' | 'bgp' | 'iplc' | 'standard' | string;
  udp_full_cone?: boolean;
  scene_tags: string;
  host: string;
  probe_port: number;
  endpoints_json: string;
  traffic_multiplier: number;
  health_score: number;
  latency_ms?: number;
  online_users: number;
  load_percent: number;
  status: 'online' | 'degraded' | 'offline' | 'maintenance' | string;
  expire_at?: string | null;
  last_heartbeat_at?: string | null;
  last_probe_at?: string | null;
}

export interface VpsOffer {
  id: number;
  provider: string;
  plan_title: string;
  category: 'free_tier' | 'low_cost' | 'asia_direct' | 'high_bandwidth' | string;
  route_type?: 'cn2_gia' | 'as9929' | 'cmin2' | 'bgp' | 'iplc' | 'standard' | string;
  ip_change_cost_note?: string;
  region: string;
  country_code: string;
  specs: string;
  monthly_cost_cents: number;
  monthly_traffic_cap_bytes: number;
  billing_cycle?: 'free' | 'credit' | 'yearly' | 'monthly' | string;
  apply_url: string;
  console_url?: string;
  authorized?: boolean;
  poll_url: string;
  poll_mode?: 'http' | 'whmcs_stock' | 'keyword' | 'json_feed' | 'rss_feed' | string;
  in_stock_keyword?: string;
  out_of_stock_keyword?: string;
  poll_interval_min: number;
  stock_status: 'available' | 'limited' | 'out_of_stock' | 'error' | string;
  last_polled_at?: string | null;
  last_poll_http: number;
  last_poll_latency_ms: number;
  last_poll_message: string;
  last_feed_title?: string;
  notes: string;
  enabled: boolean;
}

export interface PollSummary {
  polled_nodes: number;
  reachable_nodes: number;
  polled_offers: number;
  available_count: number;
  completed_at: string;
}

export interface AuditRule {
  id: number;
  name: string;
  pattern_type: 'protocol' | 'port' | 'domain_suffix' | 'ip_cidr' | string;
  pattern: string;
  action: string;
  enabled: boolean;
}

export interface RedemptionCode {
  id: number;
  batch_no: string;
  code: string;
  plan_id: number;
  status: 'unused' | 'used' | 'revoked' | string;
  used_by_uid?: number | null;
  used_at?: string | null;
  expire_at?: string | null;
  created_at: string;
}

export interface Order {
  id: number;
  order_no: string;
  user_id: number;
  plan_id: number;
  coupon_code: string;
  channel: string;
  amount_cents: number;
  discount_cents: number;
  currency: string;
  status: 'pending' | 'paid' | 'provisioned' | 'refunded' | 'disputed' | string;
  external_ref: string;
  paid_at?: string | null;
  created_at: string;
}

export interface UserDevice {
  id: number;
  user_id: number;
  device_uid: string;
  platform: string;
  device_name: string;
  app_version: string;
  last_ip: string;
  last_active_at: string;
  revoked: boolean;
}

export interface OnlineSession {
  session_id: string;
  user_id: number;
  device_uid: string;
  device_name: string;
  platform: string;
  node_uid: string;
  client_ip: string;
  connected_at: string;
  expires_at: string;
}

export interface AdminDashboardStats {
  total_users: number;
  active_subscriptions: number;
  paid_subscriptions?: number;
  trial_subscriptions?: number;
  online_devices: number;
  online_nodes: number;
  total_nodes: number;
  paid_orders: number;
  total_revenue_cents: number;
  monthly_node_cost_cents?: number;
  nodes_near_cap?: number;
  expiring_nodes_7d?: number;
  pending_tickets?: number;
  pending_withdrawals?: number;
  using_default_password?: boolean;
  providers_distribution?: Record<string, number>;
  state_backend: string;
  db_driver: string;
}

export interface AgentProfile {
  id: number;
  user_id: number;
  channel_code: string;
  level: number;
  commission_rate_bps: number;
  status: string;
  created_at: string;
}

export interface AgentOverview {
  profile: AgentProfile;
  invite_code: string;
  currency?: string;
  min_withdrawal_cents?: number;
  hold_days?: number;
  total_referrals: number;
  paid_referrals: number;
  conversion_rate_pct: number;
  frozen_cents: number;
  available_cents: number;
  withdrawn_cents: number;
  clawed_back_cents: number;
  pending_withdrawals: number;
}

export interface CommissionLedger {
  id: number;
  beneficiary_id: number;
  source_user_id: number;
  order_id: number;
  level: number;
  rate_bps: number;
  amount_cents: number;
  currency?: string;
  status: 'frozen' | 'available' | 'withdrawn' | 'clawed_back' | string;
  unfreeze_at: string;
  created_at: string;
}

export interface WithdrawalRequest {
  id: number;
  agent_user_id: number;
  amount_cents: number;
  payout_method: string;
  payout_account: string;
  status: 'pending' | 'approved' | 'paid' | 'rejected' | string;
  reviewer_note: string;
  processed_at?: string | null;
  created_at: string;
}

export interface Announcement {
  id: number;
  title: string;
  content: string;
  popup: boolean;
  enabled: boolean;
  created_at: string;
}

export interface TicketReply {
  id: number;
  ticket_id: number;
  sender_id: number;
  is_admin: boolean;
  message: string;
  created_at: string;
}

export interface Ticket {
  id: number;
  user_id: number;
  subject: string;
  category: string;
  status: 'open' | 'answered' | 'closed' | string;
  created_at: string;
  replies?: TicketReply[];
}

export interface AppRelease {
  id: number;
  platform: 'windows' | 'macos' | 'android' | 'ios' | 'harmony' | string;
  version: string;
  version_code: number;
  arch?: string;
  min_os_version?: string;
  file_name?: string;
  file_size_bytes?: number;
  force_update: boolean;
  download_url: string;
  sha256: string;
  changelog: string;
  published: boolean;
  download_count?: number;
  created_at: string;
  updated_at?: string;
}

export interface SMTPConfig {
  provider: 'resend' | 'qq' | 'aliyun' | 'custom' | string;
  host: string;
  port: number;
  encryption: 'ssl' | 'starttls' | 'none' | 'api' | string;
  username: string;
  password?: string;
  has_password?: boolean;
  from_email: string;
  from_name: string;
  verified?: boolean;
  verified_at?: string;
  email_code_enabled: boolean;
}

export interface AIConfig {
  provider: 'openai_compatible' | 'gemini' | 'none' | string;
  base_url: string;
  api_key?: string;
  has_api_key?: boolean;
  model: string;
  autonomy_mode: 'suggest_only' | 'semi_auto' | 'full_auto' | string;
  auto_patrol_enabled: boolean;
  patrol_interval_min: number;
  control_plane_pub_url: string;
  enabled: boolean;
}

export interface PublicPaymentMethod {
  channel: string;
  name: string;
  modes: string[];
  supports_qr: boolean;
  supports_app: boolean;
}

export interface PaymentChannelConfig {
  enabled: boolean;
  sandbox: boolean;
  app_id: string;
  merchant_id: string;
  mch_serial_no: string;
  api_key?: string;
  has_api_key?: boolean;
  clear_api_key?: boolean;
  secret?: string;
  has_secret?: boolean;
  clear_secret?: boolean;
  private_key?: string;
  has_private_key?: boolean;
  clear_private_key?: boolean;
  public_key?: string;
  public_key_id: string;
  issuer_id: string;
  service_account_json?: string;
  has_service_account?: boolean;
  clear_service_account?: boolean;
  gateway_mode: 'direct' | 'epusdt' | 'webhook' | string;
  api_base_url: string;
  return_url: string;
  cancel_url: string;
  h5_domain: string;
  wallet_address: string;
  exchange_rate: number;
  support_app: boolean;
  support_qr: boolean;
  configured?: boolean;
  missing_fields?: string[];
}

export interface PaymentConfig {
  sandbox_enabled: boolean;
  sandbox_locked?: boolean;
  public_base_url: string;
  has_saved?: boolean;
  channels: Record<string, PaymentChannelConfig>;
}

export interface PatrolSummary {
  scanned_at: string;
  autonomy_mode: string;
  findings: number;
  auto_executed: number;
  pending_count: number;
  resolved_old: number;
  used_llm: boolean;
}

export interface AiOpsAction {
  id: number;
  fingerprint: string;
  category: string;
  severity: 'info' | 'warning' | 'critical' | string;
  risk_level: 'low' | 'high' | string;
  title: string;
  detail: string;
  suggestion: string;
  action_type: string;
  target_type: string;
  target_id: string;
  payload_json: string;
  status: 'pending' | 'executed' | 'dismissed' | 'failed' | string;
  auto_executed: boolean;
  result: string;
  resolved_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface AiOpsDeployJob {
  id: number;
  node_id: number;
  node_uid: string;
  host: string;
  port: number;
  username: string;
  status: 'running' | 'success' | 'failed' | string;
  command: string;
  log_output: string;
  error_msg: string;
  started_at: string;
  finished_at?: string | null;
  created_at: string;
}

export interface AiOpsAuditLog {
  id: number;
  actor: string;
  action: string;
  target: string;
  summary: string;
  detail: string;
  success: boolean;
  created_at: string;
}

export interface AIChatMessage {
  role: 'user' | 'assistant';
  content: string;
}

export interface DailyTrendPoint {
  date: string;
  new_users: number;
  paid_orders: number;
  revenue_cents: number;
  traffic_bytes: number;
  connections: number;
}

export interface PlatformStat {
  platform: string;
  count: number;
}

export interface FunnelStep {
  key: string;
  label: string;
  count: number;
  rate: number;
}

export interface UserAnalytics {
  total: number;
  new_in_range: number;
  prev_new_in_range: number;
  email_bound: number;
  guest_only: number;
  paid_active: number;
  trial_active: number;
  expired: number;
  banned: number;
  conversion_rate_pct: number;
  online_devices: number;
  daily_trend: DailyTrendPoint[];
  platforms: PlatformStat[];
  funnel: FunnelStep[];
}

export interface NodeAnalyticsItem {
  id: number;
  node_uid: string;
  name: string;
  country_code: string;
  country_name: string;
  region: string;
  provider: string;
  route_type: string;
  status: string;
  lat: number;
  lon: number;
  monthly_cost_cents: number;
  monthly_traffic_cap_bytes: number;
  monthly_traffic_used_bytes: number;
  range_traffic_bytes: number;
  range_connections: number;
  traffic_usage_pct: number;
  cost_per_gb_cents: number;
  traffic_multiplier: number;
  online_users: number;
  load_percent: number;
  latency_ms: number;
  health_score: number;
}

export interface RegionAnalyticsItem {
  country_code: string;
  country_name: string;
  lat: number;
  lon: number;
  node_count: number;
  online_node_count: number;
  online_users: number;
  range_traffic_bytes: number;
  monthly_traffic_used_bytes: number;
  range_connections: number;
  avg_load_pct: number;
  avg_latency_ms: number;
  monthly_cost_cents: number;
  primary_status: 'online' | 'degraded' | 'offline' | 'maintenance' | string;
}

export interface HourlyTrafficPoint {
  hour: number;
  label: string;
  total_bytes: number;
  avg_bytes: number;
  connections: number;
  peak_online: number;
  peak_load_pct: number;
  is_peak: boolean;
  is_off_peak: boolean;
}

export interface HourlyTrafficProfile {
  has_traffic_samples: boolean;
  total_range_bytes: number;
  peak_hours: number[];
  off_peak_hours: number[];
  peak_window_label: string;
  off_peak_label: string;
  peak_to_trough_ratio: number;
  hours: HourlyTrafficPoint[];
}

export interface PlanAnalyticsItem {
  id: number;
  code: string;
  name: string;
  price_cents: number;
  duration_days: number;
  enabled: boolean;
  order_count: number;
  revenue_cents: number;
  active_sub_count: number;
}

export interface CouponAnalyticsItem {
  id: number;
  code: string;
  name: string;
  discount_type: string;
  discount_value: number;
  used_count: number;
  max_uses: number;
  enabled: boolean;
  revenue_cents: number;
  discount_given_cents: number;
}

export interface ChannelStat {
  channel: string;
  count: number;
  revenue_cents: number;
}

export interface CommerceAnalytics {
  range_revenue_cents: number;
  prev_range_revenue_cents: number;
  range_orders: number;
  arpu_cents: number;
  monthly_node_cost_cents: number;
  gross_margin_pct: number;
  plans: PlanAnalyticsItem[];
  coupons: CouponAnalyticsItem[];
  channels: ChannelStat[];
}

export interface AnalyticsRecommendation {
  id: string;
  category: 'node' | 'pricing' | 'coupon' | 'capacity' | string;
  severity: 'critical' | 'warning' | 'info' | string;
  title: string;
  reason: string;
  metric_badge: string;
  action_label: string;
  action_type:
    | 'update_node'
    | 'update_plan'
    | 'create_coupon'
    | 'toggle_coupon'
    | 'open_vps_pool'
    | 'open_nodes'
    | 'open_plans'
    | string;
  target_id?: number;
  payload?: Record<string, unknown>;
}

export interface UserLocationItem {
  key: string;
  country_code: string;
  country_name: string;
  city: string;
  lat: number;
  lon: number;
  device_count: number;
  online_count: number;
  user_count: number;
  connected_nodes?: string[];
  platforms?: string[];
  sample_ip?: string;
  last_active_at: string;
}

export interface AdminAnalytics {
  range_days: number;
  tz_offset_min: number;
  generated_at: string;
  users: UserAnalytics;
  nodes: NodeAnalyticsItem[];
  regions: RegionAnalyticsItem[];
  user_locations?: UserLocationItem[];
  hourly_profile: HourlyTrafficProfile;
  commerce: CommerceAnalytics;
  recommendations: AnalyticsRecommendation[];
}
