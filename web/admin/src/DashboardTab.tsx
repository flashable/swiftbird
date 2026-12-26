import React, { useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowDownRight,
  ArrowUpRight,
  ChevronDown,
  ChevronUp,
  CloudDownload,
  Server,
  SlidersHorizontal,
  Sparkles,
  Tag,
  Ticket as TicketIcon,
} from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type {
  AdminAnalytics,
  AdminDashboardStats,
  AdminNode,
  AnalyticsRecommendation,
  AuditRule,
  NodeAnalyticsItem,
  NodeGroup,
  Plan,
  VpsOffer,
} from '@swiftbird/shared-types';
import { EmptyState } from './EmptyState';
import { PaginationBar, usePagination } from './Pagination';
import { WorldNodeMap } from './WorldNodeMap';
import { nodeStatusMeta, ROUTE_LABELS, type NotifyFn } from './uiHelpers';

interface Props {
  client: SwiftBirdApiClient;
  stats: AdminDashboardStats;
  analytics: AdminAnalytics | null;
  analyticsLoading: boolean;
  rangeDays: 7 | 14 | 30;
  onRangeChange: (days: 7 | 14 | 30) => void;
  nodes: AdminNode[];
  groups: NodeGroup[];
  plans: Plan[];
  auditRules: AuditRule[];
  vpsOffers: VpsOffer[];
  alerts: { text: string; actionLabel: string; onClick: () => void }[];
  showOnboarding: boolean;
  onHideChecklist: () => void;
  onOpenChangePw: () => void;
  onNavigate: (tab: 'nodes' | 'vps_pool' | 'codes' | 'marketing' | 'guide' | 'users') => void;
  onRefreshAll: () => Promise<void>;
  notify: NotifyFn;
  formatBytes: (bytes: number) => string;
  formatCNY: (cents: number) => string;
}

type ViewTab = 'overview' | 'traffic' | 'business';
type RankMode = 'traffic' | 'online' | 'latency';
type TrendMode = 'users' | 'revenue' | 'traffic';

const PLATFORM_LABELS: Record<string, string> = {
  windows: 'Windows',
  macos: 'macOS',
  android: 'Android',
  ios: 'iOS',
  harmony: '鸿蒙 HarmonyOS',
  unknown: '其他',
};

function deltaPct(curr: number, prev: number): { text: string; up: boolean } | null {
  if (prev <= 0) return curr > 0 ? { text: '新增', up: true } : null;
  const pct = Math.round(((curr - prev) / prev) * 100);
  if (pct === 0) return null;
  return { text: `${pct > 0 ? '+' : ''}${pct}%`, up: pct > 0 };
}

