import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  BookOpen,
  Bot,
  CheckCircle2,
  CloudDownload,
  Copy,
  CreditCard,
  KeyRound,
  LayoutDashboard,
  Lock,
  LogOut,
  Megaphone,
  MessageSquare,
  PackageCheck,
  Pencil,
  Plus,
  Radar,
  RefreshCw,
  Search,
  Server,
  Settings,
  ShieldAlert,
  Terminal,
  Trash2,
  Users,
  Wallet,
} from 'lucide-react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type {
  AdminAnalytics,
  AdminDashboardStats,
  AdminNode,
  AgentProfile,
  Announcement,
  AppRelease,
  AuditRule,
  Coupon,
  NodeGroup,
  OnlineSession,
  Order,
  Plan,
  PollSummary,
  RedemptionCode,
  Ticket,
  User,
  VpsOffer,
  WithdrawalRequest,
} from '@swiftbird/shared-types';
import { AiOpsTab } from './AiOpsTab';
import { CommercialTabs } from './CommercialTabs';
import { ConfirmModal } from './ConfirmModal';
import { DashboardTab } from './DashboardTab';
import { TableEmptyRow } from './EmptyState';
import { OpsGuideTab } from './OpsGuideTab';
import { PaginationBar, usePagination } from './Pagination';
import { PlansAndCodesTab } from './PlansAndCodesTab';
import { ReleasesTab } from './ReleasesTab';
import { SettingsTab } from './SettingsTab';
import {
  formatExpireCountdown,
  nodeStatusMeta,
  orderStatusMeta,
  patternTypeLabel,
  ROUTE_LABELS,
  userRoleLabel,
  userStatusMeta,
  type ConfirmOptions,
  type NotifyFn,
} from './uiHelpers';
import { VpsPoolTab } from './VpsPoolTab';

