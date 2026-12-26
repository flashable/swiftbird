import type {
  AIChatMessage,
  AIConfig,
  AdminAnalytics,
  AdminDashboardStats,
  AdminNode,
  AgentOverview,
  AgentProfile,
  AiOpsAction,
  AiOpsAuditLog,
  AiOpsDeployJob,
  Announcement,
  AppRelease,
  AuditRule,
  CommissionLedger,
  Coupon,
  NodeGroup,
  OnlineSession,
  Order,
  PatrolSummary,
  PaymentConfig,
  Plan,
  PollSummary,
  PublicPaymentMethod,
  RedemptionCode,
  SMTPConfig,
  Subscription,
  Ticket,
  User,
  UserDevice,
  VpsOffer,
  WithdrawalRequest,
} from '@swiftbird/shared-types';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export class SwiftBirdApiClient {
  private baseURL: string;
  private token: string | null;

  constructor(baseURL: string, token: string | null = null) {
    this.baseURL = baseURL.replace(/\/+$/, '');
    this.token = token;
  }

  setBaseURL(url: string) {
    this.baseURL = url.replace(/\/+$/, '');
  }

  setToken(token: string | null) {
    this.token = token;
  }

  private async request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(init.headers as Record<string, string> | undefined),
    };
    if (this.token) {
      headers.Authorization = `Bearer ${this.token}`;
    }

    const res = await fetch(`${this.baseURL}${path}`, { ...init, headers });
    const text = await res.text();
    let data: Record<string, unknown> = {};
    if (text) {
      try {
        data = JSON.parse(text) as Record<string, unknown>;
      } catch {
        const snippet = text.trim().slice(0, 80);
        throw new ApiError(
          res.status,
          `API returned a non-JSON response (HTTP ${res.status}${snippet ? `: ${snippet}` : ''}). Please check the API base URL.`,
        );
      }
    }
    if (!res.ok) {
      throw new ApiError(res.status, (typeof data.error === 'string' && data.error) || `HTTP ${res.status}`);
    }
    return data as T;
  }

  // --- Public & Auth ---
  login(email: string, password: string) {
    return this.request<{ token: string; user: User }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  }

  register(email: string, password: string, invite_code = '') {
    return this.request<{ token: string; user: User }>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, password, invite_code }),
    });
  }

  listPublicPlans() {
    return this.request<{ plans: Plan[] }>('/api/v1/plans');
  }

  getBootstrap() {
    return this.request<{
      brand: string;
      brand_cn: string;
      email_code_enabled: boolean;
      password_reset_enabled?: boolean;
      payment_channels: string[];
      payment_methods: PublicPaymentMethod[];
    }>('/api/v1/bootstrap');
  }

  sendPasswordResetCode(email: string) {
    return this.request<{ sent: boolean; cooldown_seconds?: number }>('/api/v1/auth/password/send-code', {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  }

  resetPassword(email: string, code: string, new_password: string) {
    return this.request<{ reset: boolean }>('/api/v1/auth/password/reset', {
      method: 'POST',
      body: JSON.stringify({ email, code, new_password }),
    });
  }

  listLatestReleases() {
    return this.request<{ releases: AppRelease[] }>('/api/v1/releases/latest');
  }

  validateCoupon(code: string, plan_id: number) {
    return this.request<{
      coupon: Coupon;
      original_cents: number;
      discount_cents: number;
      final_cents: number;
    }>('/api/v1/coupons/validate', {
      method: 'POST',
      body: JSON.stringify({ code, plan_id }),
    });
  }

  createOrder(plan_id: number, channel: string, coupon_code = '', pay_mode = '') {
    return this.request<{ order: Order; checkout: Record<string, unknown> }>('/api/v1/orders', {
      method: 'POST',
      body: JSON.stringify({ plan_id, channel, coupon_code, ...(pay_mode ? { pay_mode } : {}) }),
    });
  }

  getMyOrder(orderNo: string) {
    return this.request<{ order: Order; paid: boolean }>(`/api/v1/orders/${encodeURIComponent(orderNo)}`);
  }

  sandboxPayOrder(orderNo: string) {
    return this.request<{ order: Order; subscription: Subscription }>(
      `/api/v1/orders/${orderNo}/sandbox-pay`,
      { method: 'POST' },
    );
  }

  getMe() {
    return this.request<{ user: User; has_billing_portal?: boolean; online_sessions: OnlineSession[] }>('/api/v1/me');
  }

  listMyOrders() {
    return this.request<{ orders: Order[] }>('/api/v1/orders');
  }

  listMyDevices() {
    return this.request<{ devices: UserDevice[]; online_sessions: OnlineSession[] }>('/api/v1/devices');
  }

  kickMyDevice(deviceUid: string) {
    return this.request<{ kicked: boolean; device_uid: string }>(
      `/api/v1/devices/${encodeURIComponent(deviceUid)}`,
      { method: 'DELETE' },
    );
  }

  createBillingPortalSession(return_url = '') {
    return this.request<{ url: string }>('/api/v1/billing/portal', {
      method: 'POST',
      body: JSON.stringify(return_url ? { return_url } : {}),
    });
  }

  // --- Channel Agent Portal ---
  getAgentOverview() {
    return this.request<AgentOverview>('/api/v1/agent-portal/overview');
  }

  listAgentCommissions() {
    return this.request<{ commissions: CommissionLedger[] }>('/api/v1/agent-portal/commissions');
  }

  listAgentReferrals() {
    return this.request<{ referrals: User[] }>('/api/v1/agent-portal/referrals');
  }

  listAgentWithdrawals() {
    return this.request<{ withdrawals: WithdrawalRequest[] }>('/api/v1/agent-portal/withdrawals');
  }

  requestWithdrawal(amount_cents: number, payout_method: string, payout_account: string) {
    return this.request<{ withdrawal: WithdrawalRequest }>('/api/v1/agent-portal/withdrawals', {
      method: 'POST',
      body: JSON.stringify({ amount_cents, payout_method, payout_account }),
    });
  }

  // --- Admin Console ---
  getAdminDashboard() {
    return this.request<AdminDashboardStats>('/api/v1/admin/dashboard');
  }

  getAdminAnalytics(rangeDays: 7 | 14 | 30 = 7, tzOffsetMin = -new Date().getTimezoneOffset()) {
    return this.request<AdminAnalytics>(
      `/api/v1/admin/analytics?range=${rangeDays}d&tz_offset=${encodeURIComponent(String(tzOffsetMin))}`,
    );
  }

  listUsers() {
    return this.request<{ users: User[] }>('/api/v1/admin/users');
  }

  updateUserSubscription(
    userId: number,
    payload: {
      add_days?: number;
      max_devices?: number;
      traffic_quota_gb?: number;
      reset_used_traffic?: boolean;
      status?: string;
      plan_name?: string;
    },
  ) {
    return this.request<{ subscription: Subscription }>(
      `/api/v1/admin/users/${userId}/subscription`,
      { method: 'PATCH', body: JSON.stringify(payload) },
    );
  }

  listNodeGroups() {
    return this.request<{ groups: NodeGroup[] }>('/api/v1/admin/node-groups');
  }

  listNodes() {
    return this.request<{ nodes: AdminNode[] }>('/api/v1/admin/nodes');
  }

  createNode(payload: {
    node_uid: string;
    group_id: number;
    name: string;
    country_code: string;
    region?: string;
    provider?: string;
    monthly_cost_cents?: number;
    monthly_traffic_cap_bytes?: number;
    auto_throttle_pct?: number;
    max_user_bandwidth_mbps?: number;
    route_type?: string;
    udp_full_cone?: boolean;
    scene_tags?: string;
    host: string;
    probe_port?: number;
    endpoints_json: string;
    traffic_multiplier?: number;
    status?: string;
  }) {
    return this.request<{ node: AdminNode }>('/api/v1/admin/nodes', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateNode(
    id: number,
    payload: Partial<AdminNode> & { reset_monthly_traffic?: boolean; expire_days?: number },
  ) {
    return this.request<{ node: AdminNode }>(`/api/v1/admin/nodes/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  }

  deleteNode(id: number) {
    return this.request<{ deleted: boolean }>(`/api/v1/admin/nodes/${id}`, {
      method: 'DELETE',
    });
  }

  getNodeInstallCommand(id: number) {
    return this.request<{ node_uid: string; install_command: string }>(
      `/api/v1/admin/nodes/${id}/install-command`,
    );
  }

  listVpsOffers() {
    return this.request<{ offers: VpsOffer[]; last_summary: PollSummary | null }>(
      '/api/v1/admin/vps-offers',
    );
  }

  createVpsOffer(payload: Partial<VpsOffer>) {
    return this.request<{ offer: VpsOffer }>('/api/v1/admin/vps-offers', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateVpsOffer(id: number, payload: Partial<VpsOffer>) {
    return this.request<{ offer: VpsOffer }>(`/api/v1/admin/vps-offers/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  }

  deleteVpsOffer(id: number) {
    return this.request<{ deleted: boolean }>(`/api/v1/admin/vps-offers/${id}`, {
      method: 'DELETE',
    });
  }

  pollSingleVpsOffer(id: number) {
    return this.request<{ offer: VpsOffer }>(`/api/v1/admin/vps-offers/${id}/poll`, {
      method: 'POST',
    });
  }

  provisionNodeFromOffer(
    offerId: number,
    payload: {
      host: string;
      name?: string;
      node_uid?: string;
      group_id?: number;
      country_code?: string;
      expire_days?: number;
      probe_port?: number;
      udp_full_cone?: boolean;
    },
  ) {
    return this.request<{ node: AdminNode; install_command: string }>(
      `/api/v1/admin/vps-offers/${offerId}/provision-node`,
      { method: 'POST', body: JSON.stringify(payload) },
    );
  }

  runPoller(include_offers = true) {
    return this.request<{ summary: PollSummary }>('/api/v1/admin/poller/run', {
      method: 'POST',
      body: JSON.stringify({ include_offers }),
    });
  }

  updateUserStatus(userId: number, status: 'active' | 'banned') {
    return this.request<{ updated: boolean }>(`/api/v1/admin/users/${userId}/status`, {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    });
  }

  createPlan(payload: Partial<Plan>) {
    return this.request<{ plan: Plan }>('/api/v1/admin/plans', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updatePlan(id: number, payload: Partial<Plan>) {
    return this.request<{ plan: Plan }>(`/api/v1/admin/plans/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  }

  createAdminAuditRule(name: string, pattern_type: string, pattern: string) {
    return this.request<{ rule: AuditRule }>('/api/v1/admin/audit-rules', {
      method: 'POST',
      body: JSON.stringify({ name, pattern_type, pattern }),
    });
  }

  listPlans() {
    return this.request<{ plans: Plan[] }>('/api/v1/admin/plans');
  }

  listRedemptionCodes() {
    return this.request<{ codes: RedemptionCode[] }>('/api/v1/admin/redemption-codes');
  }

  generateRedemptionBatch(plan_id: number, count: number, valid_days = 180) {
    return this.request<{ batch_no: string; codes: RedemptionCode[] }>(
      '/api/v1/admin/redemption-codes/batch',
      { method: 'POST', body: JSON.stringify({ plan_id, count, valid_days }) },
    );
  }

  listOrders() {
    return this.request<{ orders: Order[] }>('/api/v1/admin/orders');
  }

  refundOrder(orderNo: string, reason = 'admin_manual_refund') {
    return this.request<{ refunded: boolean }>(`/api/v1/admin/orders/${orderNo}/refund`, {
      method: 'POST',
      body: JSON.stringify({ reason }),
    });
  }

  listOnlineSessions() {
    return this.request<{ online_sessions: OnlineSession[] }>('/api/v1/admin/online-sessions');
  }

  kickOnlineSession(user_id: number, device_uid: string) {
    return this.request<{ kicked: boolean }>('/api/v1/admin/online-sessions/kick', {
      method: 'POST',
      body: JSON.stringify({ user_id, device_uid }),
    });
  }

  listAdminAgents() {
    return this.request<{ agents: AgentProfile[] }>('/api/v1/admin/agents');
  }

  upsertAdminAgent(user_id: number, channel_code: string, commission_rate_bps: number) {
    return this.request<{ agent: AgentProfile }>('/api/v1/admin/agents', {
      method: 'POST',
      body: JSON.stringify({ user_id, channel_code, commission_rate_bps }),
    });
  }

  settleCommissions(force_all = false) {
    return this.request<{ settled_count: number }>('/api/v1/admin/commissions/settle', {
      method: 'POST',
      body: JSON.stringify({ force_all }),
    });
  }

  listAdminWithdrawals() {
    return this.request<{ withdrawals: WithdrawalRequest[] }>('/api/v1/admin/withdrawals');
  }

  reviewWithdrawal(id: number, decision: 'approved' | 'paid' | 'rejected', note = '') {
    return this.request<{ withdrawal: WithdrawalRequest }>(`/api/v1/admin/withdrawals/${id}/review`, {
      method: 'POST',
      body: JSON.stringify({ decision, note }),
    });
  }

  listAdminCoupons() {
    return this.request<{ coupons: Coupon[] }>('/api/v1/admin/coupons');
  }

  createAdminCoupon(payload: {
    code: string;
    name: string;
    discount_type: string;
    discount_value: number;
    min_order_cents?: number;
    max_uses?: number;
    bound_agent_id?: number;
    valid_days?: number;
  }) {
    return this.request<{ coupon: Coupon }>('/api/v1/admin/coupons', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  listAdminAnnouncements() {
    return this.request<{ announcements: Announcement[] }>('/api/v1/admin/announcements');
  }

  createAdminAnnouncement(title: string, content: string, popup = false) {
    return this.request<{ announcement: Announcement }>('/api/v1/admin/announcements', {
      method: 'POST',
      body: JSON.stringify({ title, content, popup }),
    });
  }

  listAdminTickets() {
    return this.request<{ tickets: Ticket[] }>('/api/v1/admin/tickets');
  }

  replyAdminTicket(id: number, message: string, status: 'answered' | 'closed' = 'answered') {
    return this.request<{ ticket: Ticket }>(`/api/v1/admin/tickets/${id}/replies`, {
      method: 'POST',
      body: JSON.stringify({ message, status }),
    });
  }

  listAdminReleases() {
    return this.request<{ releases: AppRelease[] }>('/api/v1/admin/releases');
  }

  createAdminRelease(payload: Partial<AppRelease>) {
    return this.request<{ release: AppRelease }>('/api/v1/admin/releases', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  updateAdminRelease(id: number, payload: Partial<AppRelease>) {
    return this.request<{ release: AppRelease }>(`/api/v1/admin/releases/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  }

  deleteAdminRelease(id: number) {
    return this.request<{ deleted: boolean }>(`/api/v1/admin/releases/${id}`, {
      method: 'DELETE',
    });
  }

  async uploadReleasePackage(file: File): Promise<{
    file_name: string;
    file_size_bytes: number;
    sha256: string;
    download_url: string;
  }> {
    const fd = new FormData();
    fd.append('file', file);
    const headers: Record<string, string> = {};
    if (this.token) {
      headers.Authorization = `Bearer ${this.token}`;
    }
    const res = await fetch(`${this.baseURL}/api/v1/admin/releases/upload`, {
      method: 'POST',
      headers,
      body: fd,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `上传失败 (${res.status})`);
    }
    return data;
  }

  listPublicAnnouncements() {
    return this.request<{ announcements: Announcement[] }>('/api/v1/announcements');
  }

  listAdminAuditRules() {
    return this.request<{ rules: AuditRule[] }>('/api/v1/admin/audit-rules');
  }

  toggleAdminAuditRule(id: number, enabled: boolean) {
    return this.request<{ rule: AuditRule }>(`/api/v1/admin/audit-rules/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  }

  deleteAdminAuditRule(id: number) {
    return this.request<{ deleted: boolean }>(`/api/v1/admin/audit-rules/${id}`, {
      method: 'DELETE',
    });
  }

  toggleAdminCoupon(id: number, enabled: boolean) {
    return this.request<{ coupon: Coupon }>(`/api/v1/admin/coupons/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    });
  }

  deleteAdminAnnouncement(id: number) {
    return this.request<{ deleted: boolean }>(`/api/v1/admin/announcements/${id}`, {
      method: 'DELETE',
    });
  }

  changeAdminPassword(current_password: string, new_password: string) {
    return this.request<{ updated: boolean }>('/api/v1/admin/change-password', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_password }),
    });
  }

  changeAdminEmail(current_password: string, new_email: string) {
    return this.request<{ updated: boolean; email: string }>('/api/v1/admin/change-email', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_email }),
    });
  }

  getAdminSettings() {
    return this.request<{ smtp: SMTPConfig; ai: AIConfig; payment: PaymentConfig }>('/api/v1/admin/settings');
  }

  saveAdminPayment(cfg: PaymentConfig) {
    return this.request<{ payment: PaymentConfig; payment_channels: string[] }>('/api/v1/admin/settings/payment', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    });
  }

  saveAdminSMTP(cfg: SMTPConfig) {
    return this.request<{ smtp: SMTPConfig }>('/api/v1/admin/settings/smtp', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    });
  }

  testAdminSMTP(to_email: string) {
    return this.request<{ sent: boolean; smtp: SMTPConfig }>('/api/v1/admin/settings/smtp/test', {
      method: 'POST',
      body: JSON.stringify({ to_email }),
    });
  }

  saveAdminAI(cfg: AIConfig) {
    return this.request<{ ai: AIConfig }>('/api/v1/admin/settings/ai', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    });
  }

  testAdminAI() {
    return this.request<{ ok: boolean; reply: string }>('/api/v1/admin/settings/ai/test', {
      method: 'POST',
    });
  }

  getAdminAIOpsOverview(status = 'all') {
    const q = status && status !== 'all' ? `?status=${encodeURIComponent(status)}` : '';
    return this.request<{
      config: AIConfig;
      last_patrol: PatrolSummary | null;
      actions: AiOpsAction[];
      deploy_jobs: AiOpsDeployJob[];
      audit_logs: AiOpsAuditLog[];
    }>(`/api/v1/admin/ai-ops/overview${q}`);
  }

  runAdminAIOpsPatrol() {
    return this.request<{ summary: PatrolSummary; actions: AiOpsAction[] }>('/api/v1/admin/ai-ops/patrol', {
      method: 'POST',
    });
  }

  executeAdminAIOpsAction(id: number, message?: string) {
    return this.request<{ action: AiOpsAction }>(`/api/v1/admin/ai-ops/actions/${id}/execute`, {
      method: 'POST',
      body: JSON.stringify(message ? { message } : {}),
    });
  }

  dismissAdminAIOpsAction(id: number) {
    return this.request<{ action: AiOpsAction }>(`/api/v1/admin/ai-ops/actions/${id}/dismiss`, {
      method: 'POST',
    });
  }

  chatAdminAIOps(message: string, history: AIChatMessage[]) {
    return this.request<{ reply: string; used_llm: boolean }>('/api/v1/admin/ai-ops/chat', {
      method: 'POST',
      body: JSON.stringify({ message, history }),
    });
  }

  startAdminSSHDeploy(payload: {
    node_id?: number;
    host: string;
    port?: number;
    username?: string;
    password?: string;
    private_key?: string;
    command?: string;
  }) {
    return this.request<{ job: AiOpsDeployJob }>('/api/v1/admin/ai-ops/ssh-deploy', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  getAdminSSHDeployJob(id: number) {
    return this.request<{ job: AiOpsDeployJob }>(`/api/v1/admin/ai-ops/deploy-jobs/${id}`);
  }
}