export function DashboardTab({
  client,
  stats,
  analytics,
  analyticsLoading,
  rangeDays,
  onRangeChange,
  nodes,
  groups,
  plans,
  auditRules,
  alerts,
  showOnboarding,
  onOpenChangePw,
  onNavigate,
  onRefreshAll,
  notify,
  formatBytes,
  formatCNY,
}: Props) {
  const [view, setView] = useState<ViewTab>('overview');
  const [checklistOpen, setChecklistOpen] = useState(false);
  const [rankMode, setRankMode] = useState<RankMode>('traffic');
  const [trendMode, setTrendMode] = useState<TrendMode>('users');
  const [hoverHour, setHoverHour] = useState<number | null>(null);
  const [hoverDay, setHoverDay] = useState<number | null>(null);
  const [showAllRecs, setShowAllRecs] = useState(false);

  const [nodeModal, setNodeModal] = useState<{
    id: number;
    name: string;
    status: string;
    traffic_multiplier: string;
    health_score: string;
    monthly_cost_yuan: string;
  } | null>(null);

  const [planModal, setPlanModal] = useState<{
    id: number;
    name: string;
    price_yuan: string;
    enabled: boolean;
  } | null>(null);

  const [couponModal, setCouponModal] = useState<{
    code: string;
    name: string;
    discount_type: 'percent' | 'fixed_cents';
    discount_value: string;
    min_order_yuan: string;
    max_uses: string;
    valid_days: string;
  } | null>(null);

  const [savingAction, setSavingAction] = useState(false);

  const groupNameMap = useMemo(() => {
    const m: Record<number, string> = {};
    for (const g of groups) m[g.id] = g.name;
    return m;
  }, [groups]);

  const dashNodePager = usePagination(nodes, 8);
  const analyticsNodes = analytics?.nodes || [];
  const analyticsRegions = analytics?.regions || [];

  const checklistDoneCount = useMemo(() => {
    let n = 0;
    if (!stats.using_default_password) n++;
    if (nodes.length >= 2) n++;
    if (plans.length > 0) n++;
    if (auditRules.some((r) => r.enabled)) n++;
    return n;
  }, [stats.using_default_password, nodes.length, plans.length, auditRules]);

  const rankedNodes = useMemo(() => {
    const list = [...analyticsNodes];
    list.sort((a, b) => {
      if (rankMode === 'traffic') {
        return (b.range_traffic_bytes || b.monthly_traffic_used_bytes) - (a.range_traffic_bytes || a.monthly_traffic_used_bytes);
      }
      if (rankMode === 'online') {
        return b.online_users !== a.online_users ? b.online_users - a.online_users : b.load_percent - a.load_percent;
      }
      return (a.latency_ms > 0 ? a.latency_ms : 99999) - (b.latency_ms > 0 ? b.latency_ms : 99999);
    });
    return list.slice(0, 6);
  }, [analyticsNodes, rankMode]);

  const allRecs = analytics?.recommendations || [];
  const visibleRecs = showAllRecs ? allRecs : allRecs.slice(0, 3);

  function openNodeQuickEdit(n: NodeAnalyticsItem | AdminNode, overrides?: Record<string, unknown>) {
    setNodeModal({
      id: n.id,
      name: n.name,
      status: String(overrides?.status ?? n.status ?? 'online'),
      traffic_multiplier: String(overrides?.traffic_multiplier ?? n.traffic_multiplier ?? 1),
      health_score: String(overrides?.health_score ?? n.health_score ?? 95),
      monthly_cost_yuan: String(
        overrides?.monthly_cost_cents !== undefined
          ? Number(overrides.monthly_cost_cents) / 100
          : Math.round((n.monthly_cost_cents || 0) / 100),
      ),
    });
  }

  function handleRecommendationClick(rec: AnalyticsRecommendation) {
    if (rec.action_type === 'open_vps_pool') return onNavigate('vps_pool');
    if (rec.action_type === 'open_nodes') return onNavigate('nodes');
    if (rec.action_type === 'open_plans') return onNavigate('codes');

    if (rec.action_type === 'update_node' && rec.target_id) {
      const target = analyticsNodes.find((n) => n.id === rec.target_id) || nodes.find((n) => n.id === rec.target_id);
      if (target) openNodeQuickEdit(target, rec.payload);
      else onNavigate('nodes');
      return;
    }
    if (rec.action_type === 'update_plan' && rec.target_id) {
      const target = plans.find((p) => p.id === rec.target_id);
      if (target) {
        const nextCents = rec.payload?.price_cents !== undefined ? Number(rec.payload.price_cents) : target.price_cents;
        setPlanModal({
          id: target.id,
          name: target.name,
          price_yuan: (nextCents / 100).toFixed(2),
          enabled: rec.payload?.enabled !== undefined ? Boolean(rec.payload.enabled) : target.enabled,
        });
      } else {
        onNavigate('codes');
      }
      return;
    }
    if (rec.action_type === 'create_coupon') {
      const p = rec.payload || {};
      setCouponModal({
        code: String(p.code || 'PROMO10').toUpperCase(),
        name: String(p.name || '运营活动优惠券'),
        discount_type: p.discount_type === 'fixed_cents' ? 'fixed_cents' : 'percent',
        discount_value: String(p.discount_value ?? 10),
        min_order_yuan: String(Math.round(Number(p.min_order_cents ?? 0) / 100)),
        max_uses: String(p.max_uses ?? 100),
        valid_days: String(p.valid_days ?? 14),
      });
    }
  }

  async function submitNodeQuickEdit(e: React.FormEvent) {
    e.preventDefault();
    if (!nodeModal) return;
    setSavingAction(true);
    try {
      await client.updateNode(nodeModal.id, {
        status: nodeModal.status,
        traffic_multiplier: Math.max(0.1, Number(nodeModal.traffic_multiplier || '1')),
        health_score: Math.max(0, Math.min(100, Math.round(Number(nodeModal.health_score || '90')))),
        monthly_cost_cents: Math.max(0, Math.round(Number(nodeModal.monthly_cost_yuan || '0') * 100)),
      });
      notify(`节点「${nodeModal.name}」已更新`);
      setNodeModal(null);
      await onRefreshAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新节点失败', 'error');
    } finally {
      setSavingAction(false);
    }
  }

  async function submitPlanQuickEdit(e: React.FormEvent) {
    e.preventDefault();
    if (!planModal) return;
    setSavingAction(true);
    try {
      const priceCents = Math.max(100, Math.round(Number(planModal.price_yuan || '0') * 100));
      await client.updatePlan(planModal.id, { price_cents: priceCents, enabled: planModal.enabled });
      notify(`套餐「${planModal.name}」已调价为 ¥${(priceCents / 100).toFixed(2)}`);
      setPlanModal(null);
      await onRefreshAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '更新套餐失败', 'error');
    } finally {
      setSavingAction(false);
    }
  }

  async function submitCouponQuickCreate(e: React.FormEvent) {
    e.preventDefault();
    if (!couponModal) return;
    setSavingAction(true);
    try {
      const val = Math.round(Number(couponModal.discount_value || '0'));
      if (couponModal.discount_type === 'percent' && (val < 1 || val > 90)) {
        notify('折扣比例需在 1–90 之间', 'error');
        setSavingAction(false);
        return;
      }
      await client.createAdminCoupon({
        code: couponModal.code.trim().toUpperCase(),
        name: couponModal.name.trim(),
        discount_type: couponModal.discount_type,
        discount_value: val,
        min_order_cents: Math.max(0, Math.round(Number(couponModal.min_order_yuan || '0') * 100)),
        max_uses: Math.max(1, Math.round(Number(couponModal.max_uses || '100'))),
        valid_days: Math.max(1, Math.round(Number(couponModal.valid_days || '14'))),
      });
      notify(`优惠券「${couponModal.code.trim().toUpperCase()}」已创建`);
      setCouponModal(null);
      await onRefreshAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '创建优惠券失败', 'error');
    } finally {
      setSavingAction(false);
    }
  }

  const netProfitCents = (stats.total_revenue_cents || 0) - (stats.monthly_node_cost_cents || 0);
  const userDelta = analytics ? deltaPct(analytics.users.new_in_range, analytics.users.prev_new_in_range) : null;
  const revDelta = analytics
    ? deltaPct(analytics.commerce.range_revenue_cents, analytics.commerce.prev_range_revenue_cents)
    : null;

  const hours = analytics?.hourly_profile.hours || [];
  const hasTrafficSamples = Boolean(analytics?.hourly_profile.has_traffic_samples);
  const useBytesAxis = (analytics?.hourly_profile.total_range_bytes || 0) > 0;
  const maxHourVal = useMemo(
    () => Math.max(1, ...hours.map((h) => (useBytesAxis ? h.total_bytes : h.connections || h.peak_online))),
    [hours, useBytesAxis],
  );

  const trend = analytics?.users.daily_trend || [];
  const maxTrendVal = useMemo(
    () =>
      Math.max(
        1,
        ...trend.map((d) =>
          trendMode === 'users' ? d.new_users : trendMode === 'revenue' ? d.revenue_cents : d.traffic_bytes,
        ),
      ),
    [trend, trendMode],
  );

  const totalDevices = useMemo(
    () => (analytics?.users.platforms || []).reduce((acc, p) => acc + p.count, 0),
    [analytics],
  );

  const showNoticeRow = alerts.length > 0 || (showOnboarding && checklistDoneCount < 4);

  return (
    <div className="list-scroll dashboard-scroll">
      {/* Compact single-line notice + collapsible checklist trigger */}
      {showNoticeRow && (
        <div className="dash-notice-wrap">
          <div className="dash-notice-bar">
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', minWidth: 0 }}>
              <AlertTriangle size={14} color="#fcd34d" />
              {alerts.slice(0, 3).map((a, i) => (
                <button key={i} type="button" className="dash-notice-pill" onClick={a.onClick}>
                  {a.text} · <span>{a.actionLabel}</span>
                </button>
              ))}
              {alerts.length === 0 && (
                <span style={{ fontSize: 12.5, color: 'var(--muted)' }}>还有上线检查项待完成</span>
              )}
            </div>
            {showOnboarding && checklistDoneCount < 4 && (
              <button
                type="button"
                className="btn btn-sm"
                style={{ padding: '3px 9px', fontSize: 11.5 }}
                onClick={() => setChecklistOpen((v) => !v)}
              >
                新手清单 {checklistDoneCount}/4 {checklistOpen ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
              </button>
            )}
          </div>

          {checklistOpen && (
            <div className="checklist-grid" style={{ marginTop: 8 }}>
              <button type="button" className="checklist-item" onClick={onOpenChangePw}>
                <span>1. 修改默认密码</span>
                <span className={`badge ${stats.using_default_password ? 'badge-warn' : 'badge-ok'}`}>
                  {stats.using_default_password ? '待完成' : '已完成'}
                </span>
              </button>
              <button type="button" className="checklist-item" onClick={() => onNavigate('vps_pool')}>
                <span>2. 接入至少 2 台节点</span>
                <span className={`badge ${nodes.length >= 2 ? 'badge-ok' : 'badge-warn'}`}>{nodes.length} 台</span>
              </button>
              <button type="button" className="checklist-item" onClick={() => onNavigate('codes')}>
                <span>3. 配置套餐定价</span>
                <span className={`badge ${plans.length > 0 ? 'badge-ok' : 'badge-warn'}`}>{plans.length} 档</span>
              </button>
              <button type="button" className="checklist-item" onClick={() => onNavigate('nodes')}>
                <span>4. 核对防封规则</span>
                <span className={`badge ${auditRules.some((r) => r.enabled) ? 'badge-ok' : 'badge-warn'}`}>
                  {auditRules.filter((r) => r.enabled).length} 条
                </span>
              </button>
            </div>
          )}
        </div>
      )}

      {/* 4 clean KPI cards */}
      <div className="kpi-grid kpi-grid-4">
        <div className="card kpi-clean">
          <div className="kpi-label">用户总数</div>
          <div className="kpi-value-row">
            <span className="kpi-value">{stats.total_users}</span>
            {userDelta && (
              <span className={`delta-tag ${userDelta.up ? 'up' : 'down'}`}>
                {userDelta.up ? <ArrowUpRight size={11} /> : <ArrowDownRight size={11} />}
                近 {rangeDays} 天 +{analytics?.users.new_in_range ?? 0}
              </span>
            )}
          </div>
          <div className="kpi-sub">
            有效 {stats.active_subscriptions} · 绑定邮箱 {analytics?.users.email_bound ?? 0}
          </div>
        </div>

        <div className="card kpi-clean">
          <div className="kpi-label">当前在线设备</div>
          <div className="kpi-value-row">
            <span className="kpi-value" style={{ color: 'var(--accent)' }}>{stats.online_devices}</span>
            <span style={{ fontSize: 12, color: 'var(--muted)' }}>
              转化 {analytics?.users.conversion_rate_pct ?? 0}%
            </span>
          </div>
          <div className="kpi-sub">
            付费 {stats.paid_subscriptions ?? 0} · 试用 {stats.trial_subscriptions ?? 0} · 到期 {analytics?.users.expired ?? 0}
          </div>
        </div>

        <div className="card kpi-clean">
          <div className="kpi-label">在线节点</div>
          <div className="kpi-value-row">
            <span className="kpi-value" style={{ color: 'var(--ok)' }}>
              {stats.online_nodes} / {stats.total_nodes}
            </span>
            <span style={{ fontSize: 12, color: 'var(--muted)' }}>{analyticsRegions.length} 个地区</span>
          </div>
          <div className="kpi-sub">
            流量告警 {stats.nodes_near_cap || 0} 台 · 月成本 {formatCNY(stats.monthly_node_cost_cents || 0)}
          </div>
        </div>

        <div className="card kpi-clean">
          <div className="kpi-label">近 {rangeDays} 天营收</div>
          <div className="kpi-value-row">
            <span className="kpi-value">{formatCNY(analytics?.commerce.range_revenue_cents ?? 0)}</span>
            {revDelta && (
              <span className={`delta-tag ${revDelta.up ? 'up' : 'down'}`}>
                {revDelta.text}
              </span>
            )}
          </div>
          <div className="kpi-sub">
            {analytics?.commerce.range_orders ?? 0} 单 · 净毛利{' '}
            <span style={{ color: netProfitCents >= 0 ? 'var(--ok)' : 'var(--warn)' }}>
              {formatCNY(netProfitCents)}
            </span>
          </div>
        </div>
      </div>

      {/* View switcher + time range */}
      <div className="dash-seg-bar">
        <div className="dash-seg-tabs">
          <button
            type="button"
            className={`dash-seg-btn ${view === 'overview' ? 'active' : ''}`}
            onClick={() => setView('overview')}
          >
            节点地图
          </button>
          <button
            type="button"
            className={`dash-seg-btn ${view === 'traffic' ? 'active' : ''}`}
            onClick={() => setView('traffic')}
          >
            流量与趋势
          </button>
          <button
            type="button"
            className={`dash-seg-btn ${view === 'business' ? 'active' : ''}`}
            onClick={() => setView('business')}
          >
            用户与商业
          </button>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          {analyticsLoading && <span style={{ fontSize: 11.5, color: 'var(--muted)' }}>更新中...</span>}
          {([7, 14, 30] as const).map((d) => (
            <button
              key={d}
              type="button"
              className={`chip ${rangeDays === d ? 'active' : ''}`}
              style={{ padding: '4px 11px', fontSize: 12 }}
              onClick={() => onRangeChange(d)}
            >
              近 {d} 天
            </button>
          ))}
        </div>
      </div>

      {/* VIEW 1: Map + Ranking + Top Recommendations */}
      {view === 'overview' && (
        <>
          <div className="analytics-grid-map">
            <WorldNodeMap
              regions={analyticsRegions}
              nodes={analyticsNodes}
              userLocations={analytics?.user_locations || []}
              onQuickEditNode={(n) => openNodeQuickEdit(n)}
              formatBytes={formatBytes}
            />

            <div className="card analytics-rank-card">
              <div className="card-header" style={{ marginBottom: 12 }}>
                <h3 style={{ margin: 0, fontSize: 14.5 }}>节点排行</h3>
                <div className="chip-bar" style={{ marginBottom: 0, gap: 4 }}>
                  {([
                    ['traffic', '流量'],
                    ['online', '在线'],
                    ['latency', '延迟'],
                  ] as const).map(([k, label]) => (
                    <button
                      key={k}
                      type="button"
                      className={`chip ${rankMode === k ? 'active' : ''}`}
                      style={{ padding: '2px 9px', fontSize: 11.5 }}
                      onClick={() => setRankMode(k)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="rank-list">
                {rankedNodes.length === 0 ? (
                  <EmptyState
                    variant="servers"
                    compact
                    title="暂无节点数据"
                    description="添加并上线节点后，这里会自动展示流量与延迟排行。"
                    action={
                      <button type="button" className="btn btn-sm btn-primary" onClick={() => onNavigate('vps_pool')}>
                        去货源池选机
                      </button>
                    }
                  />
                ) : (
                  rankedNodes.map((n, idx) => {
                    const trafficVal = n.range_traffic_bytes || n.monthly_traffic_used_bytes;
                    const maxVal =
                      rankMode === 'traffic'
                        ? Math.max(1, ...rankedNodes.map((x) => x.range_traffic_bytes || x.monthly_traffic_used_bytes))
                        : rankMode === 'online'
                          ? Math.max(1, ...rankedNodes.map((x) => x.online_users || x.load_percent))
                          : Math.max(1, ...rankedNodes.map((x) => x.latency_ms));
                    const rawVal =
                      rankMode === 'traffic'
                        ? trafficVal
                        : rankMode === 'online'
                          ? n.online_users || n.load_percent
                          : n.latency_ms;
                    const pct = rawVal > 0 ? Math.max(5, Math.min(100, Math.round((rawVal / maxVal) * 100))) : 0;
                    const displayVal =
                      rankMode === 'traffic'
                        ? formatBytes(trafficVal)
                        : rankMode === 'online'
                          ? `${n.online_users} 人 · ${n.load_percent}%`
                          : n.latency_ms
                            ? `${n.latency_ms} ms`
                            : '未探测';
                    return (
                      <div key={n.id} className="rank-row">
                        <span className="rank-idx">{idx + 1}</span>
                        <div style={{ flex: 1, minWidth: 0 }}>
                          <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8, fontSize: 12.5 }}>
                            <span style={{ fontWeight: 500, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                              {n.name}
                            </span>
                            <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)', flexShrink: 0 }}>
                              {displayVal}
                            </span>
                          </div>
                          <div className="progress-track" style={{ maxWidth: 'none', height: 4 }}>
                            <div
                              className="progress-bar"
                              style={{
                                width: `${pct}%`,
                                background: n.traffic_usage_pct >= 80 ? 'var(--danger)' : 'var(--accent)',
                              }}
                            />
                          </div>
                        </div>
                        <button
                          type="button"
                          className="btn btn-sm"
                          style={{ padding: '2px 6px' }}
                          title="调整节点"
                          onClick={() => openNodeQuickEdit(n)}
                        >
                          <SlidersHorizontal size={11} />
                        </button>
                      </div>
                    );
                  })
                )}
              </div>

              <div style={{ marginTop: 'auto', paddingTop: 12, display: 'flex', justifyContent: 'flex-end' }}>
                <button type="button" className="btn btn-sm" onClick={() => onNavigate('nodes')}>
                  全部节点 →
                </button>
              </div>
            </div>
          </div>

          {/* Concise Actionable Recommendations */}
          {allRecs.length > 0 && (
            <div className="card" style={{ padding: '14px 16px' }}>
              <div className="card-header" style={{ marginBottom: 10 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <Sparkles size={14} color="var(--accent)" />
                  <h3 style={{ margin: 0, fontSize: 14.5 }}>调优建议</h3>
                </div>
                {allRecs.length > 3 && (
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => setShowAllRecs((v) => !v)}
                  >
                    {showAllRecs ? '收起' : `查看全部 ${allRecs.length} 条`}
                  </button>
                )}
              </div>

              <div className="rec-grid-clean">
                {visibleRecs.map((rec) => {
                  const sevCls =
                    rec.severity === 'critical'
                      ? 'badge-danger'
                      : rec.severity === 'warning'
                        ? 'badge-warn'
                        : 'badge-info';
                  const icon =
                    rec.category === 'node' ? (
                      <Server size={12} />
                    ) : rec.category === 'pricing' ? (
                      <Tag size={12} />
                    ) : rec.category === 'coupon' ? (
                      <TicketIcon size={12} />
                    ) : (
                      <CloudDownload size={12} />
                    );
                  return (
                    <div key={rec.id} className="rec-row-card">
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 4 }}>
                          <span className={`badge ${sevCls}`} style={{ gap: 3, fontSize: 10.5 }}>
                            {icon}
                            {rec.metric_badge}
                          </span>
                          <strong style={{ fontSize: 13 }}>{rec.title}</strong>
                        </div>
                        <div style={{ fontSize: 12, color: 'var(--muted)', lineHeight: 1.45 }}>{rec.reason}</div>
                      </div>
                      <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        onClick={() => handleRecommendationClick(rec)}
                      >
                        {rec.action_label}
                      </button>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </>
      )}

      {/* VIEW 2: Traffic Peak/Off-Peak + Daily Trend + Node Table */}
      {view === 'traffic' && (
        <>
          <div className="analytics-grid-2">
            <div className="card">
              <div className="card-header" style={{ marginBottom: 10 }}>
                <h3 style={{ margin: 0, fontSize: 14.5 }}>24 小时流量高峰 / 低峰</h3>
                {hasTrafficSamples && analytics && (
                  <div style={{ display: 'flex', gap: 6 }}>
                    <span className="badge badge-warn">高峰 {analytics.hourly_profile.peak_window_label || '-'}</span>
                    <span className="badge badge-info">低谷 {analytics.hourly_profile.off_peak_label || '-'}</span>
                  </div>
                )}
              </div>

              {!hasTrafficSamples ? (
                <div className="chart-empty">
                  <EmptyState
                    variant="chart"
                    compact
                    title="暂无小时级流量上报"
                    description="节点 Agent 回传心跳、流量或客户端建连后，将自动绘制 24 小时峰谷曲线。"
                  />
                </div>
              ) : (
                <div className="chart-box">
                  <svg viewBox="0 0 600 190" className="chart-svg">
                    {[0.25, 0.5, 0.75, 1].map((g) => (
                      <line
                        key={g}
                        x1={10}
                        y1={156 - g * 130}
                        x2={590}
                        y2={156 - g * 130}
                        stroke="rgba(139,157,184,0.1)"
                        strokeDasharray="3 4"
                      />
                    ))}
                    {hours.map((h) => {
                      const val = useBytesAxis ? h.total_bytes : h.connections || h.peak_online;
                      const bh = val > 0 ? Math.max(4, (val / maxHourVal) * 130) : 2;
                      const x = 14 + h.hour * 24;
                      const fill = h.is_peak ? '#f59e0b' : h.is_off_peak ? '#3b82f6' : 'rgba(0, 209, 255, 0.55)';
                      return (
                        <g
                          key={h.hour}
                          onMouseEnter={() => setHoverHour(h.hour)}
                          onMouseLeave={() => setHoverHour(null)}
                          style={{ cursor: 'pointer' }}
                        >
                          <rect
                            x={x}
                            y={156 - bh}
                            width={16}
                            height={bh}
                            rx={3}
                            fill={fill}
                            opacity={hoverHour === null || hoverHour === h.hour ? 1 : 0.4}
                          />
                          {h.hour % 3 === 0 && (
                            <text x={x + 8} y={176} textAnchor="middle" fontSize={10} fill="#8b9db8">
                              {String(h.hour).padStart(2, '0')}时
                            </text>
                          )}
                        </g>
                      );
                    })}
                  </svg>
                  <div className="chart-foot">
                    {hoverHour !== null && hours[hoverHour]
                      ? `${hours[hoverHour].label} · 流量 ${formatBytes(hours[hoverHour].total_bytes)} · 连接 ${hours[hoverHour].connections} 次 · 峰值在线 ${hours[hoverHour].peak_online}`
                      : `区间总流量 ${formatBytes(analytics?.hourly_profile.total_range_bytes || 0)}（橙=高峰 / 蓝=低谷）`}
                  </div>
                </div>
              )}
            </div>

            <div className="card">
              <div className="card-header" style={{ marginBottom: 10 }}>
                <h3 style={{ margin: 0, fontSize: 14.5 }}>每日趋势</h3>
                <div className="chip-bar" style={{ marginBottom: 0, gap: 4 }}>
                  {([
                    ['users', '用户'],
                    ['revenue', '营收'],
                    ['traffic', '流量'],
                  ] as const).map(([k, label]) => (
                    <button
                      key={k}
                      type="button"
                      className={`chip ${trendMode === k ? 'active' : ''}`}
                      style={{ padding: '2px 9px', fontSize: 11.5 }}
                      onClick={() => setTrendMode(k)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="chart-box">
                <svg viewBox="0 0 600 190" className="chart-svg">
                  {[0.25, 0.5, 0.75, 1].map((g) => (
                    <line
                      key={g}
                      x1={10}
                      y1={156 - g * 130}
                      x2={590}
                      y2={156 - g * 130}
                      stroke="rgba(139,157,184,0.1)"
                      strokeDasharray="3 4"
                    />
                  ))}
                  {trend.length > 0 &&
                    (() => {
                      const step = trend.length > 1 ? 540 / (trend.length - 1) : 0;
                      const pts = trend.map((d, i) => {
                        const val =
                          trendMode === 'users' ? d.new_users : trendMode === 'revenue' ? d.revenue_cents : d.traffic_bytes;
                        return { x: 30 + i * step, y: 156 - (val / maxTrendVal) * 124, d };
                      });
                      const lineD = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
                      const areaD = `${lineD} L${pts[pts.length - 1].x.toFixed(1)},156 L${pts[0].x.toFixed(1)},156 Z`;
                      const color = trendMode === 'revenue' ? '#22c55e' : trendMode === 'traffic' ? '#a78bfa' : '#00d1ff';
                      const labelStep = trend.length <= 7 ? 1 : trend.length <= 14 ? 2 : 5;
                      return (
                        <>
                          <path d={areaD} fill={color} fillOpacity={0.13} />
                          <path d={lineD} fill="none" stroke={color} strokeWidth={2.2} strokeLinejoin="round" />
                          {pts.map((p, i) => (
                            <g
                              key={p.d.date}
                              onMouseEnter={() => setHoverDay(i)}
                              onMouseLeave={() => setHoverDay(null)}
                              style={{ cursor: 'pointer' }}
                            >
                              <circle cx={p.x} cy={p.y} r={hoverDay === i ? 5 : 3} fill={color} stroke="#080d17" strokeWidth={1.4} />
                              {(i % labelStep === 0 || i === pts.length - 1) && (
                                <text x={p.x} y={176} textAnchor="middle" fontSize={10} fill="#8b9db8">
                                  {p.d.date}
                                </text>
                              )}
                            </g>
                          ))}
                        </>
                      );
                    })()}
                </svg>
                <div className="chart-foot">
                  {hoverDay !== null && trend[hoverDay]
                    ? `${trend[hoverDay].date} · 新增 ${trend[hoverDay].new_users} · 成交 ${trend[hoverDay].paid_orders} 单 · 营收 ${formatCNY(trend[hoverDay].revenue_cents)} · 流量 ${formatBytes(trend[hoverDay].traffic_bytes)}`
                    : `近 ${rangeDays} 天日级趋势（悬停查看当日明细）`}
                </div>
              </div>
            </div>
          </div>

          <div className="card">
            <div className="card-header">
              <h3 style={{ margin: 0, fontSize: 14.5 }}>节点健康与流量水位</h3>
              <button className="btn btn-sm" onClick={() => onNavigate('nodes')}>管理全部节点 →</button>
            </div>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>节点</th>
                    <th>延迟</th>
                    <th>月流量水位</th>
                    <th>倍率 / 月费</th>
                    <th>状态</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {dashNodePager.pagedItems.map((n) => {
                    const cap = n.monthly_traffic_cap_bytes || 0;
                    const used = n.monthly_traffic_used_bytes || 0;
                    const pct = cap > 0 ? Math.min(100, Math.round((used * 100) / cap)) : 0;
                    const st = nodeStatusMeta(n.status);
                    return (
                      <tr key={n.id}>
                        <td>
                          <strong>{n.name}</strong>
                          <div style={{ fontSize: 11.5, color: 'var(--muted)' }}>
                            {groupNameMap[n.group_id] || '-'} · {n.provider || '-'} · {ROUTE_LABELS[n.route_type || 'standard'] || n.route_type}
                          </div>
                        </td>
                        <td className="mono">{n.latency_ms ? `${n.latency_ms} ms` : '-'}</td>
                        <td>
                          <div style={{ fontSize: 12 }}>
                            {formatBytes(used)} / {cap > 0 ? formatBytes(cap) : '不限'} ({pct}%)
                          </div>
                          <div className="progress-track">
                            <div
                              className="progress-bar"
                              style={{
                                width: `${pct}%`,
                                background: pct >= 90 ? 'var(--danger)' : pct >= 70 ? 'var(--warn)' : 'var(--ok)',
                              }}
                            />
                          </div>
                        </td>
                        <td className="mono">{n.traffic_multiplier || 1}x · {formatCNY(n.monthly_cost_cents || 0)}</td>
                        <td><span className={`badge ${st.cls}`}>{st.label}</span></td>
                        <td>
                          <button className="btn btn-sm" onClick={() => openNodeQuickEdit(n)}>
                            <SlidersHorizontal size={12} /> 调整
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <PaginationBar
              page={dashNodePager.page}
              totalPages={dashNodePager.totalPages}
              pageSize={dashNodePager.pageSize}
              total={dashNodePager.total}
              startIdx={dashNodePager.startIdx}
              endIdx={dashNodePager.endIdx}
              onPageChange={dashNodePager.setPage}
              onPageSizeChange={dashNodePager.setPageSize}
            />
          </div>
        </>
      )}

      {/* VIEW 3: Users + Commerce */}
      {view === 'business' && (
        <>
          <div className="analytics-grid-2">
            <div className="card">
              <div className="card-header">
                <h3 style={{ margin: 0, fontSize: 14.5 }}>用户转化漏斗</h3>
                <button className="btn btn-sm" onClick={() => onNavigate('users')}>用户列表 →</button>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                {(analytics?.users.funnel || []).map((step, i) => {
                  const colors = ['#00d1ff', '#38bdf8', '#f59e0b', '#22c55e'];
                  return (
                    <div key={step.key}>
                      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, marginBottom: 5 }}>
                        <span>{step.label}</span>
                        <span className="mono">{step.count} ({step.rate}%)</span>
                      </div>
                      <div className="progress-track" style={{ maxWidth: 'none', height: 7 }}>
                        <div
                          className="progress-bar"
                          style={{ width: `${Math.max(step.count > 0 ? 4 : 0, step.rate)}%`, background: colors[i] || 'var(--accent)' }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            <div className="card">
              <div className="card-header">
                <h3 style={{ margin: 0, fontSize: 14.5 }}>终端平台分布</h3>
                <span style={{ fontSize: 12, color: 'var(--muted)' }}>共 {totalDevices} 台</span>
              </div>
              {(analytics?.users.platforms || []).length === 0 ? (
                <EmptyState
                  variant="radar"
                  compact
                  title="暂无已登记终端"
                  description="用户在 Android、iOS、Windows、macOS 或鸿蒙客户端登录后会自动统计。"
                />
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                  {(analytics?.users.platforms || []).map((p) => {
                    const pct = totalDevices > 0 ? Math.round((p.count * 100) / totalDevices) : 0;
                    return (
                      <div key={p.platform}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, marginBottom: 5 }}>
                          <span>{PLATFORM_LABELS[p.platform] || p.platform}</span>
                          <span className="mono">{p.count} 台 ({pct}%)</span>
                        </div>
                        <div className="progress-track" style={{ maxWidth: 'none', height: 7 }}>
                          <div className="progress-bar" style={{ width: `${Math.max(4, pct)}%`, background: '#38bdf8' }} />
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          <div className="analytics-grid-2">
            <div className="card">
              <div className="card-header">
                <h3 style={{ margin: 0, fontSize: 14.5 }}>套餐销量与定价</h3>
                <button className="btn btn-sm" onClick={() => onNavigate('codes')}>管理套餐 →</button>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {(analytics?.commerce.plans || []).map((p) => (
                  <div key={p.id} className="mini-stat-row">
                    <div>
                      <strong style={{ fontSize: 13 }}>{p.name}</strong>{' '}
                      <span style={{ fontSize: 12, color: 'var(--muted)' }}>{formatCNY(p.price_cents)}</span>
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                      <span className="mono" style={{ fontSize: 12, color: 'var(--muted)' }}>
                        {p.order_count} 单 · {formatCNY(p.revenue_cents)}
                      </span>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() =>
                          setPlanModal({
                            id: p.id,
                            name: p.name,
                            price_yuan: (p.price_cents / 100).toFixed(2),
                            enabled: p.enabled,
                          })
                        }
                      >
                        调价
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="card">
              <div className="card-header">
                <h3 style={{ margin: 0, fontSize: 14.5 }}>优惠券使用</h3>
                <button
                  type="button"
                  className="btn btn-sm btn-primary"
                  onClick={() =>
                    setCouponModal({
                      code: 'SAVE15',
                      name: '限时 85 折优惠券',
                      discount_type: 'percent',
                      discount_value: '15',
                      min_order_yuan: '0',
                      max_uses: '100',
                      valid_days: '14',
                    })
                  }
                >
                  + 创建优惠券
                </button>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {(analytics?.commerce.coupons || []).length === 0 ? (
                  <EmptyState
                    variant="orders"
                    compact
                    title="暂无优惠券"
                    description="点击右上角「+ 创建优惠券」发放首单券或回归券。"
                  />
                ) : (
                  (analytics?.commerce.coupons || []).slice(0, 6).map((cp) => (
                    <div key={cp.id} className="mini-stat-row">
                      <div>
                        <strong className="mono" style={{ fontSize: 12.5 }}>{cp.code}</strong>{' '}
                        <span style={{ fontSize: 12, color: 'var(--muted)' }}>{cp.name}</span>
                      </div>
                      <span className="mono" style={{ fontSize: 12, color: 'var(--muted)' }}>
                        已用 {cp.used_count}/{cp.max_uses} · 带动 {formatCNY(cp.revenue_cents)}
                      </span>
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>
        </>
      )}

      {/* Quick Edit Node Modal */}
      {nodeModal && (
        <div className="modal-backdrop" onClick={() => setNodeModal(null)}>
          <form className="modal-card" onClick={(e) => e.stopPropagation()} onSubmit={submitNodeQuickEdit}>
            <h3 style={{ margin: '0 0 12px' }}>调整节点：{nodeModal.name}</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>运行状态</label>
                <select value={nodeModal.status} onChange={(e) => setNodeModal({ ...nodeModal, status: e.target.value })}>
                  <option value="online">在线（正常）</option>
                  <option value="degraded">流量预警降权</option>
                  <option value="maintenance">维护中（暂停分配）</option>
                  <option value="offline">已离线</option>
                </select>
              </div>
              <div className="field">
                <label>流量倍率（&gt;1 分流，&lt;1 引流）</label>
                <input
                  type="number"
                  step="0.1"
                  min="0.1"
                  max="5"
                  value={nodeModal.traffic_multiplier}
                  onChange={(e) => setNodeModal({ ...nodeModal, traffic_multiplier: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>健康分（0–100）</label>
                <input
                  type="number"
                  min="0"
                  max="100"
                  value={nodeModal.health_score}
                  onChange={(e) => setNodeModal({ ...nodeModal, health_score: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>月度成本（元）</label>
                <input
                  type="number"
                  min="0"
                  step="1"
                  value={nodeModal.monthly_cost_yuan}
                  onChange={(e) => setNodeModal({ ...nodeModal, monthly_cost_yuan: e.target.value })}
                />
              </div>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 10 }}>
              <button type="button" className="btn" onClick={() => setNodeModal(null)}>取消</button>
              <button type="submit" className="btn btn-primary" disabled={savingAction}>
                {savingAction ? '保存中...' : '确认保存'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Quick Edit Plan Modal */}
      {planModal && (
        <div className="modal-backdrop" onClick={() => setPlanModal(null)}>
          <form className="modal-card" onClick={(e) => e.stopPropagation()} onSubmit={submitPlanQuickEdit}>
            <h3 style={{ margin: '0 0 12px' }}>调整套餐定价：{planModal.name}</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>新售价（元 / CNY）</label>
                <input
                  type="number"
                  step="0.01"
                  min="1"
                  value={planModal.price_yuan}
                  onChange={(e) => setPlanModal({ ...planModal, price_yuan: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>上架状态</label>
                <select value={planModal.enabled ? '1' : '0'} onChange={(e) => setPlanModal({ ...planModal, enabled: e.target.value === '1' })}>
                  <option value="1">在售</option>
                  <option value="0">下架</option>
                </select>
              </div>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 10 }}>
              <button type="button" className="btn" onClick={() => setPlanModal(null)}>取消</button>
              <button type="submit" className="btn btn-primary" disabled={savingAction}>
                {savingAction ? '保存中...' : '确认调价'}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Quick Create Coupon Modal */}
      {couponModal && (
        <div className="modal-backdrop" onClick={() => setCouponModal(null)}>
          <form className="modal-card" onClick={(e) => e.stopPropagation()} onSubmit={submitCouponQuickCreate}>
            <h3 style={{ margin: '0 0 12px' }}>创建优惠券</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>优惠码</label>
                <input
                  value={couponModal.code}
                  onChange={(e) => setCouponModal({ ...couponModal, code: e.target.value.toUpperCase() })}
                  required
                />
              </div>
              <div className="field">
                <label>活动名称</label>
                <input
                  value={couponModal.name}
                  onChange={(e) => setCouponModal({ ...couponModal, name: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>折扣类型</label>
                <select
                  value={couponModal.discount_type}
                  onChange={(e) =>
                    setCouponModal({ ...couponModal, discount_type: e.target.value === 'fixed_cents' ? 'fixed_cents' : 'percent' })
                  }
                >
                  <option value="percent">百分比减免（20 = 8折）</option>
                  <option value="fixed_cents">固定立减（分）</option>
                </select>
              </div>
              <div className="field">
                <label>{couponModal.discount_type === 'percent' ? '减免比例（1–90%）' : '立减金额（分）'}</label>
                <input
                  type="number"
                  min="1"
                  max={couponModal.discount_type === 'percent' ? 90 : undefined}
                  value={couponModal.discount_value}
                  onChange={(e) => setCouponModal({ ...couponModal, discount_value: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>最低消费（元）</label>
                <input
                  type="number"
                  min="0"
                  value={couponModal.min_order_yuan}
                  onChange={(e) => setCouponModal({ ...couponModal, min_order_yuan: e.target.value })}
                />
              </div>
              <div className="field">
                <label>发放限量（张）</label>
                <input
                  type="number"
                  min="1"
                  value={couponModal.max_uses}
                  onChange={(e) => setCouponModal({ ...couponModal, max_uses: e.target.value })}
                  required
                />
              </div>
              <div className="field">
                <label>有效天数</label>
                <input
                  type="number"
                  min="1"
                  value={couponModal.valid_days}
                  onChange={(e) => setCouponModal({ ...couponModal, valid_days: e.target.value })}
                  required
                />
              </div>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 10 }}>
              <button type="button" className="btn" onClick={() => setCouponModal(null)}>取消</button>
              <button type="submit" className="btn btn-primary" disabled={savingAction}>
                {savingAction ? '创建中...' : '确认创建'}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