type Tab =
  | 'dashboard'
  | 'nodes'
  | 'vps_pool'
  | 'sessions'
  | 'users'
  | 'codes'
  | 'agents'
  | 'marketing'
  | 'tickets'
  | 'releases'
  | 'ai_ops'
  | 'settings'
  | 'guide';

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(idx >= 3 ? 2 : 1)} ${units[idx]}`;
}

function formatCNY(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

export default function App() {
  const [apiBase, setApiBase] = useState(() => {
    const saved = (localStorage.getItem('sb_admin_api') || '').trim();
    const isLocalHost =
      typeof window !== 'undefined' &&
      (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost');
    const defaultOrigin = !isLocalHost && typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8088';
    const isOldLocal8080 = /^https?:\/\/(127\.0\.0\.1|localhost):8080\/?$/i.test(saved);
    if (isOldLocal8080 && !localStorage.getItem('sb_admin_api_migrated_8088')) {
      localStorage.setItem('sb_admin_api', defaultOrigin);
      localStorage.setItem('sb_admin_api_migrated_8088', '1');
      return defaultOrigin;
    }
    return saved || defaultOrigin;
  });
  const [token, setToken] = useState<string | null>(() => localStorage.getItem('sb_admin_token'));
  const isLocalDev =
    typeof window !== 'undefined' &&
    (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost');
  const [email, setEmail] = useState(() => localStorage.getItem('sb_admin_email') || 'admin@swiftbird.local');
  const [password, setPassword] = useState(() => (isLocalDev ? 'Admin@123456' : ''));
  const [authMode, setAuthMode] = useState<'login' | 'reset'>('login');
  const [authErr, setAuthErr] = useState('');
  const [authMsg, setAuthMsg] = useState('');
  const [resetCode, setResetCode] = useState('');
  const [resetPw, setResetPw] = useState('');
  const [resetPw2, setResetPw2] = useState('');
  const [resetCooldown, setResetCooldown] = useState(0);
  const [sendingResetCode, setSendingResetCode] = useState(false);
  const [loading, setLoading] = useState(false);

  const [tab, setTab] = useState<Tab>('dashboard');
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const [autoRefresh, setAutoRefresh] = useState(false);
  const [userSearch, setUserSearch] = useState('');
  const [userStatusFilter, setUserStatusFilter] = useState<'all' | 'active' | 'banned'>('all');
  const [orderStatusFilter, setOrderStatusFilter] = useState<'all' | 'provisioned' | 'pending' | 'refunded'>('all');
  const [hideChecklist, setHideChecklist] = useState(false);
  const [toast, setToast] = useState<{ msg: string; kind: 'ok' | 'error' } | null>(null);
  const toastTimerRef = useRef<number | null>(null);
  const [confirmOpts, setConfirmOpts] = useState<ConfirmOptions | null>(null);

  // Change admin password & email modals
  const [showChangePw, setShowChangePw] = useState(false);
  const [curPw, setCurPw] = useState('');
  const [nextPw, setNextPw] = useState('');
  const [nextPw2, setNextPw2] = useState('');
  const [showChangeEmail, setShowChangeEmail] = useState(false);
  const [emailCurPw, setEmailCurPw] = useState('');
  const [nextEmail, setNextEmail] = useState('');

  const [stats, setStats] = useState<AdminDashboardStats | null>(null);
  const [analytics, setAnalytics] = useState<AdminAnalytics | null>(null);
  const [analyticsLoading, setAnalyticsLoading] = useState(false);
  const [analyticsRange, setAnalyticsRange] = useState<7 | 14 | 30>(7);
  const [nodes, setNodes] = useState<AdminNode[]>([]);
  const [groups, setGroups] = useState<NodeGroup[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [plans, setPlans] = useState<Plan[]>([]);
  const [codes, setCodes] = useState<RedemptionCode[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [sessions, setSessions] = useState<OnlineSession[]>([]);
  const [agents, setAgents] = useState<AgentProfile[]>([]);
  const [withdrawals, setWithdrawals] = useState<WithdrawalRequest[]>([]);
  const [coupons, setCoupons] = useState<Coupon[]>([]);
  const [announcements, setAnnouncements] = useState<Announcement[]>([]);
  const [tickets, setTickets] = useState<Ticket[]>([]);
  const [releases, setReleases] = useState<AppRelease[]>([]);
  const [auditRules, setAuditRules] = useState<AuditRule[]>([]);
  const [vpsOffers, setVpsOffers] = useState<VpsOffer[]>([]);
  const [pollSummary, setPollSummary] = useState<PollSummary | null>(null);

  // User subscription modal
  const [editUser, setEditUser] = useState<User | null>(null);
  const [subAddDays, setSubAddDays] = useState<number>(30);
  const [subMaxDevices, setSubMaxDevices] = useState<number>(5);
  const [subQuotaGB, setSubQuotaGB] = useState<number>(120);

  // New / Edit node modal & install script modal
  const [showNodeModal, setShowNodeModal] = useState(false);
  const [editingNodeId, setEditingNodeId] = useState<number | null>(null);
  const [newNodeUid, setNewNodeUid] = useState('');
  const [newNodeName, setNewNodeName] = useState('');
  const [newNodeHost, setNewNodeHost] = useState('');
  const [newNodeCountry, setNewNodeCountry] = useState('JP');
  const [newNodeProvider, setNewNodeProvider] = useState('AWS Lightsail');
  const [newNodeCostYuan, setNewNodeCostYuan] = useState('35');
  const [newNodeCapTB, setNewNodeCapTB] = useState('2');
  const [newNodeGroupId, setNewNodeGroupId] = useState<number>(1);
  const [newNodeRouteType, setNewNodeRouteType] = useState('bgp');
  const [newNodeUdpFullCone, setNewNodeUdpFullCone] = useState(false);
  const [newNodeExpireDays, setNewNodeExpireDays] = useState('');
  const [installCmdModal, setInstallCmdModal] = useState<{ uid: string; cmd: string } | null>(null);

  // New audit rule inline inputs
  const [ruleName, setRuleName] = useState('');
  const [ruleType, setRuleType] = useState('domain_suffix');
  const [rulePattern, setRulePattern] = useState('');

  const client = useMemo(() => new SwiftBirdApiClient(apiBase, token), [apiBase, token]);

  const notify: NotifyFn = useCallback((msg, kind = 'ok') => {
    setToast({ msg, kind });
    if (toastTimerRef.current) {
      window.clearTimeout(toastTimerRef.current);
    }
    toastTimerRef.current = window.setTimeout(() => setToast(null), kind === 'error' ? 4500 : 3200);
  }, []);

  const loadAnalytics = useCallback(
    async (days: 7 | 14 | 30) => {
      if (!token) return;
      setAnalyticsLoading(true);
      try {
        const data = await client.getAdminAnalytics(days);
        setAnalytics(data);
      } catch (err) {
        notify(err instanceof Error ? err.message : '分析数据加载失败', 'error');
      } finally {
        setAnalyticsLoading(false);
      }
    },
    [token, client, notify],
  );

  const loadAll = useCallback(async () => {
    if (!token) return;
    setLoading(true);
    try {
      const [d, n, g, u, p, c, o, s, ag, wd, cp, an, tk, rl, ar, vo] = await Promise.all([
        client.getAdminDashboard(),
        client.listNodes(),
        client.listNodeGroups(),
        client.listUsers(),
        client.listPlans(),
        client.listRedemptionCodes(),
        client.listOrders(),
        client.listOnlineSessions(),
        client.listAdminAgents(),
        client.listAdminWithdrawals(),
        client.listAdminCoupons(),
        client.listAdminAnnouncements(),
        client.listAdminTickets(),
        client.listAdminReleases(),
        client.listAdminAuditRules(),
        client.listVpsOffers(),
      ]);
      setStats(d);
      setNodes(n.nodes);
      setGroups(g.groups);
      setUsers(u.users);
      setPlans(p.plans);
      setCodes(c.codes);
      setOrders(o.orders);
      setSessions(s.online_sessions);
      setAgents(ag.agents);
      setWithdrawals(wd.withdrawals);
      setCoupons(cp.coupons);
      setAnnouncements(an.announcements);
      setTickets(tk.tickets);
      setReleases(rl.releases);
      setAuditRules(ar.rules);
      setVpsOffers(vo.offers);
      setPollSummary(vo.last_summary);
      if (g.groups.length > 0 && newNodeGroupId === 1) {
        setNewNodeGroupId(g.groups[0].id);
      }
      void loadAnalytics(analyticsRange);
    } catch (err) {
      notify(err instanceof Error ? err.message : '数据加载失败', 'error');
    } finally {
      setLoading(false);
    }
  }, [token, client, notify, newNodeGroupId, loadAnalytics, analyticsRange]);

  useEffect(() => {
    const isOldLocal8080 = /^https?:\/\/(127\.0\.0\.1|localhost):8080\/?$/i.test(apiBase.trim());
    if (isOldLocal8080 && !localStorage.getItem('sb_admin_api_migrated_8088')) {
      localStorage.setItem('sb_admin_api', 'http://127.0.0.1:8088');
      localStorage.setItem('sb_admin_api_migrated_8088', '1');
      setApiBase('http://127.0.0.1:8088');
    }
  }, [apiBase]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    if (!autoRefresh || !token) return;
    const id = setInterval(() => void loadAll(), 15000);
    return () => clearInterval(id);
  }, [autoRefresh, token, loadAll]);

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: 0 });
  }, [tab]);

  const filteredUsers = useMemo(() => {
    const q = userSearch.trim().toLowerCase();
    return users.filter((u) => {
      if (userStatusFilter !== 'all' && u.status !== userStatusFilter) return false;
      if (!q) return true;
      return (
        String(u.id).includes(q) ||
        (u.email || '').toLowerCase().includes(q) ||
        (u.guest_device_id || '').toLowerCase().includes(q) ||
        u.invite_code.toLowerCase().includes(q)
      );
    });
  }, [users, userSearch, userStatusFilter]);

  const filteredOrders = useMemo(() => {
    if (orderStatusFilter === 'all') return orders;
    return orders.filter((o) => o.status === orderStatusFilter);
  }, [orders, orderStatusFilter]);

  const groupNameMap = useMemo(() => {
    const m: Record<number, string> = {};
    for (const g of groups) m[g.id] = g.name;
    return m;
  }, [groups]);

  const nodePager = usePagination(nodes, 10);
  const rulePager = usePagination(auditRules, 10);
  const userPager = usePagination(filteredUsers, 10);
  const sessionPager = usePagination(sessions, 10);
  const orderPager = usePagination(filteredOrders, 10);

  useEffect(() => {
    if (resetCooldown <= 0) return;
    const t = setTimeout(() => setResetCooldown((v) => Math.max(0, v - 1)), 1000);
    return () => clearTimeout(t);
  }, [resetCooldown]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setAuthErr('');
    setAuthMsg('');
    setLoading(true);
    try {
      client.setBaseURL(apiBase);
      const res = await client.login(email.trim(), password);
      if (res.user.role !== 'admin') {
        setAuthErr('当前账号非管理员角色');
        return;
      }
      localStorage.setItem('sb_admin_api', apiBase);
      localStorage.setItem('sb_admin_email', (res.user.email || email).trim());
      localStorage.setItem('sb_admin_token', res.token);
      setToken(res.token);
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : '登录失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleSendResetCode() {
    const trimmed = email.trim().toLowerCase();
    if (!trimmed) {
      setAuthErr('请先填写管理员邮箱');
      return;
    }
    setAuthErr('');
    setAuthMsg('');
    setSendingResetCode(true);
    try {
      client.setBaseURL(apiBase);
      const res = await client.sendPasswordResetCode(trimmed);
      setResetCooldown(res.cooldown_seconds || 60);
      setAuthMsg('验证码已发送至邮箱，10 分钟内有效');
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : '验证码发送失败');
    } finally {
      setSendingResetCode(false);
    }
  }

  async function handleResetPassword(e: React.FormEvent) {
    e.preventDefault();
    if (resetPw !== resetPw2) {
      setAuthErr('两次输入的新密码不一致');
      return;
    }
    setAuthErr('');
    setAuthMsg('');
    setLoading(true);
    try {
      client.setBaseURL(apiBase);
      await client.resetPassword(email.trim().toLowerCase(), resetCode.trim(), resetPw);
      setPassword('');
      setResetCode('');
      setResetPw('');
      setResetPw2('');
      setAuthMode('login');
      setAuthMsg('密码已重置，请使用新密码登录');
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : '重置密码失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleChangeEmail(e: React.FormEvent) {
    e.preventDefault();
    const trimmed = nextEmail.trim().toLowerCase();
    if (!trimmed) {
      notify('请输入新邮箱地址', 'error');
      return;
    }
    try {
      const res = await client.changeAdminEmail(emailCurPw, trimmed);
      localStorage.setItem('sb_admin_email', res.email);
      setEmail(res.email);
      setShowChangeEmail(false);
      setEmailCurPw('');
      setNextEmail('');
      notify(`管理员邮箱已更新为 ${res.email}`);
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '修改邮箱失败', 'error');
    }
  }

  function handleLogout() {
    localStorage.removeItem('sb_admin_token');
    setToken(null);
  }

  function openCreateNodeModal() {
    setEditingNodeId(null);
    setNewNodeUid('');
    setNewNodeName('');
    setNewNodeHost('');
    setNewNodeCountry('JP');
    setNewNodeProvider('AWS Lightsail');
    setNewNodeCostYuan('35');
    setNewNodeCapTB('2');
    setNewNodeGroupId(groups[0]?.id || 1);
    setNewNodeRouteType('bgp');
    setNewNodeUdpFullCone(false);
    setNewNodeExpireDays('');
    setShowNodeModal(true);
  }

  function openEditNodeModal(n: AdminNode) {
    setEditingNodeId(n.id);
    setNewNodeUid(n.node_uid);
    setNewNodeName(n.name);
    setNewNodeHost(n.host);
    setNewNodeCountry(n.country_code);
    setNewNodeProvider(n.provider || '');
    setNewNodeCostYuan(String(Math.round((n.monthly_cost_cents || 0) / 100)));
    setNewNodeCapTB(
      n.monthly_traffic_cap_bytes
        ? String(Number((n.monthly_traffic_cap_bytes / (1024 * 1024 * 1024 * 1024)).toFixed(2)))
        : '2',
    );
    setNewNodeGroupId(n.group_id);
    setNewNodeRouteType(n.route_type || 'standard');
    setNewNodeUdpFullCone(Boolean(n.udp_full_cone));
    setNewNodeExpireDays('');
    setShowNodeModal(true);
  }

  async function handleSaveNode(e: React.FormEvent) {
    e.preventDefault();
    try {
      const groupScene = groups.find((g) => g.id === newNodeGroupId)?.scene_tag || 'general';
      const costCents = Math.round(Number(newNodeCostYuan || '0') * 100);
      const capBytes = Math.round(Number(newNodeCapTB || '2') * 1024 * 1024 * 1024 * 1024);

      if (editingNodeId) {
        const expDays = newNodeExpireDays.trim() === '' ? undefined : Number(newNodeExpireDays);
        await client.updateNode(editingNodeId, {
          group_id: newNodeGroupId,
          name: newNodeName.trim(),
          country_code: newNodeCountry.trim().toUpperCase(),
          region: newNodeCountry.trim().toUpperCase(),
          provider: newNodeProvider.trim() || 'AWS Lightsail',
          monthly_cost_cents: costCents,
          monthly_traffic_cap_bytes: capBytes,
          route_type: newNodeRouteType,
          udp_full_cone: newNodeUdpFullCone,
          scene_tags: groupScene,
          host: newNodeHost.trim(),
          ...(expDays !== undefined ? { expire_days: expDays } : {}),
        });
        notify(`节点「${newNodeName.trim()}」已更新`);
      } else {
        const endpoints = JSON.stringify([
          {
            priority: 1,
            protocol: 'vless_reality',
            port: 443,
            sni: 'www.microsoft.com',
            reality_pub_key: 'REPLACE_WITH_NODE_PUBKEY',
            reality_short_id: '6ba85179e30d4fc2',
          },
          {
            priority: 2,
            protocol: 'hysteria2',
            port: 1443,
            sni: newNodeHost,
            obfs_password: 'swiftbird-hy2-obfs',
          },
        ]);
        await client.createNode({
          node_uid: newNodeUid.trim(),
          group_id: newNodeGroupId,
          name: newNodeName.trim(),
          country_code: newNodeCountry.trim().toUpperCase(),
          region: newNodeCountry.trim().toUpperCase(),
          provider: newNodeProvider.trim() || 'AWS Lightsail',
          monthly_cost_cents: costCents,
          monthly_traffic_cap_bytes: capBytes,
          auto_throttle_pct: 95,
          route_type: newNodeRouteType,
          udp_full_cone: newNodeUdpFullCone,
          scene_tags: groupScene,
          host: newNodeHost.trim(),
          probe_port: 443,
          endpoints_json: endpoints,
        });
        notify(`节点「${newNodeName.trim()}」已新增`);
      }
      setShowNodeModal(false);
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '保存节点失败', 'error');
    }
  }

  async function handleChangePassword(e: React.FormEvent) {
    e.preventDefault();
    if (nextPw !== nextPw2) {
      notify('两次输入的新密码不一致', 'error');
      return;
    }
    try {
      await client.changeAdminPassword(curPw, nextPw);
      setShowChangePw(false);
      setCurPw('');
      setNextPw('');
      setNextPw2('');
      notify('管理员密码已更新，下次请使用新密码登录');
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '修改密码失败', 'error');
    }
  }

  async function handleSaveSubscription(e: React.FormEvent) {
    e.preventDefault();
    if (!editUser) return;
    await client.updateUserSubscription(editUser.id, {
      add_days: subAddDays,
      max_devices: subMaxDevices,
      traffic_quota_gb: subQuotaGB,
      status: 'active',
    });
    notify(`已更新用户 #${editUser.id} 订阅`);
    setEditUser(null);
    await loadAll();
  }

  if (!token) {
    return (
      <div className="login-shell">
        {authMode === 'login' ? (
          <form className="login-card" onSubmit={handleLogin}>
            <div className="brand-row">
              <img src="./logo.svg" alt="飞羽加速" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
              <div>
                <div style={{ fontWeight: 700, fontSize: 17 }}>飞羽加速</div>
                <div style={{ fontSize: 12, color: 'var(--muted)' }}>管理后台</div>
              </div>
            </div>

            <div className="field">
              <label>控制面地址</label>
              <input value={apiBase} onChange={(e) => setApiBase(e.target.value)} required />
            </div>
            <div className="field">
              <label>管理员邮箱</label>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
            </div>
            <div className="field">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <label style={{ marginBottom: 0 }}>管理员密码</label>
                <button
                  type="button"
                  style={{
                    background: 'none',
                    border: 'none',
                    color: '#38bdf8',
                    fontSize: 12,
                    cursor: 'pointer',
                    padding: 0,
                  }}
                  onClick={() => {
                    setAuthErr('');
                    setAuthMsg('');
                    setAuthMode('reset');
                  }}
                >
                  忘记密码？
                </button>
              </div>
              <input
                type="password"
                style={{ marginTop: 6 }}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>

            {authErr && <div style={{ color: '#fca5a5', fontSize: 13, marginBottom: 12 }}>{authErr}</div>}
            {authMsg && <div style={{ color: '#6ee7b7', fontSize: 13, marginBottom: 12 }}>{authMsg}</div>}

            <button className="btn btn-primary" style={{ width: '100%', padding: '10px 14px' }} disabled={loading}>
              {loading ? '登录中...' : '进入管理后台'}
            </button>
          </form>
        ) : (
          <form className="login-card" onSubmit={handleResetPassword}>
            <div className="brand-row">
              <img src="./logo.svg" alt="飞羽加速" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
              <div>
                <div style={{ fontWeight: 700, fontSize: 17 }}>找回管理员密码</div>
                <div style={{ fontSize: 12, color: 'var(--muted)' }}>通过绑定邮箱验证码重置</div>
              </div>
            </div>

            <div className="field">
              <label>控制面地址</label>
              <input value={apiBase} onChange={(e) => setApiBase(e.target.value)} required />
            </div>
            <div className="field">
              <label>管理员邮箱</label>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
            </div>
            <div className="field">
              <label>邮箱验证码（6 位）</label>
              <div style={{ display: 'flex', gap: 8 }}>
                <input
                  value={resetCode}
                  onChange={(e) => setResetCode(e.target.value)}
                  maxLength={6}
                  placeholder="请输入 6 位验证码"
                  required
                />
                <button
                  type="button"
                  className="btn"
                  style={{ whiteSpace: 'nowrap', flexShrink: 0 }}
                  disabled={sendingResetCode || resetCooldown > 0}
                  onClick={() => void handleSendResetCode()}
                >
                  {sendingResetCode ? '发送中...' : resetCooldown > 0 ? `${resetCooldown}s 后重发` : '发送验证码'}
                </button>
              </div>
            </div>
            <div className="field">
              <label>新密码（至少 6 位，推荐 8 位）</label>
              <input type="password" minLength={6} value={resetPw} onChange={(e) => setResetPw(e.target.value)} required />
            </div>
            <div className="field">
              <label>确认新密码</label>
              <input type="password" minLength={6} value={resetPw2} onChange={(e) => setResetPw2(e.target.value)} required />
            </div>

            {authErr && <div style={{ color: '#fca5a5', fontSize: 13, marginBottom: 12 }}>{authErr}</div>}
            {authMsg && <div style={{ color: '#6ee7b7', fontSize: 13, marginBottom: 12 }}>{authMsg}</div>}

            <button className="btn btn-primary" style={{ width: '100%', padding: '10px 14px' }} disabled={loading}>
              {loading ? '重置中...' : '确认重置密码'}
            </button>
            <button
              type="button"
              className="btn btn-sm"
              style={{ width: '100%', marginTop: 8 }}
              onClick={() => {
                setAuthErr('');
                setAuthMsg('');
                setAuthMode('login');
              }}
            >
              返回密码登录
            </button>
          </form>
        )}
      </div>
    );
  }

  const pendingTickets = stats?.pending_tickets ?? tickets.filter((t) => t.status === 'open').length;
  const pendingWithdrawals = stats?.pending_withdrawals ?? withdrawals.filter((w) => w.status === 'pending').length;
  const providerCount = Object.keys(stats?.providers_distribution || {}).length;

  const alerts: { text: string; actionLabel: string; onClick: () => void }[] = [];
  if (stats?.using_default_password) {
    alerts.push({ text: '管理员仍在使用默认密码', actionLabel: '立即修改', onClick: () => setShowChangePw(true) });
  }
  if (pendingTickets > 0) {
    alerts.push({ text: `${pendingTickets} 条工单待回复`, actionLabel: '去回复', onClick: () => setTab('tickets') });
  }
  if (pendingWithdrawals > 0) {
    alerts.push({ text: `${pendingWithdrawals} 笔提现待审核`, actionLabel: '去审核', onClick: () => setTab('agents') });
  }
  if ((stats?.nodes_near_cap || 0) > 0) {
    alerts.push({ text: `${stats?.nodes_near_cap} 台节点流量 ≥ 80%`, actionLabel: '去查看', onClick: () => setTab('nodes') });
  }
  if ((stats?.expiring_nodes_7d || 0) > 0) {
    alerts.push({ text: `${stats?.expiring_nodes_7d} 台节点 7 天内到期`, actionLabel: '去处理', onClick: () => setTab('nodes') });
  }
  if (nodes.length > 0 && providerCount < 3) {
    alerts.push({ text: `当前仅 ${providerCount} 家云商（建议 ≥ 3 家分散风险）`, actionLabel: '去补货', onClick: () => setTab('vps_pool') });
  }

  const showOnboarding = !hideChecklist && Boolean(stats?.using_default_password || nodes.length < 2);

  return (
    <div className="app-layout">
      <aside className="sidebar">
        <div className="brand-row" style={{ padding: '4px 8px', marginBottom: 4 }}>
          <img src="./logo.svg" alt="飞羽加速" width={34} height={34} style={{ borderRadius: 9, flexShrink: 0 }} />
          <div>
            <div style={{ fontWeight: 700, fontSize: 15 }}>飞羽运营台</div>
            <div style={{ fontSize: 11, color: 'var(--muted)' }}>
              {stats?.online_nodes ?? 0}/{stats?.total_nodes ?? 0} 节点在线
            </div>
          </div>
        </div>

        <div className="nav-group-label">监控与服务器</div>
        <button className={`nav-item ${tab === 'dashboard' ? 'active' : ''}`} onClick={() => setTab('dashboard')}>
          <LayoutDashboard size={15} /> 概览
        </button>
        <button className={`nav-item ${tab === 'nodes' ? 'active' : ''}`} onClick={() => setTab('nodes')}>
          <Server size={15} /> 节点与防封 <span className="nav-count">{nodes.length}</span>
        </button>
        <button className={`nav-item ${tab === 'vps_pool' ? 'active' : ''}`} onClick={() => setTab('vps_pool')}>
          <CloudDownload size={15} /> VPS 货源池 <span className="nav-count">{vpsOffers.length}</span>
        </button>
        <button className={`nav-item ${tab === 'sessions' ? 'active' : ''}`} onClick={() => setTab('sessions')}>
          <Activity size={15} /> 在线与订单 <span className="nav-count">{sessions.length}</span>
        </button>

        <div className="nav-group-label">用户与商业</div>
        <button className={`nav-item ${tab === 'users' ? 'active' : ''}`} onClick={() => setTab('users')}>
          <Users size={15} /> 用户与订阅 <span className="nav-count">{users.length}</span>
        </button>
        <button className={`nav-item ${tab === 'codes' ? 'active' : ''}`} onClick={() => setTab('codes')}>
          <KeyRound size={15} /> 套餐与兑换码 <span className="nav-count">{plans.length}</span>
        </button>
        <button className={`nav-item ${tab === 'agents' ? 'active' : ''}`} onClick={() => setTab('agents')}>
          <Wallet size={15} /> 代理与提现{' '}
          <span className={`nav-count ${pendingWithdrawals > 0 ? 'nav-count-warn' : ''}`}>
            {pendingWithdrawals > 0 ? `${pendingWithdrawals}待审` : withdrawals.length}
          </span>
        </button>

        <div className="nav-group-label">运营支持</div>
        <button className={`nav-item ${tab === 'marketing' ? 'active' : ''}`} onClick={() => setTab('marketing')}>
          <Megaphone size={15} /> 优惠券与公告
        </button>
        <button className={`nav-item ${tab === 'tickets' ? 'active' : ''}`} onClick={() => setTab('tickets')}>
          <MessageSquare size={15} /> 客服工单{' '}
          <span className={`nav-count ${pendingTickets > 0 ? 'nav-count-warn' : ''}`}>
            {pendingTickets > 0 ? `${pendingTickets}待回` : tickets.length}
          </span>
        </button>
        <button className={`nav-item ${tab === 'releases' ? 'active' : ''}`} onClick={() => setTab('releases')}>
          <PackageCheck size={15} /> 版本发布
        </button>
        <button className={`nav-item ${tab === 'ai_ops' ? 'active' : ''}`} onClick={() => setTab('ai_ops')}>
          <Bot size={15} /> AI 运维中心
        </button>
        <button className={`nav-item ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
          <Settings size={15} /> 系统设置
        </button>
        <button className={`nav-item ${tab === 'guide' ? 'active' : ''}`} onClick={() => setTab('guide')}>
          <BookOpen size={15} /> 新手使用手册
        </button>

        <div style={{ marginTop: 'auto', paddingTop: 12, borderTop: '1px solid var(--border)', display: 'flex', flexDirection: 'column', gap: 6 }}>
          <div
            style={{
              fontSize: 11,
              color: 'var(--muted)',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              padding: '0 2px',
            }}
            title={users.find((u) => u.role === 'admin')?.email || email}
          >
            {users.find((u) => u.role === 'admin')?.email || email}
          </div>
          <button
            className="btn btn-sm"
            style={{ width: '100%' }}
            onClick={() => {
              setNextEmail(users.find((u) => u.role === 'admin')?.email || email);
              setEmailCurPw('');
              setShowChangeEmail(true);
            }}
          >
            <Settings size={13} /> 修改管理员邮箱
          </button>
          <button className="btn btn-sm" style={{ width: '100%' }} onClick={() => setShowChangePw(true)}>
            <Lock size={13} /> 修改管理员密码
          </button>
          <button className="btn btn-sm" style={{ width: '100%' }} onClick={handleLogout}>
            <LogOut size={13} /> 退出登录
          </button>
        </div>
      </aside>

      <main className="main-content">
        <div className="topbar">
          <div>
            <h2 style={{ margin: 0, fontSize: 19 }}>
              {tab === 'dashboard' && '运营概览'}
              {tab === 'nodes' && '节点集群与机房防封'}
              {tab === 'vps_pool' && 'VPS 货源与自动轮询池'}
              {tab === 'sessions' && '实时在线与订单流水'}
              {tab === 'users' && '用户与订阅管理'}
              {tab === 'codes' && '套餐定价与兑换码'}
              {tab === 'agents' && '代理与提现审核'}
              {tab === 'marketing' && '优惠券与公告'}
              {tab === 'tickets' && '客服工单'}
              {tab === 'releases' && '客户端版本发布'}
              {tab === 'ai_ops' && 'AI 自动化运维与巡检中心'}
              {tab === 'settings' && '系统设置（支付、邮箱与 AI）'}
              {tab === 'guide' && '新手运营手册与链路指南'}
            </h2>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 3 }}>
              控制面：{apiBase} · 数据库：{stats?.db_driver || '-'} · 状态层：{stats?.state_backend || '-'}
            </div>
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <button
              className={`btn ${autoRefresh ? 'btn-primary' : ''}`}
              onClick={() => setAutoRefresh((v) => !v)}
            >
              <Activity size={13} /> {autoRefresh ? '自动刷新中 (15s)' : '开启自动刷新'}
            </button>
            <button
              className="btn"
              onClick={async () => {
                const res = await client.runPoller(false);
                notify(`节点巡检完成：${res.summary.reachable_nodes}/${res.summary.polled_nodes} 可达`);
                await loadAll();
              }}
            >
              <Radar size={13} /> 巡检节点
            </button>
            <button className="btn" onClick={() => void loadAll()} disabled={loading}>
              <RefreshCw size={13} /> 刷新
            </button>
          </div>
        </div>

        <div className="main-scroll" ref={scrollRef}>
        {tab === 'dashboard' && stats && (
          <DashboardTab
            client={client}
            stats={stats}
            analytics={analytics}
            analyticsLoading={analyticsLoading}
            rangeDays={analyticsRange}
            onRangeChange={(d) => {
              setAnalyticsRange(d);
              void loadAnalytics(d);
            }}
            nodes={nodes}
            groups={groups}
            plans={plans}
            auditRules={auditRules}
            vpsOffers={vpsOffers}
            alerts={alerts}
            showOnboarding={showOnboarding}
            onHideChecklist={() => setHideChecklist(true)}
            onOpenChangePw={() => setShowChangePw(true)}
            onNavigate={(nextTab) => setTab(nextTab)}
            onRefreshAll={loadAll}
            notify={notify}
            formatBytes={formatBytes}
            formatCNY={formatCNY}
          />
        )}

        {tab === 'nodes' && (
          <>
            <div className="card table-card" style={{ flex: 1.25 }}>
              <div className="card-header">
                <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                  已上线节点列表（达 95% 流量自动降权，100% 摘除防超额扣费；<strong>UDP</strong> 仅游戏联机/语音需要，纯网页/视频节点可关闭）
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button className="btn btn-sm" onClick={() => setTab('vps_pool')}>
                    <CloudDownload size={13} /> 从货源池一键添加
                  </button>
                  <button className="btn btn-primary btn-sm" onClick={openCreateNodeModal}>
                    <Plus size={13} /> 手动新增节点
                  </button>
                </div>
              </div>
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>节点 / 分组 / 主机</th>
                      <th>云商 / 月费 / 到期</th>
                      <th>本月流量 / 封顶</th>
                      <th>延迟 / 负载</th>
                      <th>状态</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {nodePager.pagedItems.length === 0 ? (
                      <TableEmptyRow
                        colSpan={6}
                        variant="servers"
                        title="暂无上线节点"
                        description="可从「VPS 货源池」一键导入，或点击右上角「手动新增节点」。"
                        action={
                          <button type="button" className="btn btn-sm btn-primary" onClick={() => setTab('vps_pool')}>
                            前往 VPS 货源池
                          </button>
                        }
                      />
                    ) : nodePager.pagedItems.map((n) => {
                      const cap = n.monthly_traffic_cap_bytes || 0;
                      const used = n.monthly_traffic_used_bytes || 0;
                      const pct = cap > 0 ? Math.min(100, Math.round((used * 100) / cap)) : 0;
                      const barColor = pct >= 90 ? 'var(--danger)' : pct >= 70 ? 'var(--warn)' : 'var(--ok)';
                      const st = nodeStatusMeta(n.status);
                      const exp = formatExpireCountdown(n.expire_at);
                      return (
                        <tr key={n.id}>
                          <td>
                            <div style={{ display: 'flex', alignItems: 'center', gap: 5, flexWrap: 'wrap' }}>
                              <strong>{n.name}</strong>
                              <span className="badge badge-warn" style={{ fontSize: 10.5 }}>
                                {groupNameMap[n.group_id] || `分组#${n.group_id}`}
                              </span>
                              <span className="badge badge-info" style={{ fontSize: 10.5 }}>
                                {ROUTE_LABELS[n.route_type || 'standard'] || n.route_type}
                              </span>
                              {n.udp_full_cone && (
                                <span className="badge badge-ok" style={{ fontSize: 10.5 }}>UDP Full Cone</span>
                              )}
                            </div>
                            <div className="mono" style={{ color: 'var(--muted)' }}>
                              {n.host}:{n.probe_port}
                            </div>
                          </td>
                          <td>
                            <div>{n.provider || '-'}</div>
                            <div style={{ fontSize: 11.5, color: 'var(--muted)' }}>
                              {formatCNY(n.monthly_cost_cents || 0)}/月 ·{' '}
                              <span style={{ color: exp.tone === 'danger' ? '#fca5a5' : exp.tone === 'warn' ? '#fcd34d' : 'var(--muted)' }}>
                                {exp.text}
                              </span>
                            </div>
                          </td>
                          <td>
                            <div style={{ fontSize: 12 }}>
                              {formatBytes(used)} / {cap > 0 ? formatBytes(cap) : '不限'} ({pct}%)
                            </div>
                            <div className="progress-track">
                              <div className="progress-bar" style={{ width: `${pct}%`, background: barColor }} />
                            </div>
                          </td>
                          <td className="mono">
                            {n.latency_ms ? `${n.latency_ms}ms` : '-'} / {n.load_percent}%
                          </td>
                          <td>
                            <span className={`badge ${st.cls}`}>
                              {st.label}
                            </span>
                          </td>
                          <td>
                            <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
                              <button className="btn btn-sm" onClick={() => openEditNodeModal(n)}>
                                <Pencil size={12} /> 编辑
                              </button>
                              <button
                                className="btn btn-sm"
                                title="获取一键装机命令"
                                onClick={async () => {
                                  try {
                                    const res = await client.getNodeInstallCommand(n.id);
                                    setInstallCmdModal({ uid: res.node_uid, cmd: res.install_command });
                                  } catch (err) {
                                    notify(err instanceof Error ? err.message : '获取装机命令失败', 'error');
                                  }
                                }}
                              >
                                <Terminal size={12} /> 装机命令
                              </button>
                              <button
                                className="btn btn-sm"
                                onClick={async () => {
                                  try {
                                    const next = n.status === 'online' ? 'maintenance' : 'online';
                                    await client.updateNode(n.id, { status: next });
                                    notify(`节点「${n.name}」已切换为${next === 'online' ? '在线' : '维护中'}`);
                                    await loadAll();
                                  } catch (err) {
                                    notify(err instanceof Error ? err.message : '状态切换失败', 'error');
                                  }
                                }}
                              >
                                {n.status === 'online' ? '切维护' : '上线'}
                              </button>
                              <button
                                className="btn btn-sm"
                                title="UDP Full Cone 仅用于联机游戏匹配/语音低延迟，纯网页或视频节点无需开启"
                                onClick={async () => {
                                  try {
                                    await client.updateNode(n.id, { udp_full_cone: !n.udp_full_cone });
                                    notify(`节点「${n.name}」UDP Full Cone 已${n.udp_full_cone ? '关闭' : '开启'}`);
                                    await loadAll();
                                  } catch (err) {
                                    notify(err instanceof Error ? err.message : '操作失败', 'error');
                                  }
                                }}
                              >
                                {n.udp_full_cone ? '关 UDP' : '开 UDP'}
                              </button>
                              <button
                                className="btn btn-sm"
                                onClick={() =>
                                  setConfirmOpts({
                                    title: `清零节点「${n.name}」本月流量？`,
                                    message: '仅重置本系统统计的当月已用流量并将节点恢复为在线状态，请在云商新账期流量包重置后执行。',
                                    confirmLabel: '确认清零',
                                    onConfirm: async () => {
                                      await client.updateNode(n.id, { reset_monthly_traffic: true, status: 'online' });
                                      notify(`已重置「${n.name}」本月流量`);
                                      await loadAll();
                                    },
                                  })
                                }
                              >
                                清零流量
                              </button>
                              <button
                                className="btn btn-danger btn-sm"
                                title="删除节点"
                                onClick={() =>
                                  setConfirmOpts({
                                    title: `删除节点「${n.name}」？`,
                                    message: '删除后客户端将无法再连接到该节点；注意此操作不会自动退订云商 VPS，如需停费请同时到云商后台释放机器。',
                                    confirmLabel: '确认删除',
                                    danger: true,
                                    onConfirm: async () => {
                                      await client.deleteNode(n.id);
                                      notify(`已删除节点「${n.name}」`);
                                      await loadAll();
                                    },
                                  })
                                }
                              >
                                <Trash2 size={12} />
                              </button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                page={nodePager.page}
                totalPages={nodePager.totalPages}
                pageSize={nodePager.pageSize}
                total={nodePager.total}
                startIdx={nodePager.startIdx}
                endIdx={nodePager.endIdx}
                onPageChange={nodePager.setPage}
                onPageSizeChange={nodePager.setPageSize}
              />
            </div>

            <div className="card table-card" style={{ flex: 1 }}>
              <h3 style={{ marginTop: 0, fontSize: 15 }}>机房防封审计规则（自动同步全部节点拦截）</h3>
              <div className="inline-form">
                <div className="field" style={{ marginBottom: 0, flex: 1 }}>
                  <label>规则说明</label>
                  <input value={ruleName} onChange={(e) => setRuleName(e.target.value)} placeholder="如：禁止某风险域名" />
                </div>
                <div className="field" style={{ marginBottom: 0 }}>
                  <label>匹配类型</label>
                  <select value={ruleType} onChange={(e) => setRuleType(e.target.value)}>
                    <option value="protocol">协议 (protocol)</option>
                    <option value="port">端口 (port)</option>
                    <option value="domain_suffix">域名后缀 (domain_suffix)</option>
                    <option value="ip_cidr">网段 (ip_cidr)</option>
                  </select>
                </div>
                <div className="field" style={{ marginBottom: 0 }}>
                  <label>规则值</label>
                  <input value={rulePattern} onChange={(e) => setRulePattern(e.target.value)} placeholder="如 587 或 spam.com" />
                </div>
                <button
                  className="btn btn-primary"
                  onClick={async () => {
                    if (!ruleName.trim() || !rulePattern.trim()) return;
                    await client.createAdminAuditRule(ruleName.trim(), ruleType, rulePattern.trim());
                    setRuleName('');
                    setRulePattern('');
                    notify('已新增防封规则');
                    await loadAll();
                  }}
                >
                  <Plus size={14} /> 添加规则
                </button>
              </div>
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>规则说明</th>
                      <th>类型</th>
                      <th>规则值</th>
                      <th>状态</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rulePager.pagedItems.length === 0 ? (
                      <TableEmptyRow
                        colSpan={5}
                        variant="shield"
                        title="暂无防封审计规则"
                        description="建议配置 BT/P2P 与 SMTP 端口拦截规则，降低机房滥用投诉风险。"
                      />
                    ) : rulePager.pagedItems.map((r) => (
                      <tr key={r.id}>
                        <td>{r.name}</td>
                        <td>{patternTypeLabel(r.pattern_type)}</td>
                        <td className="mono">{r.pattern}</td>
                        <td>
                          <span className={`badge ${r.enabled ? 'badge-ok' : 'badge-warn'}`}>
                            {r.enabled ? '拦截中' : '已停用'}
                          </span>
                        </td>
                        <td>
                          <div style={{ display: 'flex', gap: 5 }}>
                            <button
                              className="btn btn-sm"
                              onClick={async () => {
                                try {
                                  await client.toggleAdminAuditRule(r.id, !r.enabled);
                                  notify(`规则已${r.enabled ? '停用' : '启用'}`);
                                  await loadAll();
                                } catch (err) {
                                  notify(err instanceof Error ? err.message : '操作失败', 'error');
                                }
                              }}
                            >
                              {r.enabled ? '停用' : '启用'}
                            </button>
                            <button
                              className="btn btn-danger btn-sm"
                              title="删除规则"
                              onClick={() =>
                                setConfirmOpts({
                                  title: `删除防封规则「${r.name}」？`,
                                  message: '删除后节点将不再拦截该流量特征（不建议删除默认的 BT/P2P 与 SMTP 规则，以免触发机房投诉）。',
                                  confirmLabel: '确认删除',
                                  danger: true,
                                  onConfirm: async () => {
                                    await client.deleteAdminAuditRule(r.id);
                                    notify('防封规则已删除');
                                    await loadAll();
                                  },
                                })
                              }
                            >
                              <Trash2 size={12} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                page={rulePager.page}
                totalPages={rulePager.totalPages}
                pageSize={rulePager.pageSize}
                total={rulePager.total}
                startIdx={rulePager.startIdx}
                endIdx={rulePager.endIdx}
                onPageChange={rulePager.setPage}
                onPageSizeChange={rulePager.setPageSize}
              />
            </div>
          </>
        )}

        {tab === 'vps_pool' && (
          <VpsPoolTab
            client={client}
            offers={vpsOffers}
            groups={groups}
            lastSummary={pollSummary}
            onRefresh={loadAll}
            notify={notify}
            confirmAction={setConfirmOpts}
          />
        )}

        {tab === 'users' && (
          <div className="card table-card">
            <div className="card-header">
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <Search size={15} color="var(--muted)" />
                  <input
                    className="search-input"
                    style={{ width: 260 }}
                    value={userSearch}
                    onChange={(e) => {
                      setUserSearch(e.target.value);
                      userPager.setPage(1);
                    }}
                    placeholder="搜索邮箱 / 设备号 / 邀请码 / ID"
                  />
                </div>
                <div className="chip-bar" style={{ marginBottom: 0 }}>
                  {(['all', 'active', 'banned'] as const).map((st) => (
                    <button
                      key={st}
                      className={`chip ${userStatusFilter === st ? 'active' : ''}`}
                      onClick={() => {
                        setUserStatusFilter(st);
                        userPager.setPage(1);
                      }}
                    >
                      {st === 'all' ? '全部' : st === 'active' ? '正常' : '已封禁'}
                    </button>
                  ))}
                </div>
              </div>
              <span style={{ fontSize: 12, color: 'var(--muted)' }}>
                显示 {filteredUsers.length} / {users.length} 位用户
              </span>
            </div>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>ID / 账号</th>
                    <th>角色 / 状态</th>
                    <th>当前套餐</th>
                    <th>流量使用</th>
                    <th>到期时间</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {userPager.pagedItems.length === 0 ? (
                    <TableEmptyRow
                      colSpan={6}
                      variant="search"
                      title="未找到匹配的用户"
                      description="尝试清空搜索关键词或切换为「全部」状态查看所有注册与试用用户。"
                      action={
                        (userSearch || userStatusFilter !== 'all') ? (
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => {
                              setUserSearch('');
                              setUserStatusFilter('all');
                              userPager.setPage(1);
                            }}
                          >
                            重置筛选
                          </button>
                        ) : undefined
                      }
                    />
                  ) : userPager.pagedItems.map((u) => (
                    <tr key={u.id}>
                      <td>
                        <strong>#{u.id}</strong>{' '}
                        {u.email || <span className="mono">试用:{u.guest_device_id}</span>}
                        <div className="mono" style={{ color: 'var(--muted)' }}>
                          邀请码: {u.invite_code}
                        </div>
                      </td>
                      <td>
                        <div style={{ display: 'flex', gap: 5 }}>
                          <span className="badge badge-info">{userRoleLabel(u.role)}</span>
                          <span className={`badge ${userStatusMeta(u.status).cls}`}>
                            {userStatusMeta(u.status).label}
                          </span>
                        </div>
                      </td>
                      <td>
                        {u.subscription?.plan_name || '-'}
                        <div style={{ fontSize: 11.5, color: 'var(--muted)' }}>
                          上限 {u.subscription?.max_devices ?? '-'} 台
                        </div>
                      </td>
                      <td>
                        {u.subscription
                          ? `${formatBytes(u.subscription.traffic_used_bytes)} / ${formatBytes(u.subscription.traffic_quota_bytes)}`
                          : '-'}
                      </td>
                      <td>
                        {u.subscription?.expire_at
                          ? new Date(u.subscription.expire_at).toLocaleDateString()
                          : '-'}
                      </td>
                      <td>
                        <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
                          <button
                            className="btn btn-sm"
                            onClick={() => {
                              setEditUser(u);
                              setSubMaxDevices(u.subscription?.max_devices || 3);
                            }}
                          >
                            调权
                          </button>
                          {u.role === 'user' && (
                            <button
                              className="btn btn-sm"
                              onClick={async () => {
                                await client.upsertAdminAgent(u.id, '', 2000);
                                notify(`已将用户 #${u.id} 设为代理（默认 20% 分成）`);
                                await loadAll();
                              }}
                            >
                              升为代理
                            </button>
                          )}
                          {u.role !== 'admin' && (
                            <button
                              className={`btn btn-sm ${u.status === 'active' ? 'btn-danger' : ''}`}
                              onClick={() => {
                                const next = u.status === 'active' ? 'banned' : 'active';
                                setConfirmOpts({
                                  title: `${next === 'banned' ? '封禁' : '解封'}用户 #${u.id}？`,
                                  message:
                                    next === 'banned'
                                      ? '封禁后该账号将无法登录或获取新节点连接；你可以随时在此解封恢复。'
                                      : '解封后该账号将恢复正常登录与使用权限。',
                                  confirmLabel: next === 'banned' ? '确认封禁' : '确认解封',
                                  danger: next === 'banned',
                                  onConfirm: async () => {
                                    await client.updateUserStatus(u.id, next);
                                    notify(`用户 #${u.id} 已${next === 'banned' ? '封禁' : '解封'}`);
                                    await loadAll();
                                  },
                                });
                              }}
                            >
                              {u.status === 'active' ? '封禁' : '解封'}
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <PaginationBar
              page={userPager.page}
              totalPages={userPager.totalPages}
              pageSize={userPager.pageSize}
              total={userPager.total}
              startIdx={userPager.startIdx}
              endIdx={userPager.endIdx}
              onPageChange={userPager.setPage}
              onPageSizeChange={userPager.setPageSize}
            />
          </div>
        )}

        {tab === 'codes' && (
          <PlansAndCodesTab
            client={client}
            plans={plans}
            codes={codes}
            onRefresh={loadAll}
            notify={notify}
          />
        )}

        {tab === 'sessions' && (
          <>
            <div className="card table-card" style={{ flex: 0.9 }}>
              <h3 style={{ marginTop: 0, fontSize: 15 }}>实时在线设备 ({sessions.length})</h3>
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>用户 ID</th>
                      <th>设备 / 平台</th>
                      <th>所在节点</th>
                      <th>客户端 IP</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {sessionPager.pagedItems.length === 0 ? (
                      <TableEmptyRow
                        colSpan={5}
                        variant="radar"
                        title="当前暂无在线设备"
                        description="当用户在手机或桌面客户端点击连接后，活跃会话会实时出现在这里。"
                      />
                    ) : (
                      sessionPager.pagedItems.map((s) => (
                        <tr key={s.session_id}>
                          <td>#{s.user_id}</td>
                          <td>
                            {s.device_name || s.device_uid} ({s.platform})
                            <div className="mono" style={{ color: 'var(--muted)' }}>{s.device_uid}</div>
                          </td>
                          <td className="mono">{s.node_uid}</td>
                          <td className="mono">{s.client_ip}</td>
                          <td>
                            <button
                              className="btn btn-danger btn-sm"
                              onClick={() =>
                                setConfirmOpts({
                                  title: `强制下线设备「${s.device_name || s.device_uid}」？`,
                                  message: '会立即断开该设备的当前会话凭证，对方需重新发起连接（若账号未封禁仍可重连）。',
                                  confirmLabel: '确认强踢',
                                  danger: true,
                                  onConfirm: async () => {
                                    await client.kickOnlineSession(s.user_id, s.device_uid);
                                    notify(`已强制下线 ${s.device_name || s.device_uid}`);
                                    await loadAll();
                                  },
                                })
                              }
                            >
                              <ShieldAlert size={12} /> 强踢下线
                            </button>
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                page={sessionPager.page}
                totalPages={sessionPager.totalPages}
                pageSize={sessionPager.pageSize}
                total={sessionPager.total}
                startIdx={sessionPager.startIdx}
                endIdx={sessionPager.endIdx}
                onPageChange={sessionPager.setPage}
                onPageSizeChange={sessionPager.setPageSize}
              />
            </div>

            <div className="card table-card" style={{ flex: 1.1 }}>
              <div className="card-header">
                <h3 style={{ margin: 0, fontSize: 15 }}>
                  <CreditCard size={15} style={{ verticalAlign: 'middle', marginRight: 6 }} />
                  订单流水与退款冲正 ({filteredOrders.length})
                </h3>
                <div className="chip-bar" style={{ marginBottom: 0 }}>
                  {(['all', 'provisioned', 'pending', 'refunded'] as const).map((st) => (
                    <button
                      key={st}
                      className={`chip ${orderStatusFilter === st ? 'active' : ''}`}
                      onClick={() => {
                        setOrderStatusFilter(st);
                        orderPager.setPage(1);
                      }}
                    >
                      {st === 'all' ? '全部' : orderStatusMeta(st).label}
                    </button>
                  ))}
                </div>
              </div>
              <div className="table-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>订单号</th>
                      <th>用户</th>
                      <th>渠道</th>
                      <th>金额</th>
                      <th>状态</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {orderPager.pagedItems.length === 0 ? (
                      <TableEmptyRow
                        colSpan={6}
                        variant="orders"
                        title="暂无订单记录"
                        description={
                          orderStatusFilter === 'all'
                            ? '用户通过客户端或官网下单支付后，订单流水与退款冲正入口将展示于此。'
                            : '当前状态筛选下暂无订单，可切换为「全部」查看。'
                        }
                        action={
                          orderStatusFilter !== 'all' ? (
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={() => {
                                setOrderStatusFilter('all');
                                orderPager.setPage(1);
                              }}
                            >
                              查看全部订单
                            </button>
                          ) : undefined
                        }
                      />
                    ) : (
                      orderPager.pagedItems.map((o) => (
                        <tr key={o.id}>
                          <td className="mono">{o.order_no}</td>
                          <td>#{o.user_id}</td>
                          <td>{o.channel}</td>
                          <td>{formatCNY(o.amount_cents)}</td>
                          <td>
                            <span className={`badge ${orderStatusMeta(o.status).cls}`}>
                              {orderStatusMeta(o.status).label}
                            </span>
                          </td>
                          <td>
                            {o.status === 'provisioned' && (
                              <button
                                className="btn btn-danger btn-sm"
                                onClick={() =>
                                  setConfirmOpts({
                                    title: `退款并冲正订单 ${o.order_no}？`,
                                    message: `金额 ${formatCNY(o.amount_cents)}。此操作将把订单标记为已退款，并自动收回关联渠道代理的冻结佣金。`,
                                    confirmLabel: '确认退款冲正',
                                    danger: true,
                                    onConfirm: async () => {
                                      await client.refundOrder(o.order_no, 'admin_console_refund');
                                      notify(`订单 ${o.order_no} 已退款并冲正关联冻结佣金`);
                                      await loadAll();
                                    },
                                  })
                                }
                              >
                                退款并冲正
                              </button>
                            )}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                page={orderPager.page}
                totalPages={orderPager.totalPages}
                pageSize={orderPager.pageSize}
                total={orderPager.total}
                startIdx={orderPager.startIdx}
                endIdx={orderPager.endIdx}
                onPageChange={orderPager.setPage}
                onPageSizeChange={orderPager.setPageSize}
              />
            </div>
          </>
        )}

        {(tab === 'agents' || tab === 'marketing' || tab === 'tickets') && (
          <CommercialTabs
            tab={tab}
            client={client}
            agents={agents}
            withdrawals={withdrawals}
            coupons={coupons}
            announcements={announcements}
            tickets={tickets}
            onRefresh={loadAll}
            notify={notify}
            confirmAction={setConfirmOpts}
          />
        )}

        {tab === 'releases' && (
          <ReleasesTab
            client={client}
            releases={releases}
            onRefresh={loadAll}
            notify={notify}
            confirmAction={setConfirmOpts}
          />
        )}

        {tab === 'ai_ops' && (
          <AiOpsTab
            client={client}
            nodes={nodes}
            onRefreshAll={loadAll}
            onOpenSettings={() => setTab('settings')}
            notify={notify}
          />
        )}

        {tab === 'settings' && (
          <SettingsTab
            client={client}
            notify={notify}
            onSettingsChanged={() => void loadAll()}
          />
        )}

        {tab === 'guide' && (
          <OpsGuideTab onNavigate={(next) => setTab(next)} />
        )}
        </div>
      </main>

      {editUser && (
        <div className="modal-backdrop" onClick={() => setEditUser(null)}>
          <form className="modal-card" onClick={(e) => e.stopPropagation()} onSubmit={handleSaveSubscription}>
            <h3 style={{ marginTop: 0 }}>调整用户 #{editUser.id} 订阅</h3>
            <div className="field">
              <label>延长天数</label>
              <input type="number" value={subAddDays} onChange={(e) => setSubAddDays(Number(e.target.value))} />
            </div>
            <div className="field">
              <label>并发设备上限</label>
              <input type="number" min={1} value={subMaxDevices} onChange={(e) => setSubMaxDevices(Number(e.target.value))} />
            </div>
            <div className="field">
              <label>月度流量配额 (GB)</label>
              <input type="number" min={1} value={subQuotaGB} onChange={(e) => setSubQuotaGB(Number(e.target.value))} />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" className="btn" onClick={() => setEditUser(null)}>取消</button>
              <button type="submit" className="btn btn-primary">保存变更</button>
            </div>
          </form>
        </div>
      )}

      {showNodeModal && (
        <div className="modal-backdrop" onClick={() => setShowNodeModal(false)}>
          <form className="modal-card" style={{ maxWidth: 580 }} onClick={(e) => e.stopPropagation()} onSubmit={handleSaveNode}>
            <h3 style={{ marginTop: 0 }}>{editingNodeId ? '编辑节点配置' : '手动新增节点'}</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>节点唯一 UID</label>
                <input
                  value={newNodeUid}
                  onChange={(e) => setNewNodeUid(e.target.value)}
                  placeholder="node-jp-02"
                  disabled={Boolean(editingNodeId)}
                  required
                />
              </div>
              <div className="field">
                <label>展示名称</label>
                <input value={newNodeName} onChange={(e) => setNewNodeName(e.target.value)} placeholder="日本大阪 02" required />
              </div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 100px', gap: 10 }}>
              <div className="field">
                <label>所属分组</label>
                <select value={newNodeGroupId} onChange={(e) => setNewNodeGroupId(Number(e.target.value))}>
                  {groups.map((g) => (
                    <option key={g.id} value={g.id}>{g.name}</option>
                  ))}
                </select>
              </div>
              <div className="field">
                <label>国家码</label>
                <input value={newNodeCountry} onChange={(e) => setNewNodeCountry(e.target.value)} maxLength={4} required />
              </div>
            </div>
            <div className="field">
              <label>节点 IP 或域名（换 IP 后直接改这里）</label>
              <input value={newNodeHost} onChange={(e) => setNewNodeHost(e.target.value)} placeholder="jp02.edge.your-domain.com" required />
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>云厂商</label>
                <input value={newNodeProvider} onChange={(e) => setNewNodeProvider(e.target.value)} />
              </div>
              <div className="field">
                <label>线路类型</label>
                <select value={newNodeRouteType} onChange={(e) => setNewNodeRouteType(e.target.value)}>
                  <option value="cn2_gia">CN2 GIA</option>
                  <option value="as9929">AS9929</option>
                  <option value="cmin2">CMIN2</option>
                  <option value="bgp">优质 BGP</option>
                  <option value="iplc">合规专线</option>
                  <option value="standard">普通国际</option>
                </select>
              </div>
              <div className="field">
                <label>月成本 (元)</label>
                <input type="number" value={newNodeCostYuan} onChange={(e) => setNewNodeCostYuan(e.target.value)} />
              </div>
              <div className="field">
                <label>月流量上限 (TB)</label>
                <input type="number" step="0.5" value={newNodeCapTB} onChange={(e) => setNewNodeCapTB(e.target.value)} />
              </div>
            </div>
            {editingNodeId && (
              <div className="field">
                <label>重设到期提醒天数（留空保持不变；填 30 表示 30 天后到期；填 0 清除到期）</label>
                <input
                  type="number"
                  min={0}
                  value={newNodeExpireDays}
                  onChange={(e) => setNewNodeExpireDays(e.target.value)}
                  placeholder="留空不修改"
                />
              </div>
            )}
            <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12.5, marginBottom: 14, cursor: 'pointer' }}>
              <input
                type="checkbox"
                checked={newNodeUdpFullCone}
                onChange={(e) => setNewNodeUdpFullCone(e.target.checked)}
              />
              支持 UDP Full Cone（仅联机游戏/语音低延迟需要，纯网页或视频节点无需勾选）
            </label>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
              <button type="button" className="btn" onClick={() => setShowNodeModal(false)}>取消</button>
              <button type="submit" className="btn btn-primary">{editingNodeId ? '保存修改' : '确认添加'}</button>
            </div>
          </form>
        </div>
      )}

      {showChangeEmail && (
        <div className="modal-backdrop" onClick={() => setShowChangeEmail(false)}>
          <form className="modal-card" style={{ maxWidth: 420 }} onClick={(e) => e.stopPropagation()} onSubmit={handleChangeEmail}>
            <h3 style={{ marginTop: 0 }}>修改管理员邮箱</h3>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginBottom: 12 }}>
              修改后请使用新邮箱登录后台；忘记密码时将向此邮箱发送 6 位找回验证码。
            </div>
            <div className="field">
              <label>当前密码</label>
              <input type="password" value={emailCurPw} onChange={(e) => setEmailCurPw(e.target.value)} required />
            </div>
            <div className="field">
              <label>新管理员邮箱</label>
              <input
                type="email"
                value={nextEmail}
                onChange={(e) => setNextEmail(e.target.value)}
                placeholder="name@example.com"
                required
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setShowChangeEmail(false)}>取消</button>
              <button type="submit" className="btn btn-primary">确认修改</button>
            </div>
          </form>
        </div>
      )}

      {showChangePw && (
        <div className="modal-backdrop" onClick={() => setShowChangePw(false)}>
          <form className="modal-card" style={{ maxWidth: 420 }} onClick={(e) => e.stopPropagation()} onSubmit={handleChangePassword}>
            <h3 style={{ marginTop: 0 }}>修改管理员密码</h3>
            <div className="field">
              <label>当前密码</label>
              <input type="password" value={curPw} onChange={(e) => setCurPw(e.target.value)} required />
            </div>
            <div className="field">
              <label>新密码（至少 8 位）</label>
              <input type="password" minLength={8} value={nextPw} onChange={(e) => setNextPw(e.target.value)} required />
            </div>
            <div className="field">
              <label>确认新密码</label>
              <input type="password" minLength={8} value={nextPw2} onChange={(e) => setNextPw2(e.target.value)} required />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setShowChangePw(false)}>取消</button>
              <button type="submit" className="btn btn-primary">确认修改</button>
            </div>
          </form>
        </div>
      )}

      <ConfirmModal options={confirmOpts} onClose={() => setConfirmOpts(null)} />

      {installCmdModal && (
        <div className="modal-backdrop" onClick={() => setInstallCmdModal(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h3 style={{ marginTop: 0 }}>节点 {installCmdModal.uid} 一键装机命令</h3>
            <div style={{ fontSize: 12.5, color: 'var(--muted)', marginBottom: 10 }}>
              在目标 Linux VPS 上执行以下脚本即可安装并注册 `swiftbird-node-agent`：
            </div>
            <div className="cmd-box">{installCmdModal.cmd}</div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 14 }}>
              <button
                className="btn btn-primary"
                onClick={() => {
                  void navigator.clipboard.writeText(installCmdModal.cmd);
                  notify('已复制装机命令');
                }}
              >
                <Copy size={13} /> 复制命令
              </button>
              <button className="btn" onClick={() => setInstallCmdModal(null)}>关闭</button>
            </div>
          </div>
        </div>
      )}

      {toast && <div className={`toast ${toast.kind === 'error' ? 'toast-error' : ''}`}>{toast.msg}</div>}
    </div>
  );
}
