import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Copy, LogOut, RefreshCw, TrendingUp, Users, Wallet } from 'lucide-react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AgentOverview, CommissionLedger, User, WithdrawalRequest } from '@swiftbird/shared-types';

function formatMoney(cents: number, currency = 'USD'): string {
  const cur = currency.toUpperCase();
  const value = (cents / 100).toFixed(2);
  if (cur === 'CNY') return `¥${value}`;
  if (cur === 'EUR') return `€${value}`;
  if (cur === 'GBP') return `£${value}`;
  return `$${value}`;
}

function resolvePortalBase(): string {
  const configured = ((import.meta as { env?: Record<string, string> }).env?.VITE_PORTAL_BASE_URL || '').trim();
  if (configured) return configured.replace(/\/+$/, '');
  if (typeof window !== 'undefined') {
    if (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost') {
      return 'http://127.0.0.1:3000';
    }
    return window.location.origin;
  }
  return 'https://swiftbird.app';
}

const PAYOUT_PLACEHOLDERS: Record<string, string> = {
  paypal: 'creator@example.com (PayPal email)',
  wise: 'Wise email or account tag',
  bank_wire: 'IBAN / SWIFT / Account number',
  usdt_trc20: 'TRC20 wallet address (manual review)',
};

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
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [authErr, setAuthErr] = useState('');
  const [toast, setToast] = useState('');

  const [overview, setOverview] = useState<AgentOverview | null>(null);
  const [commissions, setCommissions] = useState<CommissionLedger[]>([]);
  const [referrals, setReferrals] = useState<User[]>([]);
  const [withdrawals, setWithdrawals] = useState<WithdrawalRequest[]>([]);

  const [wdAmount, setWdAmount] = useState('50');
  const [wdMethod, setWdMethod] = useState('paypal');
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
      if (ov.min_withdrawal_cents && ov.min_withdrawal_cents > 0) {
        const minVal = (ov.min_withdrawal_cents / 100).toFixed(0);
        setWdAmount((prev) => (Number(prev) < ov.min_withdrawal_cents! / 100 ? minVal : prev));
      }
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Failed to load partner data');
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
        setAuthErr('This account does not have affiliate partner access.');
        return;
      }
      localStorage.setItem('sb_agent_api', apiBase);
      localStorage.setItem('sb_agent_token', res.token);
      setToken(res.token);
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : 'Sign-in failed');
    }
  }

  async function handleWithdraw(e: React.FormEvent) {
    e.preventDefault();
    try {
      const cents = Math.round(Number(wdAmount) * 100);
      await client.requestWithdrawal(cents, wdMethod, wdAccount);
      setWdAccount('');
      notify('Payout request submitted for finance review.');
      await loadAll();
    } catch (err) {
      notify(err instanceof Error ? err.message : 'Payout request failed');
    }
  }

  if (!token) {
    return (
      <div className="login-shell">
        <form className="login-card" onSubmit={handleLogin}>
          <div className="brand-row">
            <img src="./logo.svg" alt="SwiftBird" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
            <div>
              <div style={{ fontWeight: 700, fontSize: 17 }}>SwiftBird Partner Portal</div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>Affiliate tracking &amp; payouts</div>
            </div>
          </div>
          <div className="field">
            <label>Control Plane API URL</label>
            <input value={apiBase} onChange={(e) => setApiBase(e.target.value)} required />
          </div>
          <div className="field">
            <label>Partner Email</label>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="partner@yourdomain.com" required />
          </div>
          <div className="field">
            <label>Password</label>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required />
          </div>
          {authErr && <div style={{ color: '#fca5a5', fontSize: 13, marginBottom: 12 }}>{authErr}</div>}
          <button className="btn btn-primary" style={{ width: '100%', padding: '11px 14px' }}>
            Sign In
          </button>
        </form>
      </div>
    );
  }

  const currency = overview?.currency || 'USD';
  const minWithdrawalCents = overview?.min_withdrawal_cents ?? 5000;
  const minWithdrawalMajor = minWithdrawalCents / 100;
  const holdDays = overview?.hold_days ?? 35;
  const promoUrl = `${resolvePortalBase()}/?ref=${encodeURIComponent(overview?.profile.channel_code || '')}`;

  return (
    <div style={{ maxWidth: 1180, margin: '0 auto', padding: '24px 20px' }}>
      <div className="topbar">
        <div className="brand-row" style={{ marginBottom: 0 }}>
          <img src="./logo.svg" alt="SwiftBird" width={36} height={36} style={{ borderRadius: 9, flexShrink: 0 }} />
          <div>
            <div style={{ fontWeight: 700, fontSize: 18 }}>SwiftBird · Partner Portal</div>
            <div style={{ fontSize: 12, color: 'var(--muted)' }}>
              Partner Code: {overview?.profile.channel_code} · Commission: {((overview?.profile.commission_rate_bps || 0) / 100).toFixed(1)}% · Hold: T+{holdDays}d
            </div>
          </div>
        </div>
        <div style={{ display: 'flex', gap: 10 }}>
          <button className="btn" onClick={() => void loadAll()}>
            <RefreshCw size={14} /> Refresh
          </button>
          <button
            className="btn"
            onClick={() => {
              localStorage.removeItem('sb_agent_token');
              setToken(null);
            }}
          >
            <LogOut size={14} /> Sign Out
          </button>
        </div>
      </div>

      {overview && (
        <>
          <div className="card" style={{ marginBottom: 16, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
            <div>
              <div style={{ fontSize: 12, color: 'var(--muted)' }}>Your Referral Link (60-day attribution window)</div>
              <div className="mono" style={{ marginTop: 4, color: 'var(--accent)', fontSize: 14 }}>{promoUrl}</div>
            </div>
            <button
              className="btn btn-primary"
              onClick={() => {
                void navigator.clipboard.writeText(promoUrl);
                notify('Referral link copied');
              }}
            >
              <Copy size={14} /> Copy Link
            </button>
          </div>

          <div className="kpi-grid">
            <div className="card">
              <div className="kpi-label"><Users size={13} /> Signups / Paid Conversions</div>
              <div className="kpi-value">{overview.total_referrals} / {overview.paid_referrals}</div>
              <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 4 }}>
                Conversion {overview.conversion_rate_pct.toFixed(1)}%
              </div>
            </div>
            <div className="card">
              <div className="kpi-label"><Wallet size={13} /> Available Balance</div>
              <div className="kpi-value" style={{ color: 'var(--ok)' }}>{formatMoney(overview.available_cents, currency)}</div>
            </div>
            <div className="card">
              <div className="kpi-label"><TrendingUp size={13} /> Pending Hold (T+{holdDays}d)</div>
              <div className="kpi-value" style={{ color: 'var(--warn)' }}>{formatMoney(overview.frozen_cents, currency)}</div>
            </div>
            <div className="card">
              <div className="kpi-label">Paid Out / Chargebacks</div>
              <div className="kpi-value">{formatMoney(overview.withdrawn_cents, currency)}</div>
              <div style={{ fontSize: 12, color: '#fca5a5', marginTop: 4 }}>
                Clawed back {formatMoney(overview.clawed_back_cents, currency)}
              </div>
            </div>
          </div>
        </>
      )}

      <div className="card" style={{ marginBottom: 16 }}>
        <h3 style={{ marginTop: 0, fontSize: 15 }}>Request Payout (Minimum {formatMoney(minWithdrawalCents, currency)})</h3>
        <form className="inline-form" onSubmit={handleWithdraw}>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>Amount ({currency})</label>
            <input
              type="number"
              min={minWithdrawalMajor}
              step="0.01"
              value={wdAmount}
              onChange={(e) => setWdAmount(e.target.value)}
              style={{ width: 130 }}
              required
            />
          </div>
          <div className="field" style={{ marginBottom: 0 }}>
            <label>Payout Method</label>
            <select value={wdMethod} onChange={(e) => setWdMethod(e.target.value)}>
              <option value="paypal">PayPal</option>
              <option value="wise">Wise</option>
              <option value="bank_wire">Bank Wire (SWIFT/IBAN)</option>
              <option value="usdt_trc20">USDT (TRC20)</option>
            </select>
          </div>
          <div className="field" style={{ marginBottom: 0, flex: 1 }}>
            <label>Payout Account</label>
            <input
              value={wdAccount}
              onChange={(e) => setWdAccount(e.target.value)}
              placeholder={PAYOUT_PLACEHOLDERS[wdMethod] || 'Enter payout account details'}
              required
            />
          </div>
          <button type="submit" className="btn btn-primary">Submit Payout</button>
        </form>

        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>ID</th>
                <th>Amount</th>
                <th>Method &amp; Account</th>
                <th>Status</th>
                <th>Note</th>
              </tr>
            </thead>
            <tbody>
              {withdrawals.length === 0 ? (
                <tr><td colSpan={5} style={{ color: 'var(--muted)' }}>No payout requests yet.</td></tr>
              ) : (
                withdrawals.map((w) => (
                  <tr key={w.id}>
                    <td>#{w.id}</td>
                    <td><strong>{formatMoney(w.amount_cents, currency)}</strong></td>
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
          <h3 style={{ marginTop: 0, fontSize: 15 }}>Commission Ledger ({commissions.length})</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Tier</th>
                  <th>Order</th>
                  <th>Rate</th>
                  <th>Amount</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {commissions.length === 0 ? (
                  <tr><td colSpan={5} style={{ color: 'var(--muted)' }}>No commissions recorded yet.</td></tr>
                ) : (
                  commissions.map((c) => (
                    <tr key={c.id}>
                      <td>L{c.level}</td>
                      <td>#{c.order_id}</td>
                      <td>{(c.rate_bps / 100).toFixed(1)}%</td>
                      <td><strong>{formatMoney(c.amount_cents, c.currency || currency)}</strong></td>
                      <td>
                        <span className={`badge ${c.status === 'available' || c.status === 'withdrawn' ? 'badge-ok' : c.status === 'clawed_back' ? 'badge-danger' : 'badge-warn'}`}>
                          {c.status}
                        </span>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="card">
          <h3 style={{ marginTop: 0, fontSize: 15 }}>Referred Signups ({referrals.length})</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>User ID</th>
                  <th>Account</th>
                  <th>Plan</th>
                  <th>Joined</th>
                </tr>
              </thead>
              <tbody>
                {referrals.length === 0 ? (
                  <tr><td colSpan={4} style={{ color: 'var(--muted)' }}>No referred signups yet.</td></tr>
                ) : (
                  referrals.map((u) => (
                    <tr key={u.id}>
                      <td>#{u.id}</td>
                      <td>{u.email || `Guest:${u.guest_device_id}`}</td>
                      <td>{u.subscription?.plan_name || '-'}</td>
                      <td>{new Date(u.created_at).toLocaleDateString()}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}
