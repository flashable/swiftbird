'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Order, User, UserDevice } from '@swiftbird/shared-types';
import { formatMoney, type Locale } from '../../lib/i18n';
import { usePortalLocale } from '../../lib/useLocale';
import { SiteHeader } from '../../components/SiteHeader';
import { SiteFooter } from '../../components/SiteFooter';
import { PlatformIcon, ShieldIcon } from '../../components/Icons';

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

const ACCOUNT_TITLE: Record<Locale, string> = {
  zh: '账号与订阅管理 — 飞羽加速 SwiftBird',
  en: 'Account & Billing — SwiftBird',
};

const COPY = {
  zh: {
    subtitle: '账号中心',
    navHome: '首页',
    navDownloads: '客户端下载',
    navCheckout: '套餐方案',
    signOut: '退出登录',
    loginTitle: '管理你的订阅',
    loginLead: '使用你的 SwiftBird 账号邮箱登录，查看账单、管理设备或取消自动续费。',
    emailPlaceholder: 'you@example.com',
    passwordPlaceholder: '密码',
    signingIn: '登录中…',
    signInBtn: '登录',
    freeTrial: '体验方案',
    statusLabel: '状态',
    endsOn: (d: string) => `到期时间 ${d}`,
    devicesCount: (n: number) => `${n} 台设备`,
    autoRenewOn: '已开启 Stripe 自动续费',
    autoRenewOff: '已关闭自动续费 · 当前周期内可继续使用',
    activeSub: '订阅有效',
    manageBilling: '管理账单 / 取消续费',
    opening: '打开中…',
    upgradeRenew: '升级 / 续费',
    usageTitle: '本月流量使用',
    noPortalHint: '完成 Stripe 订阅支付后即可在此自助管理账单或取消自动续费。如需 30 天内退款，请发邮件至 support@swiftbird.app 并附上订单号。',
    ordersTitle: '订单与账单记录',
    noOrders: '暂无订单记录。',
    colOrder: '订单号',
    colChannel: '渠道',
    colAmount: '金额',
    colStatus: '状态',
    colDate: '日期',
    devicesTitle: '已登录设备',
    noDevices: '暂无已注册设备。',
    deviceActive: '在线 / 有效',
    deviceRevoked: '已下线',
    signOutDevice: '下线此设备',
    removing: '处理中…',
    trustPrefix: '查看',
    refundLink: '30 天退款政策',
    trustMid: '与',
    privacyLink: '隐私政策',
    trustSuffix: '。',
    sessionExpired: '登录已过期，请重新登录。',
    invalidCreds: '邮箱或密码错误',
    portalError: '无法打开账单门户',
    noPortalUrl: '未返回账单门户地址',
    kickError: '设备下线失败',
    statusMap: {
      active: '有效',
      trial: '体验',
      expired: '已过期',
      suspended: '已暂停',
      pending: '待支付',
      paid: '已支付',
      provisioned: '已开通',
      refunded: '已退款',
      disputed: '争议中',
    } as Record<string, string>,
  },
  en: {
    subtitle: 'Account',
    navHome: 'Home',
    navDownloads: 'Downloads',
    navCheckout: 'Plans',
    signOut: 'Sign Out',
    loginTitle: 'Manage Subscription',
    loginLead: 'Sign in with your SwiftBird account email to view invoices, manage devices, or cancel auto-renewal.',
    emailPlaceholder: 'you@example.com',
    passwordPlaceholder: 'Password',
    signingIn: 'Signing in…',
    signInBtn: 'Sign In',
    freeTrial: 'Free Trial',
    statusLabel: 'Status',
    endsOn: (d: string) => `Ends ${d}`,
    devicesCount: (n: number) => `${n} devices`,
    autoRenewOn: 'Auto-renewal active via Stripe',
    autoRenewOff: 'Auto-renewal off · Access remains until period end',
    activeSub: 'Active subscription',
    manageBilling: 'Manage Billing / Cancel',
    opening: 'Opening…',
    upgradeRenew: 'Upgrade / Renew',
    usageTitle: 'Monthly Data Usage',
    noPortalHint: 'Auto-renewal is managed through Stripe Billing Portal once linked to a Stripe checkout. For refund requests within 30 days, email support@swiftbird.app with your order number.',
    ordersTitle: 'Orders & Invoices',
    noOrders: 'No orders yet.',
    colOrder: 'Order',
    colChannel: 'Channel',
    colAmount: 'Amount',
    colStatus: 'Status',
    colDate: 'Date',
    devicesTitle: 'Devices',
    noDevices: 'No devices registered yet.',
    deviceActive: 'Active',
    deviceRevoked: 'Disconnected',
    signOutDevice: 'Sign Out Device',
    removing: 'Removing…',
    trustPrefix: 'See our',
    refundLink: '30-day refund policy',
    trustMid: 'and',
    privacyLink: 'Privacy Policy',
    trustSuffix: '.',
    sessionExpired: 'Session expired. Please sign in again.',
    invalidCreds: 'Invalid email or password',
    portalError: 'Could not open billing portal',
    noPortalUrl: 'Billing portal URL was not returned.',
    kickError: 'Failed to disconnect device',
    statusMap: {
      active: 'Active',
      trial: 'Trial',
      expired: 'Expired',
      suspended: 'Suspended',
      pending: 'Pending',
      paid: 'Paid',
      provisioned: 'Active',
      refunded: 'Refunded',
      disputed: 'Disputed',
    } as Record<string, string>,
  },
} as const;

