'use client';

import { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Order, Plan, PublicPaymentMethod, User } from '@swiftbird/shared-types';
import { captureReferralFromURL, getStoredReferral } from '../../lib/referral';
import { formatMoney, localizePlan, type Locale } from '../../lib/i18n';
import { usePortalLocale } from '../../lib/useLocale';
import { SiteHeader } from '../../components/SiteHeader';
import { SiteFooter } from '../../components/SiteFooter';
import { CheckIcon, ShieldIcon } from '../../components/Icons';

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

const CHECKOUT_TITLE: Record<Locale, string> = {
  zh: '开通订阅 — 飞羽加速 SwiftBird',
  en: 'Checkout — SwiftBird',
};

const COPY = {
  zh: {
    subtitle: '安全收银台',
    navHome: '首页',
    navDownloads: '客户端下载',
    navAccount: '我的账号',
    navCta: '下载客户端',
    loading: '正在加载套餐方案…',
    loadingPlansFallback: '暂无法连接套餐服务，请稍后重试。',
    title: '选择你的方案',
    lead: '首次直购享受 30 天无理由退款保障。',
    refApplied: (code: string) => `已应用合作渠道邀请码：${code}`,
    noPlans: '暂无可用套餐',
    planMeta: (days: number, devices: number) => `${days} 天 · ${devices} 台设备同时在线`,
    billingPref: '扣费方式',
    autoRenew: '自动续费订阅',
    oneTime: '单次购买',
    promoLabel: '优惠码 / 达人专属码',
    promoPlaceholder: '例如 CREATOR15',
    applyBtn: '应用',
    discountApplied: (amt: string) => `已抵扣：-${amt}`,
    invalidPromo: '优惠码无效或已过期',
    payMethod: '支付方式',
    methodStripe: '国际银行卡 (Stripe)',
    methodSandbox: '沙盒测试支付',
    createAccount: '注册账号',
    signIn: '登录账号',
    emailPlaceholder: 'you@example.com',
    passwordPlaceholder: '密码（至少 6 位）',
    authBusy: '处理中…',
    continueBtn: '注册并继续',
    signInBtn: '登录并继续',
    accountLabel: '当前账号',
    switchAccount: '切换账号',
    summaryTitle: '订单明细',
    promoRow: (code: string) => `优惠 (${code})`,
    totalDue: '应付金额',
    sandboxReady: '沙盒订单已创建：',
    sandboxConfirm: '确认沙盒支付',
    checkoutDisabled: '暂未开启在线支付渠道',
    redirecting: '正在跳转收银台…',
    subscribeBtn: '安全订阅',
    proceedBtn: '前往支付',
    trustPrefix: '享受',
    refundLink: '30 天退款保障',
    trustMid: '与',
    termsLink: '服务条款',
    trustSuffix: '保护。',
    paidTitle: '支付已确认',
    paidDesc: (orderNo?: string) =>
      `你的 SwiftBird 订阅已生效${orderNo ? `（订单号 ${orderNo}）` : ''}。使用同一邮箱登录客户端即可立即连接。`,
    downloadApps: '下载客户端',
    manageSub: '管理订阅',
    fallbackCheckoutErr: '支付发起失败，请稍后重试。',
    noCheckoutUrl: '支付渠道未返回收银台地址。',
    authFail: '登录或注册失败，请检查邮箱和密码。',
    suspense: '正在加载收银台…',
  },
  en: {
    subtitle: 'Secure Checkout',
    navHome: 'Home',
    navDownloads: 'Downloads',
    navAccount: 'Account',
    navCta: 'Download App',
    loading: 'Loading plans…',
    loadingPlansFallback: 'Unable to load plans right now.',
    title: 'Choose your plan',
    lead: '30-day money-back guarantee on first-time direct purchases.',
    refApplied: (code: string) => `Partner referral applied: ${code}`,
    noPlans: 'No plans available right now.',
    planMeta: (days: number, devices: number) => `${days} days · ${devices} devices online`,
    billingPref: 'Billing preference',
    autoRenew: 'Auto-renewing subscription',
    oneTime: 'One-time payment',
    promoLabel: 'Promo / Creator code',
    promoPlaceholder: 'e.g. CREATOR15',
    applyBtn: 'Apply',
    discountApplied: (amt: string) => `Discount applied: -${amt}`,
    invalidPromo: 'Invalid promo code',
    payMethod: 'Payment method',
    methodStripe: 'Card (Stripe)',
    methodSandbox: 'Sandbox Test',
    createAccount: 'Create account',
    signIn: 'Sign in',
    emailPlaceholder: 'you@example.com',
    passwordPlaceholder: 'Password (min 6 characters)',
    authBusy: 'Please wait…',
    continueBtn: 'Continue',
    signInBtn: 'Sign In',
    accountLabel: 'Account',
    switchAccount: 'Switch',
    summaryTitle: 'Order Summary',
    promoRow: (code: string) => `Promo (${code})`,
    totalDue: 'Total due',
    sandboxReady: 'Sandbox order ready:',
    sandboxConfirm: 'Confirm Sandbox Payment',
    checkoutDisabled: 'Checkout not enabled yet',
    redirecting: 'Redirecting…',
    subscribeBtn: 'Subscribe Securely',
    proceedBtn: 'Proceed to Payment',
    trustPrefix: 'Covered by our',
    refundLink: '30-day refund policy',
    trustMid: '&',
    termsLink: 'Terms',
    trustSuffix: '.',
    paidTitle: 'Payment Confirmed',
    paidDesc: (orderNo?: string) =>
      `Your SwiftBird subscription is active${orderNo ? ` (Order ${orderNo})` : ''}. Sign in inside the app with the same email to connect immediately.`,
    downloadApps: 'Download Client Apps',
    manageSub: 'Manage Subscription',
    fallbackCheckoutErr: 'Failed to start checkout',
    noCheckoutUrl: 'Payment provider did not return a checkout URL.',
    authFail: 'Authentication failed',
    suspense: 'Loading checkout…',
  },
} as const;

