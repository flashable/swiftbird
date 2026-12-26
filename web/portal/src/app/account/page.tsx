'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Order, User, UserDevice } from '@swiftbird/shared-types';
import { formatMoney } from '../../lib/i18n';
import { ShieldIcon } from '../../components/Icons';

function resolveApiBase(): string {
  const configured = (process.env.NEXT_PUBLIC_API_BASE || '').trim();
  if (configured) return configured;
  if (
    typeof window !== 'undefined' &&
    (window.location.hostname === '127.0.0.1' || window.location.hostname === 'localhost') &&
    window.location.port === '3000'
  ) {
    return 'http://127.0.0.1:8088';
  }
  return '';
}

const TOKEN_STORAGE_KEY = 'sb_portal_user_token';

function formatBytesGB(bytes: number): string {
  if (!bytes || bytes <= 0) return '0.0 GB';
  return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

export default function AccountPage() {
  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [hasPortal, setHasPortal] = useState(false);
  const [orders, setOrders] = useState<Order[]>([]);
  const [devices, setDevices] = useState<UserDevice[]>([]);

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [authBusy, setAuthBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [portalBusy, setPortalBusy] = useState(false);
  const [kickingUid, setKickingUid] = useState<string | null>(null);
  const [error, setError] = useState('');

  const loadAccount = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [meRes, ordRes, devRes] = await Promise.all([
        client.getMe(),
        client.listMyOrders(),
        client.listMyDevices(),
      ]);
      setUser(meRes.user);
      setHasPortal(Boolean(meRes.has_billing_portal));
      setOrders(Array.isArray(ordRes.orders) ? ordRes.orders : []);
      setDevices(Array.isArray(devRes.devices) ? devRes.devices : []);
    } catch (e) {
      if (typeof window !== 'undefined') window.localStorage.removeItem(TOKEN_STORAGE_KEY);
      client.setToken(null);
      setToken(null);
      setUser(null);
      setError(e instanceof Error ? e.message : 'Session expired. Please sign in again.');
    } finally {
      setLoading(false);
    }
  }, [client]);

  useEffect(() => {
    const saved = typeof window !== 'undefined' ? window.localStorage.getItem(TOKEN_STORAGE_KEY) : null;
    if (!saved) {
      setLoading(false);
      return;
    }
    client.setToken(saved);
    setToken(saved);
    void loadAccount();
  }, [client, loadAccount]);

  async function handleLogin(e: React.FormEvent) {
    e.preventDefault();
    setAuthBusy(true);
    setError('');
    try {
      const res = await client.login(email.trim(), password);
      window.localStorage.setItem(TOKEN_STORAGE_KEY, res.token);
      client.setToken(res.token);
      setToken(res.token);
      setPassword('');
      await loadAccount();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Invalid email or password');
    } finally {
      setAuthBusy(false);
    }
  }

  async function handleOpenBillingPortal() {
    setPortalBusy(true);
    setError('');
    try {
      const returnUrl = typeof window !== 'undefined' ? `${window.location.origin}/account` : '';
      const res = await client.createBillingPortalSession(returnUrl);
      if (res.url) {
        window.location.href = res.url;
        return;
      }
      setError('Billing portal URL was not returned.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not open billing portal');
    } finally {
      setPortalBusy(false);
    }
  }

  async function handleKickDevice(deviceUid: string) {
    setKickingUid(deviceUid);
    setError('');
    try {
      await client.kickMyDevice(deviceUid);
      setDevices((prev) => prev.map((d) => (d.device_uid === deviceUid ? { ...d, revoked: true } : d)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to disconnect device');
    } finally {
      setKickingUid(null);
    }
  }

  function handleSignOut() {
    if (typeof window !== 'undefined') window.localStorage.removeItem(TOKEN_STORAGE_KEY);
    client.setToken(null);
    setToken(null);
    setUser(null);
    setOrders([]);
    setDevices([]);
    setHasPortal(false);
  }

  const sub = user?.subscription;
  const usedPct =
    sub && sub.traffic_quota_bytes > 0
      ? Math.min(100, Math.round((sub.traffic_used_bytes / sub.traffic_quota_bytes) * 100))
      : 0;

  return (
    <>
      <header className="site-nav scrolled">
        <div className="wrap nav-inner">
          <Link href="/" className="brand" aria-label="SwiftBird Home">
            <img src="/logo.svg" alt="" width={34} height={34} className="brand-logo" />
            <span className="brand-text">
              <span className="brand-title">SwiftBird</span>
              <span className="brand-sub">Account</span>
            </span>
          </Link>
          <div className="nav-actions">
            <Link href="/checkout" className="btn btn-sm">
              Plans
            </Link>
            {user && (
              <button type="button" className="btn btn-sm" onClick={handleSignOut}>
                Sign Out
              </button>
            )}
          </div>
        </div>
      </header>

      <main className="section">
        <div className="wrap" style={{ maxWidth: 880 }}>
          {!token || !user ? (
            <div className="card" style={{ maxWidth: 440, margin: '24px auto', padding: 28 }}>
              <h1 style={{ margin: '0 0 8px', fontSize: 22 }}>Manage Subscription</h1>
              <p style={{ margin: '0 0 18px', fontSize: 14, color: 'var(--muted)' }}>
                Sign in with your SwiftBird account email to view invoices, manage devices, or cancel auto-renewal.
              </p>
              <form onSubmit={handleLogin} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@example.com"
                  style={{
                    padding: '10px 12px',
                    borderRadius: 8,
                    border: '1px solid var(--border)',
                    background: 'var(--bg)',
                    color: 'var(--text)',
                  }}
                />
                <input
                  type="password"
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Password"
                  style={{
                    padding: '10px 12px',
                    borderRadius: 8,
                    border: '1px solid var(--border)',
                    background: 'var(--bg)',
                    color: 'var(--text)',
                  }}
                />
                {error && <div style={{ fontSize: 13, color: '#fca5a5' }}>{error}</div>}
                <button type="submit" className="btn btn-primary btn-full" disabled={authBusy || loading}>
                  {authBusy || loading ? 'Signing in…' : 'Sign In'}
                </button>
              </form>
            </div>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
              <div className="card" style={{ padding: 24, display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: 16 }}>
                <div>
                  <div style={{ fontSize: 12, color: 'var(--muted)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                    {user.email}
                  </div>
                  <h1 style={{ margin: '4px 0 6px', fontSize: 24 }}>
                    {sub?.plan_name || 'Free Trial'}
                  </h1>
                  <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                    Status: <strong style={{ color: sub?.status === 'active' ? 'var(--ok-text)' : 'var(--text)' }}>{sub?.status || 'none'}</strong>
                    {sub?.expire_at ? ` · Ends ${new Date(sub.expire_at).toLocaleDateString('en-US', { year: 'numeric', month: 'short', day: 'numeric' })}` : ''}
                    {sub?.max_devices ? ` · ${sub.max_devices} devices` : ''}
                  </div>
                </div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
                  {hasPortal ? (
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={portalBusy}
                      onClick={() => void handleOpenBillingPortal()}
                    >
                      {portalBusy ? 'Opening…' : 'Manage Billing / Cancel'}
                    </button>
                  ) : (
                    <Link href="/checkout" className="btn btn-primary">
                      Upgrade / Renew
                    </Link>
                  )}
                </div>
              </div>

              {sub && (
                <div className="card" style={{ padding: 20 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, marginBottom: 8 }}>
                    <span style={{ fontWeight: 600 }}>Monthly Data Usage</span>
                    <span className="mono" style={{ color: 'var(--muted)' }}>
                      {formatBytesGB(sub.traffic_used_bytes)} / {formatBytesGB(sub.traffic_quota_bytes)} ({usedPct}%)
                    </span>
                  </div>
                  <div style={{ height: 8, borderRadius: 999, background: 'var(--border)', overflow: 'hidden' }}>
                    <div style={{ width: `${usedPct}%`, height: '100%', background: 'var(--accent)', transition: 'width 0.25s ease' }} />
                  </div>
                  {!hasPortal && (
                    <p style={{ margin: '12px 0 0', fontSize: 12, color: 'var(--subtle)' }}>
                      Auto-renewal is managed through Stripe Billing Portal once linked to a Stripe checkout. For refund requests within 30 days, email support@swiftbird.app with your order number.
                    </p>
                  )}
                </div>
              )}

              {error && <div className="card" style={{ padding: 14, color: '#fca5a5', fontSize: 13 }}>{error}</div>}

              <div className="card" style={{ padding: 20 }}>
                <h2 style={{ margin: '0 0 12px', fontSize: 17 }}>Orders &amp; Invoices</h2>
                {orders.length === 0 ? (
                  <p style={{ margin: 0, fontSize: 13, color: 'var(--muted)' }}>No orders yet.</p>
                ) : (
                  <div style={{ overflowX: 'auto' }}>
                    <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
                      <thead>
                        <tr style={{ textAlign: 'left', color: 'var(--muted)', borderBottom: '1px solid var(--border)' }}>
                          <th style={{ padding: '8px 6px' }}>Order</th>
                          <th style={{ padding: '8px 6px' }}>Channel</th>
                          <th style={{ padding: '8px 6px' }}>Amount</th>
                          <th style={{ padding: '8px 6px' }}>Status</th>
                          <th style={{ padding: '8px 6px' }}>Date</th>
                        </tr>
                      </thead>
                      <tbody>
                        {orders.map((o) => (
                          <tr key={o.id} style={{ borderBottom: '1px solid var(--border)' }}>
                            <td className="mono" style={{ padding: '10px 6px' }}>{o.order_no}</td>
                            <td style={{ padding: '10px 6px' }}>{o.channel}</td>
                            <td style={{ padding: '10px 6px' }}>{formatMoney(o.amount_cents, o.currency, 'en', 2)}</td>
                            <td style={{ padding: '10px 6px' }}>{o.status}</td>
                            <td style={{ padding: '10px 6px', color: 'var(--muted)' }}>
                              {new Date(o.created_at).toLocaleDateString('en-US')}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>

              <div className="card" style={{ padding: 20 }}>
                <h2 style={{ margin: '0 0 12px', fontSize: 17 }}>Devices</h2>
                {devices.length === 0 ? (
                  <p style={{ margin: 0, fontSize: 13, color: 'var(--muted)' }}>No devices registered yet.</p>
                ) : (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    {devices.map((d) => (
                      <div
                        key={d.id}
                        style={{
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          gap: 12,
                          padding: '10px 12px',
                          borderRadius: 8,
                          border: '1px solid var(--border)',
                        }}
                      >
                        <div>
                          <div style={{ fontWeight: 600, fontSize: 14 }}>
                            {d.device_name || d.platform} <span style={{ color: 'var(--muted)', fontWeight: 400 }}>({d.platform})</span>
                          </div>
                          <div className="mono" style={{ fontSize: 12, color: 'var(--subtle)' }}>
                            {d.device_uid.slice(0, 12)}… · {d.revoked ? 'Disconnected' : 'Active'}
                          </div>
                        </div>
                        {!d.revoked && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={kickingUid === d.device_uid}
                            onClick={() => void handleKickDevice(d.device_uid)}
                          >
                            {kickingUid === d.device_uid ? 'Removing…' : 'Sign Out Device'}
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--subtle)' }}>
                <ShieldIcon size={14} />
                <span>
                  See our <Link href="/refund" style={{ color: 'var(--accent)' }}>30-day refund policy</Link> and{' '}
                  <Link href="/privacy" style={{ color: 'var(--accent)' }}>Privacy Policy</Link>.
                </span>
              </div>
            </div>
          )}
        </div>
      </main>
    </>
  );
}