function formatBytesGB(bytes: number): string {
  if (!bytes || bytes <= 0) return '0.0 GB';
  return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

function orderStatusClass(status: string): string {
  if (status === 'provisioned' || status === 'paid' || status === 'active') return 'ok';
  if (status === 'pending' || status === 'trial') return 'warn';
  if (status === 'refunded' || status === 'disputed' || status === 'expired') return 'danger';
  return '';
}

function normalizePlatformIcon(raw: string): 'windows' | 'macos' | 'android' | 'ios' | 'harmony' {
  const s = (raw || '').toLowerCase();
  if (s.includes('mac') || s.includes('darwin')) return 'macos';
  if (s.includes('android')) return 'android';
  if (s.includes('ios') || s.includes('iphone') || s.includes('ipad')) return 'ios';
  if (s.includes('harmony')) return 'harmony';
  return 'windows';
}

export default function AccountPage() {
  const { locale, setLocale } = usePortalLocale(ACCOUNT_TITLE);
  const t = COPY[locale];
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
      setError(e instanceof Error ? e.message : t.sessionExpired);
    } finally {
      setLoading(false);
    }
  }, [client, t.sessionExpired]);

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
      setError(err instanceof Error ? err.message : t.invalidCreds);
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
      setError(t.noPortalUrl);
    } catch (err) {
      setError(err instanceof Error ? err.message : t.portalError);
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
      setError(err instanceof Error ? err.message : t.kickError);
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
  const formattedExpire = sub?.expire_at
    ? new Date(sub.expire_at).toLocaleDateString(locale === 'zh' ? 'zh-CN' : 'en-US', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
      })
    : '';

  return (
    <>
      <SiteHeader
        locale={locale}
        onLocaleChange={setLocale}
        subtitle={t.subtitle}
        navItems={[
          { href: '/', label: t.navHome },
          { href: '/#download', label: t.navDownloads },
          { href: '/checkout', label: t.navCheckout },
        ]}
        onSignOut={user ? handleSignOut : undefined}
        signOutLabel={user ? t.signOut : undefined}
        ctaHref={!user ? '/checkout' : undefined}
        ctaLabel={!user ? t.navCheckout : undefined}
      />

      <main className="subpage-main">
        <div className="wrap subpage-narrow">
          {!token || !user ? (
            <div className="card subpage-card" style={{ maxWidth: 440, margin: '28px auto' }}>
              <h1 className="subpage-title" style={{ fontSize: 24, marginBottom: 8 }}>{t.loginTitle}</h1>
              <p style={{ margin: '0 0 20px', fontSize: 14, color: 'var(--muted)', lineHeight: 1.6 }}>
                {t.loginLead}
              </p>
              <form onSubmit={handleLogin} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <input
                  type="email"
                  required
                  className="input-field"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder={t.emailPlaceholder}
                />
                <input
                  type="password"
                  required
                  className="input-field"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder={t.passwordPlaceholder}
                />
                {error && <div className="alert alert-error">{error}</div>}
                <button type="submit" className="btn btn-primary btn-full" disabled={authBusy || loading}>
                  {authBusy || loading ? t.signingIn : t.signInBtn}
                </button>
              </form>
            </div>
          ) : (
            <div className="account-stack">
              <div className="card account-hero-card">
                <div>
                  <div style={{ fontSize: 12, color: 'var(--muted)', letterSpacing: '0.03em' }}>
                    {user.email}
                  </div>
                  <h1 className="subpage-title" style={{ fontSize: 26, margin: '4px 0 8px' }}>
                    {sub?.plan_name || t.freeTrial}
                  </h1>
                  <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                    {t.statusLabel}:{' '}
                    <strong style={{ color: sub?.status === 'active' ? 'var(--ok-text)' : 'var(--text)' }}>
                      {t.statusMap[sub?.status || ''] || sub?.status || '—'}
                    </strong>
                    {formattedExpire ? ` · ${t.endsOn(formattedExpire)}` : ''}
                    {sub?.max_devices ? ` · ${t.devicesCount(sub.max_devices)}` : ''}
                  </div>
                  {sub?.status === 'active' && (
                    <div style={{ marginTop: 10 }}>
                      <span className={`status-pill ${sub.cancel_at_period_end ? 'warn' : 'ok'}`}>
                        <span className="badge-dot" aria-hidden="true" />
                        <span>
                          {sub.cancel_at_period_end
                            ? t.autoRenewOff
                            : hasPortal
                              ? t.autoRenewOn
                              : t.activeSub}
                        </span>
                      </span>
                    </div>
                  )}
                </div>
                <div>
                  {hasPortal ? (
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={portalBusy}
                      onClick={() => void handleOpenBillingPortal()}
                    >
                      {portalBusy ? t.opening : t.manageBilling}
                    </button>
                  ) : (
                    <Link href="/checkout" className="btn btn-primary">
                      {t.upgradeRenew}
                    </Link>
                  )}
                </div>
              </div>

              {sub && (
                <div className="card subpage-card" style={{ padding: '22px 26px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, marginBottom: 10 }}>
                    <span style={{ fontWeight: 600 }}>{t.usageTitle}</span>
                    <span className="mono" style={{ color: 'var(--muted)' }}>
                      {formatBytesGB(sub.traffic_used_bytes)} / {formatBytesGB(sub.traffic_quota_bytes)} ({usedPct}%)
                    </span>
                  </div>
                  <div className="progress-track">
                    <div className="progress-fill" style={{ width: `${usedPct}%` }} />
                  </div>
                  {!hasPortal && (
                    <p style={{ margin: '12px 0 0', fontSize: 12, color: 'var(--subtle)', lineHeight: 1.55 }}>
                      {t.noPortalHint}
                    </p>
                  )}
                </div>
              )}

              {error && <div className="alert alert-error">{error}</div>}

              <div className="card subpage-card" style={{ padding: '22px 26px' }}>
                <h2 style={{ margin: '0 0 14px', fontSize: 17 }}>{t.ordersTitle}</h2>
                {orders.length === 0 ? (
                  <p style={{ margin: 0, fontSize: 13, color: 'var(--muted)' }}>{t.noOrders}</p>
                ) : (
                  <div className="table-scroll">
                    <table className="data-table">
                      <thead>
                        <tr>
                          <th>{t.colOrder}</th>
                          <th>{t.colChannel}</th>
                          <th>{t.colAmount}</th>
                          <th>{t.colStatus}</th>
                          <th>{t.colDate}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {orders.map((o) => (
                          <tr key={o.id}>
                            <td className="mono">{o.order_no}</td>
                            <td>{o.channel}</td>
                            <td>{formatMoney(o.amount_cents, o.currency, locale, 2)}</td>
                            <td>
                              <span className={`status-pill ${orderStatusClass(o.status)}`}>
                                {t.statusMap[o.status] || o.status}
                              </span>
                            </td>
                            <td style={{ color: 'var(--muted)' }}>
                              {new Date(o.created_at).toLocaleDateString(locale === 'zh' ? 'zh-CN' : 'en-US')}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>

              <div className="card subpage-card" style={{ padding: '22px 26px' }}>
                <h2 style={{ margin: '0 0 14px', fontSize: 17 }}>{t.devicesTitle}</h2>
                {devices.length === 0 ? (
                  <p style={{ margin: 0, fontSize: 13, color: 'var(--muted)' }}>{t.noDevices}</p>
                ) : (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    {devices.map((d) => (
                      <div key={d.id} className="device-row">
                        <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                          <span className="platform-icon-box" style={{ width: 36, height: 36, borderRadius: 9 }}>
                            <PlatformIcon platform={normalizePlatformIcon(d.platform)} size={18} />
                          </span>
                          <div>
                            <div style={{ fontWeight: 600, fontSize: 14 }}>
                              {d.device_name || d.platform}{' '}
                              <span style={{ color: 'var(--muted)', fontWeight: 400 }}>({d.platform})</span>
                            </div>
                            <div className="mono" style={{ fontSize: 12, color: 'var(--subtle)', marginTop: 2 }}>
                              {d.device_uid.slice(0, 12)}… · {d.revoked ? t.deviceRevoked : t.deviceActive}
                            </div>
                          </div>
                        </div>
                        {!d.revoked && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={kickingUid === d.device_uid}
                            onClick={() => void handleKickDevice(d.device_uid)}
                          >
                            {kickingUid === d.device_uid ? t.removing : t.signOutDevice}
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="trust-note">
                <ShieldIcon size={15} />
                <span>
                  {t.trustPrefix}{' '}
                  <Link href="/refund">{t.refundLink}</Link> {t.trustMid}{' '}
                  <Link href="/privacy">{t.privacyLink}</Link>
                  {t.trustSuffix}
                </span>
              </div>
            </div>
          )}
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