function CheckoutInner() {
  const searchParams = useSearchParams();
  const { locale, setLocale } = usePortalLocale(CHECKOUT_TITLE);
  const t = COPY[locale];
  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);

  const [plans, setPlans] = useState<Plan[]>([]);
  const [methods, setMethods] = useState<PublicPaymentMethod[]>([]);
  const [selectedPlanId, setSelectedPlanId] = useState<number | null>(null);
  const [selectedChannel, setSelectedChannel] = useState<string>('stripe');
  const [billingMode, setBillingMode] = useState<'subscription' | 'web'>('subscription');

  const [refCode, setRefCode] = useState<string | null>(null);
  const [couponCode, setCouponCode] = useState('');
  const [couponInfo, setCouponInfo] = useState<{ discount_cents: number; final_cents: number } | null>(null);
  const [couponErr, setCouponErr] = useState('');

  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<User | null>(null);
  const [authMode, setAuthMode] = useState<'register' | 'login'>('register');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [authErr, setAuthErr] = useState('');
  const [authBusy, setAuthBusy] = useState(false);

  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const [sandboxOrder, setSandboxOrder] = useState<Order | null>(null);
  const [orderStatus, setOrderStatus] = useState<Order | null>(null);

  const returnStatus = searchParams.get('status');
  const returnOrderNo = searchParams.get('order');

  useEffect(() => {
    const captured = captureReferralFromURL() || getStoredReferral();
    if (captured) setRefCode(captured);

    const savedTok = typeof window !== 'undefined' ? window.localStorage.getItem(TOKEN_STORAGE_KEY) : null;
    if (savedTok) {
      client.setToken(savedTok);
      setToken(savedTok);
      void client
        .getMe()
        .then((res) => setUser(res.user))
        .catch(() => {
          window.localStorage.removeItem(TOKEN_STORAGE_KEY);
          client.setToken(null);
          setToken(null);
        });
    }
  }, [client]);

  useEffect(() => {
    let active = true;
    async function load() {
      setLoading(true);
      try {
        const [planRes, bootRes] = await Promise.all([
          client.listPublicPlans(),
          client.getBootstrap(),
        ]);
        if (!active) return;
        const list = Array.isArray(planRes.plans) ? planRes.plans : [];
        setPlans(list);
        const paramCode = (searchParams.get('plan') || '').toLowerCase();
        const match =
          list.find((p) => p.code.toLowerCase() === paramCode) ||
          list.find((p) => p.code.toLowerCase().includes('year')) ||
          list[0];
        if (match) setSelectedPlanId(match.id);

        const webMethods = (bootRes.payment_methods || []).filter(
          (m) => m.modes.includes('web') || m.modes.includes('subscription') || m.modes.includes('sandbox'),
        );
        setMethods(webMethods);
        if (webMethods.length > 0) {
          const preferred = webMethods.find((m) => m.channel === 'stripe') || webMethods[0];
          setSelectedChannel(preferred.channel);
          if (!preferred.modes.includes('subscription')) {
            setBillingMode('web');
          }
        }
      } catch (e) {
        if (active) setError(e instanceof Error ? e.message : t.loadingPlansFallback);
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [client, searchParams]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!returnOrderNo || !token) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const res = await client.getMyOrder(returnOrderNo);
        if (!cancelled) setOrderStatus(res.order);
      } catch {
        // ignore transient poll errors
      }
    };
    void poll();
    const timer = setInterval(() => void poll(), 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [client, returnOrderNo, token]);

  const selectedPlan = plans.find((p) => p.id === selectedPlanId) || null;
  const activeMethod = methods.find((m) => m.channel === selectedChannel) || null;

  const handleApplyCoupon = useCallback(async () => {
    setCouponErr('');
    setCouponInfo(null);
    if (!selectedPlan || !couponCode.trim()) return;
    try {
      const res = await client.validateCoupon(couponCode.trim(), selectedPlan.id);
      setCouponInfo({ discount_cents: res.discount_cents, final_cents: res.final_cents });
    } catch (e) {
      setCouponErr(e instanceof Error ? e.message : t.invalidPromo);
    }
  }, [client, couponCode, selectedPlan, t.invalidPromo]);

  async function handleAuth(e: React.FormEvent) {
    e.preventDefault();
    setAuthErr('');
    setAuthBusy(true);
    try {
      const res =
        authMode === 'register'
          ? await client.register(email.trim(), password, refCode || '')
          : await client.login(email.trim(), password);
      window.localStorage.setItem(TOKEN_STORAGE_KEY, res.token);
      client.setToken(res.token);
      setToken(res.token);
      setUser(res.user);
    } catch (err) {
      setAuthErr(err instanceof Error ? err.message : t.authFail);
    } finally {
      setAuthBusy(false);
    }
  }

  async function handleCheckout() {
    if (!selectedPlan || !token) return;
    setError('');
    setSubmitting(true);
    try {
      const mode =
        selectedChannel === 'stripe' && activeMethod?.modes.includes('subscription')
          ? billingMode
          : selectedChannel === 'sandbox'
            ? 'sandbox'
            : 'web';
      const res = await client.createOrder(
        selectedPlan.id,
        selectedChannel,
        couponCode.trim(),
        mode,
      );
      if (selectedChannel === 'sandbox') {
        setSandboxOrder(res.order);
        return;
      }
      const nextUrl =
        (typeof res.checkout?.checkout_url === 'string' && res.checkout.checkout_url) ||
        (typeof res.checkout?.pay_url === 'string' && res.checkout.pay_url) ||
        '';
      if (nextUrl) {
        window.location.href = nextUrl;
        return;
      }
      setError(t.noCheckoutUrl);
    } catch (err) {
      setError(err instanceof Error ? err.message : t.fallbackCheckoutErr);
    } finally {
      setSubmitting(false);
    }
  }

  async function handleSandboxConfirm() {
    if (!sandboxOrder) return;
    setSubmitting(true);
    try {
      const res = await client.sandboxPayOrder(sandboxOrder.order_no);
      setOrderStatus(res.order);
      setSandboxOrder(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : t.fallbackCheckoutErr);
    } finally {
      setSubmitting(false);
    }
  }

  const displayPriceCents = couponInfo && selectedPlan ? couponInfo.final_cents : selectedPlan?.price_cents || 0;

  return (
    <>
      <SiteHeader
        locale={locale}
        onLocaleChange={setLocale}
        subtitle={t.subtitle}
        rightText={user?.email || undefined}
        navItems={[
          { href: '/', label: t.navHome },
          { href: '/#download', label: t.navDownloads },
          { href: '/account', label: t.navAccount },
        ]}
        ctaHref="/#download"
        ctaLabel={t.navCta}
      />

      <main className="subpage-main">
        <div className="wrap subpage-wide">
          {returnStatus === 'success' || orderStatus?.status === 'provisioned' ? (
            <div className="card subpage-card" style={{ maxWidth: 640, margin: '20px auto', textAlign: 'center' }}>
              <div
                style={{
                  width: 56,
                  height: 56,
                  borderRadius: '50%',
                  background: 'var(--ok-bg)',
                  border: '1px solid var(--ok-border)',
                  color: 'var(--ok-text)',
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  marginBottom: 16,
                }}
              >
                <CheckIcon size={26} />
              </div>
              <h1 className="subpage-title" style={{ fontSize: 28 }}>{t.paidTitle}</h1>
              <p className="subpage-lead" style={{ margin: '0 auto 26px' }}>
                {t.paidDesc(orderStatus?.order_no)}
              </p>
              <div style={{ display: 'flex', gap: 10, justifyContent: 'center', flexWrap: 'wrap' }}>
                <Link href="/#download" className="btn btn-primary">
                  {t.downloadApps}
                </Link>
                <Link href="/account" className="btn">
                  {t.manageSub}
                </Link>
              </div>
            </div>
          ) : loading ? (
            <div className="checkout-grid">
              <div className="card subpage-card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <div className="skeleton" style={{ width: '40%', height: 28 }} />
                <div className="skeleton" style={{ width: '70%', height: 16 }} />
                <div className="skeleton" style={{ width: '100%', height: 64, borderRadius: 12 }} />
                <div className="skeleton" style={{ width: '100%', height: 64, borderRadius: 12 }} />
                <div className="skeleton" style={{ width: '100%', height: 64, borderRadius: 12 }} />
              </div>
              <div className="card subpage-card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <div className="skeleton" style={{ width: '45%', height: 24 }} />
                <div className="skeleton" style={{ width: '100%', height: 42 }} />
                <div className="skeleton" style={{ width: '100%', height: 42 }} />
                <div className="skeleton" style={{ width: '100%', height: 44 }} />
              </div>
            </div>
          ) : (
            <div className="checkout-grid">
              {/* Left: Plan + Billing Mode + Promo + Method */}
              <div className="card subpage-card" style={{ display: 'flex', flexDirection: 'column', gap: 22 }}>
                <div>
                  <h1 className="subpage-title" style={{ fontSize: 26, marginBottom: 6 }}>{t.title}</h1>
                  <p style={{ margin: 0, color: 'var(--muted)', fontSize: 14 }}>{t.lead}</p>
                </div>

                {refCode && (
                  <div className="badge badge-ok" style={{ width: 'fit-content' }}>
                    <span className="badge-dot" aria-hidden="true" />
                    <span>{t.refApplied(refCode)}</span>
                  </div>
                )}

                <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                  {plans.length === 0 ? (
                    <div className="alert alert-info">{t.noPlans}</div>
                  ) : (
                    plans.map((p) => {
                      const loc = localizePlan(p, locale);
                      const active = p.id === selectedPlanId;
                      return (
                        <button
                          key={p.id}
                          type="button"
                          onClick={() => {
                            setSelectedPlanId(p.id);
                            setCouponInfo(null);
                            setCouponErr('');
                          }}
                          className={`plan-option ${active ? 'selected' : ''}`}
                        >
                          <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                            <span className="plan-radio" aria-hidden="true">
                              {active && <CheckIcon size={11} />}
                            </span>
                            <div>
                              <div style={{ fontWeight: 700, fontSize: 15 }}>{loc.name}</div>
                              <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 2 }}>
                                {t.planMeta(p.duration_days, p.max_devices)}
                              </div>
                            </div>
                          </div>
                          <div style={{ fontWeight: 700, fontSize: 18 }}>
                            {formatMoney(p.price_cents, p.currency, locale, p.price_cents % 100 === 0 ? 0 : 2)}
                          </div>
                        </button>
                      );
                    })
                  )}
                </div>

                {activeMethod?.channel === 'stripe' && activeMethod.modes.includes('subscription') && (
                  <div className="field-group">
                    <span className="field-label">{t.billingPref}</span>
                    <div className="segment-group" role="group" aria-label={t.billingPref}>
                      <button
                        type="button"
                        className={`segment-btn ${billingMode === 'subscription' ? 'active' : ''}`}
                        onClick={() => setBillingMode('subscription')}
                      >
                        {t.autoRenew}
                      </button>
                      <button
                        type="button"
                        className={`segment-btn ${billingMode === 'web' ? 'active' : ''}`}
                        onClick={() => setBillingMode('web')}
                      >
                        {t.oneTime}
                      </button>
                    </div>
                  </div>
                )}

                <div className="field-group">
                  <label htmlFor="promo-code-input" className="field-label">{t.promoLabel}</label>
                  <div className="input-row">
                    <input
                      id="promo-code-input"
                      className="input-field"
                      value={couponCode}
                      onChange={(e) => setCouponCode(e.target.value.toUpperCase())}
                      placeholder={t.promoPlaceholder}
                    />
                    <button type="button" className="btn btn-sm" style={{ flexShrink: 0, paddingInline: 18 }} onClick={() => void handleApplyCoupon()}>
                      {t.applyBtn}
                    </button>
                  </div>
                  {couponInfo && selectedPlan && (
                    <div className="alert alert-ok">
                      {t.discountApplied(formatMoney(couponInfo.discount_cents, selectedPlan.currency, locale, 2))}
                    </div>
                  )}
                  {couponErr && <div className="alert alert-error">{couponErr}</div>}
                </div>

                {methods.length > 1 && (
                  <div className="field-group">
                    <span className="field-label">{t.payMethod}</span>
                    <div className="segment-group" role="group" aria-label={t.payMethod}>
                      {methods.map((m) => (
                        <button
                          key={m.channel}
                          type="button"
                          className={`segment-btn ${selectedChannel === m.channel ? 'active' : ''}`}
                          onClick={() => setSelectedChannel(m.channel)}
                        >
                          {m.channel === 'stripe' ? t.methodStripe : m.channel === 'sandbox' ? t.methodSandbox : m.name}
                        </button>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              {/* Right: Account + Sticky Summary */}
              <div className="card subpage-card checkout-summary-sticky" style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
                {!user ? (
                  <form onSubmit={handleAuth} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                    <div className="segment-group" role="tablist">
                      <button
                        type="button"
                        role="tab"
                        aria-selected={authMode === 'register'}
                        className={`segment-btn ${authMode === 'register' ? 'active' : ''}`}
                        onClick={() => {
                          setAuthMode('register');
                          setAuthErr('');
                        }}
                      >
                        {t.createAccount}
                      </button>
                      <button
                        type="button"
                        role="tab"
                        aria-selected={authMode === 'login'}
                        className={`segment-btn ${authMode === 'login' ? 'active' : ''}`}
                        onClick={() => {
                          setAuthMode('login');
                          setAuthErr('');
                        }}
                      >
                        {t.signIn}
                      </button>
                    </div>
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
                      minLength={6}
                      className="input-field"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder={t.passwordPlaceholder}
                    />
                    {authErr && <div className="alert alert-error">{authErr}</div>}
                    <button type="submit" className="btn btn-primary btn-full" disabled={authBusy}>
                      {authBusy ? t.authBusy : authMode === 'register' ? t.continueBtn : t.signInBtn}
                    </button>
                  </form>
                ) : (
                  <div className="summary-row">
                    <span>
                      {t.accountLabel}: <strong style={{ color: 'var(--text)' }}>{user.email}</strong>
                    </span>
                    <button
                      type="button"
                      className="link-btn"
                      onClick={() => {
                        window.localStorage.removeItem(TOKEN_STORAGE_KEY);
                        client.setToken(null);
                        setToken(null);
                        setUser(null);
                      }}
                    >
                      {t.switchAccount}
                    </button>
                  </div>
                )}

                {selectedPlan && (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <hr className="summary-divider" />
                    <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--subtle)', textTransform: 'uppercase', letterSpacing: '0.04em' }}>
                      {t.summaryTitle}
                    </div>
                    <div className="summary-row">
                      <span>{localizePlan(selectedPlan, locale).name}</span>
                      <span>{formatMoney(selectedPlan.price_cents, selectedPlan.currency, locale, 2)}</span>
                    </div>
                    {couponInfo && (
                      <div className="summary-row" style={{ color: 'var(--ok-text)' }}>
                        <span>{t.promoRow(couponCode)}</span>
                        <span>-{formatMoney(couponInfo.discount_cents, selectedPlan.currency, locale, 2)}</span>
                      </div>
                    )}
                    <div className="summary-total">
                      <span>{t.totalDue}</span>
                      <span>{formatMoney(displayPriceCents, selectedPlan.currency, locale, 2)}</span>
                    </div>
                  </div>
                )}

                {error && (
                  <div className="alert alert-error">
                    {locale === 'zh' && /non-JSON response/i.test(error) ? t.loadingPlansFallback : error}
                  </div>
                )}

                {sandboxOrder ? (
                  <div className="alert alert-info" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <div>
                      {t.sandboxReady} <code className="mono">{sandboxOrder.order_no}</code>
                    </div>
                    <button type="button" className="btn btn-primary btn-full" disabled={submitting} onClick={() => void handleSandboxConfirm()}>
                      {t.sandboxConfirm}
                    </button>
                  </div>
                ) : (
                  <button
                    type="button"
                    className="btn btn-primary btn-full"
                    disabled={!user || !selectedPlan || methods.length === 0 || submitting}
                    onClick={() => void handleCheckout()}
                  >
                    {methods.length === 0
                      ? t.checkoutDisabled
                      : submitting
                        ? t.redirecting
                        : billingMode === 'subscription' && activeMethod?.channel === 'stripe'
                          ? t.subscribeBtn
                          : t.proceedBtn}
                  </button>
                )}

                <div className="trust-note">
                  <ShieldIcon size={15} />
                  <span>
                    {t.trustPrefix}{' '}
                    <Link href="/refund">{t.refundLink}</Link> {t.trustMid}{' '}
                    <Link href="/terms">{t.termsLink}</Link>
                    {t.trustSuffix}
                  </span>
                </div>
              </div>
            </div>
          )}
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}

export default function CheckoutPage() {
  return (
    <Suspense fallback={<div className="wrap subpage-main">Loading checkout…</div>}>
      <CheckoutInner />
    </Suspense>
  );
}
