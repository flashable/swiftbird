import React, { useState } from 'react';
import { CheckCircle2, Copy, ExternalLink, HelpCircle, Pencil, Plus, Radar, Search, Server, Trash2 } from 'lucide-react';
import type { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { NodeGroup, PollSummary, VpsOffer } from '@swiftbird/shared-types';
import { EmptyState } from './EmptyState';
import { PaginationBar, usePagination } from './Pagination';
import type { ConfirmOptions, NotifyFn } from './uiHelpers';
import { getVpsSetupGuide } from './vpsSetupGuides';

function formatCNY(cents: number, billingCycle?: string): string {
  if (!cents) {
    if (billingCycle === 'credit') return '¥0 (代金券)';
    return '¥0 (免费层)';
  }
  const suffix = billingCycle === 'yearly' ? ' / 月(年付折)' : ' / 月';
  return `¥${(cents / 100).toFixed(0)}${suffix}`;
}

function formatTB(bytes: number): string {
  if (!bytes) return '不限';
  const tb = bytes / (1024 * 1024 * 1024 * 1024);
  if (tb >= 1) return `${tb.toFixed(tb >= 10 ? 0 : 1)} TB`;
  return `${Math.round(bytes / (1024 * 1024 * 1024))} GB`;
}

function costPerTB(cents: number, bytes: number): string {
  if (cents <= 0) return '¥0 / TB';
  if (!bytes) return '-';
  const tb = bytes / (1024 * 1024 * 1024 * 1024);
  return `¥${(cents / 100 / tb).toFixed(1)} / TB`;
}

const CAT_LABELS: Record<string, string> = {
  all: '全部货源',
  free_tier: '免费层 (¥0)',
  startup_credit: '创业扶持 / 试用金',
  yearly_budget: '年付超低价',
  high_bandwidth: '大流量 / 蹲补货',
  asia_direct: '亚太直连 / 精品',
  low_cost: '促销源 / 弹性',
};

const POLL_MODE_LABELS: Record<string, string> = {
  http: 'HTTP 探活',
  whmcs_stock: 'WHMCS 库存',
  keyword: '关键字探测',
  rss_feed: 'RSS 促销源',
  json_feed: 'JSON 库存源',
};

const ROUTE_TYPE_LABELS: Record<string, string> = {
  all: '全部线路',
  cn2_gia: 'CN2 GIA',
  as9929: 'AS9929',
  cmin2: 'CMIN2',
  bgp: '优质 BGP',
  iplc: '合规专线',
  standard: '普通国际',
};

interface Props {
  client: SwiftBirdApiClient;
  offers: VpsOffer[];
  groups: NodeGroup[];
  lastSummary: PollSummary | null;
  onRefresh: () => Promise<void>;
  notify: NotifyFn;
  confirmAction: (opts: ConfirmOptions) => void;
}

export function VpsPoolTab({ client, offers, groups, lastSummary, onRefresh, notify, confirmAction }: Props) {
  const [cat, setCat] = useState('all');
  const [routeFilter, setRouteFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [onlyInStock, setOnlyInStock] = useState(false);
  const [polling, setPolling] = useState(false);
  const [pollingId, setPollingId] = useState<number | null>(null);

  // Add / Edit VPS offer & polling rule modal
  const [showOfferModal, setShowOfferModal] = useState(false);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [provider, setProvider] = useState('');
  const [planTitle, setPlanTitle] = useState('');
  const [category, setCategory] = useState('yearly_budget');
  const [billingCycle, setBillingCycle] = useState('yearly');
  const [routeType, setRouteType] = useState('standard');
  const [ipChangeCost, setIpChangeCost] = useState('按厂商政策');
  const [region, setRegion] = useState('日本东京');
  const [countryCode, setCountryCode] = useState('JP');
  const [specs, setSpecs] = useState('1 vCPU / 1G / 2TB');
  const [costYuan, setCostYuan] = useState('15');
  const [capTB, setCapTB] = useState('2');
  const [applyUrl, setApplyUrl] = useState('');
  const [consoleUrl, setConsoleUrl] = useState('');
  const [pendingAuthOffer, setPendingAuthOffer] = useState<VpsOffer | null>(null);
  const [guideTip, setGuideTip] = useState<{ offer: VpsOffer; x: number; y: number } | null>(null);

  function showGuideTip(el: HTMLElement, offer: VpsOffer) {
    const rect = el.getBoundingClientRect();
    const popW = 360;
    const popH = 300;
    const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.left - popW + rect.width));
    const showAbove = rect.bottom + popH + 16 > window.innerHeight && rect.top > popH;
    const top = showAbove ? Math.max(12, rect.top - popH - 8) : Math.min(window.innerHeight - popH - 12, rect.bottom + 8);
    setGuideTip({ offer, x: left, y: top });
  }
  const [pollUrl, setPollUrl] = useState('');
  const [pollMode, setPollMode] = useState('whmcs_stock');
  const [inStockKw, setInStockKw] = useState('Order Now,Add to Cart');
  const [outOfStockKw, setOutOfStockKw] = useState('Out of Stock,Sold Out');
  const [pollMin, setPollMin] = useState('30');
  const [notes, setNotes] = useState('');

  // One-click provision modal
  const [provOffer, setProvOffer] = useState<VpsOffer | null>(null);
  const [provHost, setProvHost] = useState('');
  const [provName, setProvName] = useState('');
  const [provGroupId, setProvGroupId] = useState<number>(groups[0]?.id || 1);
  const [provExpireDays, setProvExpireDays] = useState('30');
  const [provUdpFullCone, setProvUdpFullCone] = useState(false);
  const [installCmd, setInstallCmd] = useState('');

  const q = search.trim().toLowerCase();
  const filtered = offers.filter((o) => {
    if (cat !== 'all' && o.category !== cat) return false;
    if (routeFilter !== 'all' && (o.route_type || 'standard') !== routeFilter) return false;
    if (onlyInStock && o.stock_status !== 'available') return false;
    if (!q) return true;
    return (
      o.provider.toLowerCase().includes(q) ||
      o.plan_title.toLowerCase().includes(q) ||
      o.region.toLowerCase().includes(q) ||
      o.specs.toLowerCase().includes(q) ||
      (o.route_type || '').toLowerCase().includes(q) ||
      (o.ip_change_cost_note || '').toLowerCase().includes(q) ||
      (o.notes || '').toLowerCase().includes(q) ||
      (o.last_feed_title || '').toLowerCase().includes(q)
    );
  });

  const pager = usePagination(filtered, 10);

  function openCreateModal() {
    setEditingId(null);
    setProvider('');
    setPlanTitle('');
    setCategory('yearly_budget');
    setBillingCycle('yearly');
    setRouteType('standard');
    setIpChangeCost('按厂商政策');
    setRegion('美国洛杉矶');
    setCountryCode('US');
    setSpecs('1 vCPU / 1G / 2TB');
    setCostYuan('10');
    setCapTB('2');
    setApplyUrl('');
    setConsoleUrl('');
    setPollUrl('');
    setPollMode('whmcs_stock');
    setInStockKw('Order Now,Add to Cart');
    setOutOfStockKw('Out of Stock,Sold Out');
    setPollMin('30');
    setNotes('');
    setShowOfferModal(true);
  }

  function openEditModal(o: VpsOffer) {
    setEditingId(o.id);
    setProvider(o.provider);
    setPlanTitle(o.plan_title);
    setCategory(o.category || 'low_cost');
    setBillingCycle(o.billing_cycle || (o.monthly_cost_cents === 0 ? 'free' : 'monthly'));
    setRouteType(o.route_type || 'standard');
    setIpChangeCost(o.ip_change_cost_note || '按厂商政策');
    setRegion(o.region);
    setCountryCode(o.country_code);
    setSpecs(o.specs);
    setCostYuan(String(Math.round((o.monthly_cost_cents || 0) / 100)));
    setCapTB(
      o.monthly_traffic_cap_bytes
        ? String(Number((o.monthly_traffic_cap_bytes / (1024 * 1024 * 1024 * 1024)).toFixed(2)))
        : '2',
    );
    setApplyUrl(o.apply_url || '');
    setConsoleUrl(o.console_url || '');
    setPollUrl(o.poll_url || '');
    setPollMode(o.poll_mode || 'http');
    setInStockKw(o.in_stock_keyword || '');
    setOutOfStockKw(o.out_of_stock_keyword || '');
    setPollMin(String(o.poll_interval_min || 30));
    setNotes(o.notes || '');
    setShowOfferModal(true);
  }

  async function handleRunPoll() {
    setPolling(true);
    try {
      const res = await client.runPoller(true);
      notify(
        `全池轮询完成：节点可达 ${res.summary.reachable_nodes}/${res.summary.polled_nodes}，货源有货/紧俏 ${res.summary.available_count}/${res.summary.polled_offers}`,
      );
      await onRefresh();
    } catch (e) {
      notify(e instanceof Error ? e.message : '轮询失败');
    } finally {
      setPolling(false);
    }
  }

  async function handlePollSingle(o: VpsOffer) {
    setPollingId(o.id);
    try {
      const res = await client.pollSingleVpsOffer(o.id);
      notify(`${o.provider} 探测完成：${res.offer.last_poll_message}`);
      await onRefresh();
    } catch (e) {
      notify(e instanceof Error ? e.message : '单条探测失败');
    } finally {
      setPollingId(null);
    }
  }

  async function handleSaveOffer(e: React.FormEvent) {
    e.preventDefault();
    const payload: Partial<VpsOffer> = {
      provider: provider.trim(),
      plan_title: planTitle.trim(),
      category,
      billing_cycle: billingCycle,
      route_type: routeType,
      ip_change_cost_note: ipChangeCost.trim() || '按厂商政策',
      region: region.trim(),
      country_code: countryCode.trim().toUpperCase(),
      specs: specs.trim(),
      monthly_cost_cents: Math.round(Number(costYuan || '0') * 100),
      monthly_traffic_cap_bytes: Math.round(Number(capTB || '2') * 1024 * 1024 * 1024 * 1024),
      apply_url: applyUrl.trim(),
      console_url: consoleUrl.trim(),
      poll_url: pollUrl.trim(),
      poll_mode: pollMode,
      in_stock_keyword: inStockKw.trim(),
      out_of_stock_keyword: outOfStockKw.trim(),
      poll_interval_min: Number(pollMin || '30'),
      notes: notes.trim(),
    };
    if (editingId) {
      await client.updateVpsOffer(editingId, payload);
      notify(`已更新 ${payload.provider} 货源与轮询规则`);
    } else {
      await client.createVpsOffer(payload);
      notify(`已将 ${payload.provider} 添加到货源轮询池`);
    }
    setShowOfferModal(false);
    await onRefresh();
  }

  async function handleSetAuthorized(o: VpsOffer, authorized: boolean) {
    try {
      await client.updateVpsOffer(o.id, { authorized });
      if (pendingAuthOffer?.id === o.id) setPendingAuthOffer(null);
      notify(
        authorized
          ? `已标记「${o.provider}」为已登录授权，下次点击将直接进入充值/控制台`
          : `已重置「${o.provider}」授权状态，下次点击将回到首次注册/开通页`,
      );
      await onRefresh();
    } catch (e) {
      notify(e instanceof Error ? e.message : '更新授权状态失败', 'error');
    }
  }

  async function handleProvision(e: React.FormEvent) {
    e.preventDefault();
    if (!provOffer) return;
    const res = await client.provisionNodeFromOffer(provOffer.id, {
      host: provHost.trim(),
      name: provName.trim() || `${provOffer.region} ${provOffer.provider}`,
      group_id: provGroupId,
      country_code: provOffer.country_code,
      expire_days: Number(provExpireDays || '30'),
      udp_full_cone: provUdpFullCone,
    });
    setInstallCmd(res.install_command);
    notify(`节点 ${res.node.name} 已入库，复制下方命令到 VPS 一键装机`);
    await onRefresh();
  }

  const freeAndCreditCount = offers.filter(
    (o) => o.category === 'free_tier' || o.category === 'startup_credit',
  ).length;
  const whmcsAndFeedCount = offers.filter(
    (o) => o.poll_mode === 'whmcs_stock' || o.poll_mode === 'rss_feed' || o.poll_mode === 'json_feed' || o.poll_mode === 'keyword',
  ).length;

  return (
    <>
      <div className="card card-fixed">
        <div className="card-header" style={{ marginBottom: 10 }}>
          <div>
            <div style={{ fontWeight: 600, fontSize: 15 }}>
              正规云商免费层 / 创业扶持 / 超低价 VPS 货源与自动库存轮询池（共 {offers.length} 家）
            </div>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 3 }}>
              含 ¥0 免费与创业券方案 {freeAndCreditCount} 个、WHMCS/关键字/RSS/JSON 自动库存探测源 {whmcsAndFeedCount} 个；后台每 15 分钟自动巡检。
              {lastSummary && (
                <>
                  {' '}最近巡检：{new Date(lastSummary.completed_at).toLocaleTimeString()}（可达节点{' '}
                  {lastSummary.reachable_nodes}/{lastSummary.polled_nodes}）
                </>
              )}
            </div>
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <button className="btn" disabled={polling} onClick={() => void handleRunPoll()}>
              <Radar size={14} /> {polling ? '全池轮询中...' : '立即全池轮询'}
            </button>
            <button className="btn btn-primary" onClick={openCreateModal}>
              <Plus size={14} /> 添加货源 / 轮询源
            </button>
          </div>
        </div>

        {pendingAuthOffer && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              flexWrap: 'wrap',
              padding: '9px 12px',
              marginBottom: 10,
              borderRadius: 8,
              border: '1px solid rgba(34, 197, 94, 0.35)',
              background: 'rgba(34, 197, 94, 0.08)',
              fontSize: 12.5,
            }}
          >
            <span>
              已在浏览器完成 <strong>{pendingAuthOffer.provider}</strong> 登录授权？确认后，下次点击直接进入该厂商充值 / 控制台（复用浏览器登录态）。
            </span>
            <div style={{ display: 'flex', gap: 6 }}>
              <button
                type="button"
                className="btn btn-sm btn-primary"
                onClick={() => void handleSetAuthorized(pendingAuthOffer, true)}
              >
                <CheckCircle2 size={12} /> 已授权，下次直达充值
              </button>
              <button
                type="button"
                className="btn btn-sm"
                onClick={() => setPendingAuthOffer(null)}
              >
                稍后
              </button>
            </div>
          </div>
        )}

        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <div className="chip-bar" style={{ marginBottom: 0 }}>
            {Object.entries(CAT_LABELS).map(([k, label]) => (
              <button
                key={k}
                className={`chip ${cat === k ? 'active' : ''}`}
                onClick={() => {
                  setCat(k);
                  pager.setPage(1);
                }}
              >
                {label}
                {k === 'all' ? ` (${offers.length})` : ` (${offers.filter((o) => o.category === k).length})`}
              </button>
            ))}
            <button
              className={`chip ${onlyInStock ? 'active' : ''}`}
              onClick={() => {
                setOnlyInStock((v) => !v);
                pager.setPage(1);
              }}
            >
              仅看常规有货
            </button>
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <select
              aria-label="按线路类型筛选"
              value={routeFilter}
              onChange={(e) => {
                setRouteFilter(e.target.value);
                pager.setPage(1);
              }}
              style={{
                padding: '6px 10px',
                borderRadius: 8,
                border: '1px solid var(--border)',
                background: 'rgba(15,23,42,0.7)',
                color: 'var(--text)',
                fontSize: 12.5,
              }}
            >
              {Object.entries(ROUTE_TYPE_LABELS).map(([k, lbl]) => (
                <option key={k} value={k}>{lbl}</option>
              ))}
            </select>
            <div style={{ position: 'relative', minWidth: 210 }}>
              <Search size={13} style={{ position: 'absolute', left: 10, top: 10, color: 'var(--muted)' }} />
              <input
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  pager.setPage(1);
                }}
                placeholder="搜云商 / 地区 / CN2 / 换IP..."
                style={{
                  padding: '6px 10px 6px 28px',
                  borderRadius: 8,
                  border: '1px solid var(--border)',
                  background: 'rgba(15,23,42,0.7)',
                  color: 'var(--text)',
                  fontSize: 12.5,
                  width: '100%',
                }}
              />
            </div>
          </div>
        </div>
      </div>

      <div className="card table-card">
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>云商 / 套餐方案</th>
                <th>区域 / 规格</th>
                <th>折合月费 / 单 TB 成本</th>
                <th>库存与探测结果</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {pager.pagedItems.map((o) => (
                <tr key={o.id}>
                  <td>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <strong>{o.provider}</strong>
                      <span
                        className={`badge ${
                          o.category === 'free_tier' || o.category === 'startup_credit'
                            ? 'badge-ok'
                            : o.category === 'yearly_budget' || o.category === 'high_bandwidth'
                              ? 'badge-info'
                              : 'badge-warn'
                        }`}
                      >
                        {CAT_LABELS[o.category] || o.category}
                      </span>
                    </div>
                    <div style={{ fontSize: 12.5, color: 'var(--muted)', marginTop: 2 }}>{o.plan_title}</div>
                  </td>
                  <td>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <span>{o.region} ({o.country_code})</span>
                      <span
                        className={`badge ${
                          o.route_type === 'cn2_gia' || o.route_type === 'as9929' || o.route_type === 'iplc'
                            ? 'badge-ok'
                            : o.route_type === 'bgp' || o.route_type === 'cmin2'
                              ? 'badge-info'
                              : 'badge-warn'
                        }`}
                        style={{ fontSize: 10.5 }}
                      >
                        {ROUTE_TYPE_LABELS[o.route_type || 'standard'] || o.route_type}
                      </span>
                    </div>
                    <div className="mono" style={{ color: 'var(--muted)', marginTop: 2 }}>
                      {o.specs} · {formatTB(o.monthly_traffic_cap_bytes)}
                    </div>
                    <div style={{ fontSize: 11, color: 'var(--muted)', marginTop: 2 }}>
                      换 IP：{o.ip_change_cost_note || '按厂商政策'}
                    </div>
                  </td>
                  <td>
                    <strong style={{ color: o.monthly_cost_cents === 0 ? 'var(--ok)' : 'var(--text)' }}>
                      {formatCNY(o.monthly_cost_cents, o.billing_cycle)}
                    </strong>
                    <div style={{ fontSize: 11.5, color: 'var(--accent)', marginTop: 2 }}>
                      {costPerTB(o.monthly_cost_cents, o.monthly_traffic_cap_bytes)}
                    </div>
                  </td>
                  <td style={{ maxWidth: 320 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                      <span
                        className={`badge ${
                          o.stock_status === 'available'
                            ? 'badge-ok'
                            : o.stock_status === 'limited'
                              ? 'badge-warn'
                              : 'badge-danger'
                        }`}
                      >
                        {o.stock_status === 'available'
                          ? '常规有货'
                          : o.stock_status === 'limited'
                            ? '热门紧俏'
                            : o.stock_status === 'out_of_stock'
                              ? '当前缺货'
                              : o.stock_status}
                      </span>
                      <span className="badge badge-info" style={{ fontSize: 11 }}>
                        {POLL_MODE_LABELS[o.poll_mode || 'http'] || o.poll_mode}
                      </span>
                      <span style={{ fontSize: 11, color: 'var(--muted)' }}>
                        每 {o.poll_interval_min}m
                      </span>
                    </div>
                    {o.last_feed_title && (
                      <div
                        style={{
                          fontSize: 11.5,
                          color: 'var(--ok)',
                          marginTop: 4,
                          padding: '2px 6px',
                          background: 'rgba(16, 185, 129, 0.1)',
                          borderRadius: 4,
                        }}
                      >
                        最新情报：{o.last_feed_title}
                      </div>
                    )}
                    <div style={{ fontSize: 11.5, color: 'var(--muted)', marginTop: 4 }}>
                      {o.last_poll_message || o.notes}
                    </div>
                  </td>
                  <td>
                    <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap', alignItems: 'center' }}>
                      <button
                        type="button"
                        className="btn btn-sm"
                        aria-label={`查看 ${o.provider} 最优开通步骤`}
                        style={{
                          padding: '4px 6px',
                          color: 'var(--accent)',
                          borderColor: 'rgba(0, 209, 255, 0.3)',
                        }}
                        onMouseEnter={(e) => showGuideTip(e.currentTarget, o)}
                        onMouseLeave={() => setGuideTip(null)}
                        onFocus={(e) => showGuideTip(e.currentTarget, o)}
                        onBlur={() => setGuideTip(null)}
                        onClick={(e) => {
                          e.stopPropagation();
                          if (guideTip?.offer.id === o.id) setGuideTip(null);
                          else showGuideTip(e.currentTarget, o);
                        }}
                      >
                        <HelpCircle size={13} />
                      </button>
                      {(o.apply_url || o.console_url) && (() => {
                        const isAuth = Boolean(o.authorized);
                        const targetUrl = isAuth ? (o.console_url || o.apply_url) : (o.apply_url || o.console_url || '');
                        return (
                          <>
                            <a
                              href={targetUrl}
                              target="_blank"
                              rel="noreferrer"
                              title={isAuth ? `已授权，直达充值/控制台：${targetUrl}` : `首次开通/登录页：${targetUrl}`}
                              className={`btn btn-sm ${isAuth ? 'btn-ok' : ''}`}
                              style={{
                                textDecoration: 'none',
                                ...(isAuth
                                  ? {
                                      borderColor: 'rgba(34, 197, 94, 0.45)',
                                      background: 'rgba(34, 197, 94, 0.14)',
                                      color: '#86efac',
                                    }
                                  : {}),
                              }}
                              onClick={() => {
                                if (!isAuth && o.console_url) {
                                  setPendingAuthOffer(o);
                                }
                              }}
                            >
                              {isAuth ? <CheckCircle2 size={12} /> : <ExternalLink size={12} />}
                              {isAuth ? '直达充值' : '去开通'}
                            </a>
                            {isAuth && (
                              <button
                                type="button"
                                className="btn btn-sm"
                                title="已标记为登录授权；点击可重置回首次开通页"
                                style={{ padding: '4px 7px', fontSize: 11, color: 'var(--muted)' }}
                                onClick={() => void handleSetAuthorized(o, false)}
                              >
                                重置
                              </button>
                            )}
                          </>
                        );
                      })()}
                      <button
                        className="btn btn-sm"
                        title="立即单条探测库存/RSS"
                        disabled={pollingId === o.id}
                        onClick={() => void handlePollSingle(o)}
                      >
                        <Radar size={12} /> {pollingId === o.id ? '探测中' : '探测'}
                      </button>
                      <button
                        className="btn btn-sm"
                        title="编辑货源与轮询规则"
                        onClick={() => openEditModal(o)}
                      >
                        <Pencil size={12} />
                      </button>
                      <button
                        className="btn btn-primary btn-sm"
                        onClick={() => {
                          setProvOffer(o);
                          setProvHost('');
                          setProvName(`${o.region.split('/')[0].trim()} ${o.provider}`);
                          setProvGroupId(groups[0]?.id || 1);
                          setProvExpireDays(o.billing_cycle === 'yearly' ? '365' : '30');
                          setProvUdpFullCone(false);
                          setInstallCmd('');
                        }}
                      >
                        <Server size={12} /> 一键添为节点
                      </button>
                      <button
                        className="btn btn-danger btn-sm"
                        title="删除货源"
                        onClick={() =>
                          confirmAction({
                            title: `删除货源「${o.provider}」？`,
                            message: '仅从后台货源轮询池移除该条参考记录，不会影响已添加上线的节点，也不会退订云商服务器。',
                            confirmLabel: '确认删除',
                            danger: true,
                            onConfirm: async () => {
                              try {
                                await client.deleteVpsOffer(o.id);
                                notify(`已移除 ${o.provider} 货源`);
                                await onRefresh();
                              } catch (err) {
                                notify(err instanceof Error ? err.message : '删除失败', 'error');
                              }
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
              {filtered.length === 0 && (
                <tr className="empty-table-row">
                  <td colSpan={5}>
                    <EmptyState
                      variant="search"
                      compact
                      title="当前筛选条件下暂无匹配货源"
                      description="可清空搜索词或切回全部分类 / 全部线路查看完整货源池。"
                      action={
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => {
                            setCat('all');
                            setRouteFilter('all');
                            setSearch('');
                            setOnlyInStock(false);
                            pager.setPage(1);
                          }}
                        >
                          重置筛选条件
                        </button>
                      }
                    />
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          page={pager.page}
          totalPages={pager.totalPages}
          pageSize={pager.pageSize}
          total={pager.total}
          startIdx={pager.startIdx}
          endIdx={pager.endIdx}
          onPageChange={pager.setPage}
          onPageSizeChange={pager.setPageSize}
        />
      </div>

      {/* Modal 1: Add / Edit VPS Offer & Polling Rule */}
      {showOfferModal && (
        <div className="modal-backdrop" onClick={() => setShowOfferModal(false)}>
          <form className="modal-card" style={{ maxWidth: 600 }} onClick={(e) => e.stopPropagation()} onSubmit={handleSaveOffer}>
            <h3 style={{ marginTop: 0 }}>{editingId ? '编辑货源与轮询探测规则' : '添加 VPS 货源 / 自动轮询源'}</h3>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>云厂商名称</label>
                <input value={provider} onChange={(e) => setProvider(e.target.value)} placeholder="如 RackNerd / BuyVM / Netcup" required />
              </div>
              <div className="field">
                <label>分类</label>
                <select value={category} onChange={(e) => setCategory(e.target.value)}>
                  <option value="free_tier">免费层 (¥0)</option>
                  <option value="startup_credit">创业扶持 / 试用金</option>
                  <option value="yearly_budget">年付超低价</option>
                  <option value="high_bandwidth">大流量 / 蹲补货</option>
                  <option value="asia_direct">亚太直连 / 精品</option>
                  <option value="low_cost">促销源 / 弹性</option>
                </select>
              </div>
            </div>
            <div className="field">
              <label>套餐标题</label>
              <input value={planTitle} onChange={(e) => setPlanTitle(e.target.value)} placeholder="如 KVM 促销年付 $10.98/年" required />
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 80px 1fr', gap: 10 }}>
              <div className="field">
                <label>地区</label>
                <input value={region} onChange={(e) => setRegion(e.target.value)} required />
              </div>
              <div className="field">
                <label>代码</label>
                <input value={countryCode} onChange={(e) => setCountryCode(e.target.value)} maxLength={4} required />
              </div>
              <div className="field">
                <label>配置规格</label>
                <input value={specs} onChange={(e) => setSpecs(e.target.value)} />
              </div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>计费方式</label>
                <select value={billingCycle} onChange={(e) => setBillingCycle(e.target.value)}>
                  <option value="free">免费层</option>
                  <option value="credit">代金券</option>
                  <option value="yearly">年付折算</option>
                  <option value="monthly">月付</option>
                </select>
              </div>
              <div className="field">
                <label>折合月费 (元)</label>
                <input type="number" value={costYuan} onChange={(e) => setCostYuan(e.target.value)} />
              </div>
              <div className="field">
                <label>月流量上限 (TB)</label>
                <input type="number" step="0.1" value={capTB} onChange={(e) => setCapTB(e.target.value)} />
              </div>
              <div className="field">
                <label>轮询间隔 (分钟)</label>
                <input type="number" min={5} value={pollMin} onChange={(e) => setPollMin(e.target.value)} />
              </div>
            </div>

            <div style={{ display: 'grid', gridTemplateColumns: '180px 1fr', gap: 10 }}>
              <div className="field">
                <label>探测模式</label>
                <select
                  value={pollMode}
                  onChange={(e) => {
                    const next = e.target.value;
                    setPollMode(next);
                    if (next === 'whmcs_stock' && !inStockKw && !outOfStockKw) {
                      setInStockKw('Order Now,Add to Cart');
                      setOutOfStockKw('Out of Stock,Sold Out');
                    }
                  }}
                >
                  <option value="http">HTTP 页面探活</option>
                  <option value="whmcs_stock">WHMCS 库存识别</option>
                  <option value="keyword">自定义关键字探测</option>
                  <option value="rss_feed">RSS 促销订阅源</option>
                  <option value="json_feed">JSON 库存 API</option>
                </select>
              </div>
              <div className="field">
                <label>轮询探测 URL（WHMCS 商店页 / RSS / JSON 接口）</label>
                <input value={pollUrl} onChange={(e) => setPollUrl(e.target.value)} placeholder="https://..." />
              </div>
            </div>

            {(pollMode === 'whmcs_stock' || pollMode === 'keyword') && (
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                <div className="field">
                  <label>有货关键字（逗号分隔）</label>
                  <input value={inStockKw} onChange={(e) => setInStockKw(e.target.value)} placeholder="Order Now,Add to Cart" />
                </div>
                <div className="field">
                  <label>缺货关键字（逗号分隔）</label>
                  <input value={outOfStockKw} onChange={(e) => setOutOfStockKw(e.target.value)} placeholder="Out of Stock,Sold Out" />
                </div>
              </div>
            )}

            <div className="field">
              <label>首次开通 / 注册活动链接</label>
              <input value={applyUrl} onChange={(e) => setApplyUrl(e.target.value)} placeholder="https://..." />
            </div>
            <div className="field">
              <label>已登录直达充值 / 控制台链接（标记已授权后优先打开）</label>
              <input value={consoleUrl} onChange={(e) => setConsoleUrl(e.target.value)} placeholder="https://...（如 clientarea.php?action=addfunds 或 /billing）" />
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <div className="field">
                <label>线路类型标签</label>
                <select value={routeType} onChange={(e) => setRouteType(e.target.value)}>
                  <option value="cn2_gia">CN2 GIA</option>
                  <option value="as9929">AS9929</option>
                  <option value="cmin2">CMIN2</option>
                  <option value="bgp">优质 BGP</option>
                  <option value="iplc">合规专线</option>
                  <option value="standard">普通国际</option>
                </select>
              </div>
              <div className="field">
                <label>自助换 IP 成本说明</label>
                <input
                  value={ipChangeCost}
                  onChange={(e) => setIpChangeCost(e.target.value)}
                  placeholder="如：免费（重建）/ $3/次 / 不支持"
                />
              </div>
            </div>
            <div className="field">
              <label>运营备注（风险提示 / 账号要求）</label>
              <input value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="如：严禁 BT，开预算告警" />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setShowOfferModal(false)}>取消</button>
              <button type="submit" className="btn btn-primary">{editingId ? '保存修改' : '保存货源'}</button>
            </div>
          </form>
        </div>
      )}

      {/* Modal 2: One-Click Provision VPS Offer -> Live Node + Auto Install Script */}
      {provOffer && (
        <div className="modal-backdrop" onClick={() => setProvOffer(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h3 style={{ marginTop: 0 }}>一键添加为上线节点</h3>
            <div style={{ fontSize: 12.5, color: 'var(--muted)', marginBottom: 14 }}>
              已自动带入：<strong>{provOffer.provider}</strong> · {formatCNY(provOffer.monthly_cost_cents, provOffer.billing_cycle)} · 月流量上限{' '}
              {formatTB(provOffer.monthly_traffic_cap_bytes)}（92% 自动隔离熔断）
            </div>

            {!installCmd ? (
              <form onSubmit={handleProvision}>
                <div className="field">
                  <label>新购 VPS 的 IP 地址或域名 *</label>
                  <input
                    value={provHost}
                    onChange={(e) => setProvHost(e.target.value)}
                    placeholder="如 149.28.xx.xx 或 jp02.edge.your-domain.com"
                    required
                  />
                </div>
                <div className="field">
                  <label>节点展示名称</label>
                  <input value={provName} onChange={(e) => setProvName(e.target.value)} required />
                </div>
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                  <div className="field">
                    <label>所属节点分组</label>
                    <select value={provGroupId} onChange={(e) => setProvGroupId(Number(e.target.value))}>
                      {groups.map((g) => (
                        <option key={g.id} value={g.id}>{g.name}</option>
                      ))}
                    </select>
                  </div>
                  <div className="field">
                    <label>续费周期 / 到期提醒 (天)</label>
                    <input type="number" min={0} value={provExpireDays} onChange={(e) => setProvExpireDays(e.target.value)} />
                  </div>
                </div>
                <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12.5, marginBottom: 14, cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={provUdpFullCone}
                    onChange={(e) => setProvUdpFullCone(e.target.checked)}
                  />
                  支持 UDP Full Cone（适合加入「游戏专线」低延迟分组）
                </label>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn" onClick={() => setProvOffer(null)}>取消</button>
                  <button type="submit" className="btn btn-primary">确认入库并生成装机命令</button>
                </div>
              </form>
            ) : (
              <div>
                <div style={{ fontSize: 13, color: 'var(--ok)', marginBottom: 8 }}>
                  节点已入库上线！SSH 登录该 VPS 执行以下命令即可自动注册并启动代理服务：
                </div>
                <div className="cmd-box">{installCmd}</div>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 14 }}>
                  <button
                    className="btn btn-primary"
                    onClick={() => {
                      void navigator.clipboard.writeText(installCmd);
                      notify('已复制一键装机命令');
                    }}
                  >
                    <Copy size={13} /> 复制命令
                  </button>
                  <button className="btn" onClick={() => setProvOffer(null)}>完成</button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}
      {guideTip && (() => {
        const g = getVpsSetupGuide(guideTip.offer);
        return (
          <div
            style={{
              position: 'fixed',
              left: guideTip.x,
              top: guideTip.y,
              width: 360,
              maxWidth: 'calc(100vw - 24px)',
              zIndex: 9999,
              padding: '13px 15px',
              borderRadius: 12,
              background: '#0d1626',
              border: '1px solid rgba(0, 209, 255, 0.38)',
              boxShadow: '0 18px 44px rgba(0, 0, 0, 0.6)',
              pointerEvents: 'none',
              fontSize: 12,
              lineHeight: 1.55,
              color: 'var(--text)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 8 }}>
              <HelpCircle size={14} color="var(--accent)" />
              <strong style={{ fontSize: 13 }}>{guideTip.offer.provider} · 最优开通步骤</strong>
            </div>
            <div
              style={{
                padding: '6px 9px',
                borderRadius: 7,
                background: 'rgba(0, 209, 255, 0.08)',
                border: '1px solid rgba(0, 209, 255, 0.2)',
                marginBottom: 9,
                fontSize: 11.5,
              }}
            >
              <strong style={{ color: 'var(--accent)' }}>推荐区域：</strong>
              <span>{g.bestRegion}</span>
            </div>
            <ol style={{ margin: '0 0 9px', paddingLeft: 17, display: 'flex', flexDirection: 'column', gap: 4 }}>
              {g.steps.map((s, idx) => (
                <li key={idx} style={{ color: '#dbe7f5' }}>{s}</li>
              ))}
            </ol>
            <div
              style={{
                paddingTop: 7,
                borderTop: '1px solid var(--border)',
                color: '#fcd34d',
                fontSize: 11.5,
              }}
            >
              <strong>避坑提示：</strong>{g.pitfall}
            </div>
          </div>
        );
      })()}
    </>
  );
}
