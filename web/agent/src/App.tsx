import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Copy, LogOut, RefreshCw, TrendingUp, Users, Wallet } from 'lucide-react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AgentOverview, CommissionLedger, User, WithdrawalRequest } from '@swiftbird/shared-types';

function formatCNY(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

export default function App() {
  const [apiBase, setApiBase] = useState(() => {
    const saved = (localStorage.getItem('sb_agent_api') || '').trim();
    const isLocalHost =
      typeof window !== 'undefined' &&
      (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost');
    const defaultOrigin = !isLocalHost && typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8088';
    return saved || defaultOrigin;
  });
  const [token, setToken] = useState<string | null>(() => localStorage.getItem('sb_agent_token'));
  const isLocalDev =
    typeof window !== 'undefined' &&
    (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost');
  const [email, setEmail] = useState('agent@swiftbird.local');
  const [password, setPassword] = useState(() => (isLocalDev ? 'Agent@123456' : ''));
  const [authErr, setAuthErr] = useState('');
  const [toast, setToast] = useState('');

  const [overview, setOverview] = useState<AgentOverview | null>(null);
  const [commissions, setCommissions] = useState<CommissionLedger[]>([]);
  const [referrals, setReferrals] = useState<User[]>([]);
  const [withdrawals, setWithdrawals] = useState<WithdrawalRequest[]>([]);

  const [wdYuan, setWdYuan] = useState('20');
  const [wdMethod, setWdMethod] = useState('usdt_trc20');
  const [wdAccount, setWdAccount] = useState('');

  const client = useMemo(() => new SwiftBirdApiClient(apiBase, token), [apiBase, token]);

  const notify = useCallback((msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(''), 3200);
  }, []);

  const loadAll = useCallback(async () => {
    if (!token) return;
    try {
      const [ov, cm, rf, wd] = await Promise.all([
        client.getAgentOverview(),
        client.listAgentCommissions(),
        client.listAgentReferrals(),
        client.listAgentWithdrawals(),
      ]);
      setOverview(ov);
      setCommissions(cm.commissions);
      setReferrals(rf.referrals);
      setWithdrawals(wd.withdrawals);
    } catch (e) {
      notify(e instanceof Error ? e.message : '数据加载失败');
    }
  }, [token, client, notify]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setAuthErr('');
    try {
      client.setBaseURL(apiBase);
      const res = await client.login(email, password);
      if (res.user.role !== 'agent' && res.user.role !== 'admin') {
        setAuthErr('该账号尚未开通渠道代理权限');
        return;
      }
      localStorage.setItem('sb_agent_api', apiBase);
      localStorage.setItem('sb_agent_token', res.token);
      setToken(res.token);
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : '登录失败');
    }
  }

  async function handleWithdraw(e: React.FormEvent) {
    e.preventDefault();
    try {
      const cents = Math.round(Number(wdYuan) * 100);
      await client.requestWithdrawal(cents, wdMethod, wdAccount);
      setWdAccount('');
      notify('提现申请已提交，等待财务审核打款');
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : '提现提交失败');
    }
  }

  if (!token) {
    return (
      <div className="login-shell">
        <form className="login-card" onSubmit={handleLogin}>
          <div className="brand-row">
            <img src="./logo.svg" alt="飞羽加速" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
            <div>
              <div style={{ fontWeight: 700, fontSize: 17 }}>飞羽加速代理后台</div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>推广数据与佣金提现</div>
            </div>
          </div>
          <div className="field">
            <label>控制面 API 地址</label>
            <input value={apiBase} onChange={(e) => setApiBase(e.target.value)} required />
          </div>
          <div className="field">
            <label>代理账号邮箱</label>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </div>
          <div className="field">
            <label>登录密码</label>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required />
          </div>
          {authErr && <div style={{ color: '#fca5a5', fontSize: 13, marginBottom: 12 }}>{authErr}</div>}
          <button className="btn btn-primary" style={{ width: '100%', padding: '11px 14px' }}>
            登录代理后台
          </button>
        </form>
      </div>
    );
  }

  const promoUrl = `http://127.0.0.1:3000/?ref=${overview?.profile.channel_code || ''}`;

  return (
    <div style={{ maxWidth: 1180, margin: '0 auto', padding: '24px 20px' }}>
      <div className="topbar">
        <div className="brand-row" style={{ marginBottom: 0 }}>
          <img src="./logo.svg" alt="飞羽加速" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
          <div>
            <div style={{ fontWeight: 700, fontSize: 18 }}>飞羽加速 · 渠道代理后台</div>
            <div style={{ fontSize: 12, color: 'var(--muted)' }}>
              专属渠道码：{overview?.profile.channel_code} · 佣金比例：{((overview?.profile.commission_rate_bps || 0) / 100).toFixed(1)}%
            </div>
          </div>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <button className="btn" onClick={() => void loadAll()}>
            <RefreshCw size={14} /> 刷新
          </button>
          <button
            className="btn"
            onClick={() => {
              localStorage.removeItem('sb_agent_token');
              setToken(null);
            }}
          >
            <LogOut size={14} /> 退出
          </button>
        </div>
      </div>

      {overview && (
        <>
          <div className="card" style={{ marginBottom: 16, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
            <div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>推广链接</div>
              <div className="mono" style={{ marginTop: 4, color: 'var(--accent)', fontSize: 14 }}>{promoUrl}</div>
            </div>
            <button
              className="btn btn-primary"
              onClick={() => {
                void navigator.clipboard.writeText(promoUrl);
                notify('已复制专属推广链接');
              }}
            >
              <Copy size={14} /> 复制推广链接
            </button>
          </div>

          <div className="kpi-grid">
            <div className="card">
              <div className="kpi-label"><Users size={13} /> 累计邀请 / 付费转化</div>
              <div className="kpi-value">{overview.total_referrals} / {overview.paid_referrals}</div>
              <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 4 }}>
                转化率 {overview.conversion_rate_pct.toFixed(1)}%
              </div>
            </div>
            <div className="card">
              <div className="kpi-label"><Wallet size={13} /> 可提现余额</div>
              <div className="kpi-value" style={{ color: 'var(--ok)' }}>{formatCNY(overview.available_cents)}</div>
            </div>
            <div className="card">
              <div className="kpi-label"><TrendingUp size={13} /> 冻结中（T+7 防退款期）</div>
              <div className="kpi-value" style={{ color: 'var(--warn)' }}>{formatCNY(overview.frozen_cents)}</div>
            </div>
            <div className="card">
              <div className="kpi-label">已打款 / 退款冲正</div>
              <div className="kpi-value">{formatCNY(overview.withdrawn_cents)}</div>
              <div style={{ fontSize: 12, color: '#fca5a5', marginTop: 4 }}>
                冲正 {formatCNY(overview.clawed_back_cents)}
              </div>
            </div>
          </div>
        </>
      )}

      <div className="card" style={{ marginBottom: 16 }}>
        <h3 style={{ marginTop: 0, fontSize: 15 }}>申请提现（最低 ¥10.00）</h3>
        <form className="inline-form" onSubmit={handleWithdraw}>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>提现金额 (元)</label>
            <input type="number" min={10} step="0.01" value={wdYuan} onChange={(e) => setWdYuan(e.target.value)} style={{ width: 120 }} required />
          </div>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>收款通道</label>
            <select value={wdMethod} onChange={(e) => setWdMethod(e.target.value)}>
              <option value="usdt_trc20">USDT (TRC20)</option>
              <option value="alipay">支付宝</option>
              <option value="bank">银行卡</option>
            </select>
          </div>
          <div className="field" style={{ marginBottom: 0, flex: 1 }}>
            <label>收款账号 / 钱包地址</label>
            <input value={wdAccount} onChange={(e) => setWdAccount(e.target.value)} placeholder="填写 TRC20 地址或支付宝账号" required />
          </div>
          <button type="submit" className="btn btn-primary">提交提现申请</button>
        </form>

        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>申请单号</th>
                <th>金额</th>
                <th>渠道与账号</th>
                <th>状态</th>
                <th>审核备注</th>
              </tr>
            </thead>
            <tbody>
              {withdrawals.length === 0 ? (
                <tr><td colSpan={5} style={{ color: 'var(--muted)' }}>暂无提现记录</td></tr>
              ) : (
                withdrawals.map((w) => (
                  <tr key={w.id}>
                    <td>#{w.id}</td>
                    <td><strong>{formatCNY(w.amount_cents)}</strong></td>
                    <td className="mono">{w.payout_method} · {w.payout_account}</td>
                    <td>
                      <span className={`badge ${w.status === 'paid' ? 'badge-ok' : w.status === 'rejected' ? 'badge-danger' : 'badge-warn'}`}>
                        {w.status}
                      </span>
                    </td>
                    <td>{w.reviewer_note || '-'}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(460px, 1fr))', gap: 16 }}>
        <div className="card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>返佣流水 ({commissions.length})</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>层级</th>
                  <th>订单 ID</th>
                  <th>比例</th>
                  <th>佣金</th>
                  <th>状态</th>
                </tr>
              </thead>
              <tbody>
                {commissions.map((c) => (
                  <tr key={c.id}>
                    <td>L{c.level}</td>
                    <td>#{c.order_id}</td>
                    <td>{(c.rate_bps / 100).toFixed(1)}%</td>
                    <td><strong>{formatCNY(c.amount_cents)}</strong></td>
                    <td>
                      <span className={`badge ${c.status === 'available' || c.status === 'withdrawn' ? 'badge-ok' : c.status === 'clawed_back' ? 'badge-danger' : 'badge-warn'}`}>
                        {c.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <div className="card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>直推用户列表 ({referrals.length})</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>用户 ID</th>
                  <th>账号</th>
                  <th>当前套餐</th>
                  <th>注册时间</th>
                </tr>
              </thead>
              <tbody>
                {referrals.map((u) => (
                  <tr key={u.id}>
                    <td>#{u.id}</td>
                    <td>{u.email || `游客:${u.guest_device_id}`}</td>
                    <td>{u.subscription?.plan_name || '-'}</td>
                    <td>{new Date(u.created_at).toLocaleDateString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}
