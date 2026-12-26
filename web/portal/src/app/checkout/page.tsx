'use client';

import { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Order, Plan, PublicPaymentMethod, User } from '@swiftbird/shared-types';
import { captureReferralFromURL, getStoredReferral } from '../../lib/referral';
import { formatMoney, localizePlan } from '../../lib/i18n';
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

function CheckoutInner() {
  const searchParams = useSearchParams();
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
        if (active) setError(e instanceof Error ? e.message : 'Unable to load plans right now.');
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [client, searchParams]);

  // Poll order status after returning from Stripe Checkout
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
      setCouponErr(e instanceof Error ? e.message : 'Invalid promo code');
    }
  }, [client, couponCode, selectedPlan]);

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
      setAuthErr(err instanceof Error ? err.message : 'Authentication failed');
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
      setError('Payment provider did not return a checkout URL.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start checkout');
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
      setError(err instanceof Error ? err.message : 'Sandbox payment failed');
    } finally {
      setSubmitting(false);
    }
  }

  const displayPriceCents = couponInfo && selectedPlan ? couponInfo.final_cents : selectedPlan?.price_cents || 0;

  return (
    <>
      <header className="site-nav scrolled">
        <div className="wrap nav-inner">
          <Link href="/" className="brand" aria-label="SwiftBird Home">
            <img src="/logo.svg" alt="" width={34} height={34} className="brand-logo" />
            <span className="brand-text">
              <span className="brand-title">SwiftBird</span>
              <span className="brand-sub">Secure Checkout</span>
            </span>
          </Link>
          <div className="nav-actions">
            {user && (
              <span style={{ fontSize: 13, color: 'var(--muted)' }}>
                {user.email}
              </span>
            )}
            <Link href="/#download" className="btn btn-sm">
              Download App
            </Link>
          </div>
        </div>
      </header>

      <main className="section">
        <div className="wrap" style={{ maxWidth: 940 }}>
          {returnStatus === 'success' || orderStatus?.status === 'provisioned' ? (
            <div className="card" style={{ padding: 36, textAlign: 'center' }}>
              <div style={{ color: 'var(--ok-text)', display: 'inline-flex', marginBottom: 12 }}>
                <CheckIcon size={28} />
              </div>
              <h1 style={{ margin: '0 0 10px', fontSize: 28 }}>Payment Confirmed</h1>
              <p style={{ color: 'var(--muted)', maxWidth: 520, margin: '0 auto 24px' }}>
                Your SwiftBird subscription is active
                {orderStatus?.order_no ? ` (Order ${orderStatus.order_no})` : ''}. Sign in inside the app with the same email to connect immediately.
              </p>
              <div style={{ display: 'flex', gap: 10, justifyContent: 'center', flexWrap: 'wrap' }}>
                <Link href="/#download" className="btn btn-primary">
                  Download Client Apps
                </Link>
                <Link href="/account" className="btn">
                  Manage Subscription
                </Link>
              </div>
            </div>
          ) : loading ? (
            <div className="card" style={{ padding: 32 }}>Loading plans…</div>
          ) : (
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(300px, 1fr))', gap: 20, alignItems: 'start' }}>
              {/* Left: Plan + Billing Mode + Payment */}
              <div className="card" style={{ padding: 26, display: 'flex', flexDirection: 'column', gap: 18 }}>
                <div>
                  <h1 style={{ margin: '0 0 6px', fontSize: 24 }}>Choose your plan</h1>
                  <p style={{ margin: 0, color: 'var(--muted)', fontSize: 14 }}>
                    30-day money-back guarantee on first-time direct purchases.
                  </p>
                </div>

                {refCode && (
                  <div className="badge badge-ok" style={{ width: 'fit-content' }}>
                    <span className="badge-dot" aria-hidden="true" />
                    <span>Partner referral applied: {refCode}</span>
                  </div>
                )}

                <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                  {plans.map((p) => {
                    const loc = localizePlan(p, 'en');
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
                        className={`card ${active ? 'recommended' : ''}`}
                        style={{
                          padding: '14px 16px',
                          textAlign: 'left',
                          cursor: 'pointer',
                          display: 'flex',
                          justifyContent: 'space-between',
                          alignItems: 'center',
                          borderColor: active ? 'var(--accent)' : undefined,
                          background: active ? 'var(--surface-hover)' : undefined,
                        }}
                      >
                        <div>
                          <div style={{ fontWeight: 700, fontSize: 15 }}>{loc.name}</div>
                          <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 2 }}>
                            {p.duration_days} days · {p.max_devices} devices
                          </div>
                        </div>
                        <div style={{ fontWeight: 700, fontSize: 18 }}>
                          {formatMoney(p.price_cents, p.currency, 'en', p.price_cents % 100 === 0 ? 0 : 2)}
                        </div>
                      </button>
                    );
                  })}
                </div>

                {activeMethod?.channel === 'stripe' && activeMethod.modes.includes('subscription') && (
                  <div>
                    <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>Billing preference</div>
                    <div style={{ display: 'flex', gap: 8 }}>
                      <button
                        type="button"
                        className={`btn btn-sm ${billingMode === 'subscription' ? 'btn-primary' : ''}`}
                        onClick={() => setBillingMode('subscription')}
                      >
                        Auto-renewing subscription
                      </button>
                      <button
                        type="button"
                        className={`btn btn-sm ${billingMode === 'web' ? 'btn-primary' : ''}`}
                        onClick={() => setBillingMode('web')}
                      >
                        One-time payment
                      </button>
                    </div>
                  </div>
                )}

                <div>
                  <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>Promo / Creator code</div>
                  <div style={{ display: 'flex', gap: 8 }}>
                    <input
                      value={couponCode}
                      onChange={(e) => setCouponCode(e.target.value.toUpperCase())}
                      placeholder="e.g. CREATOR15"
                      style={{
                        flex: 1,
                        padding: '9px 12px',
                        borderRadius: 8,
                        border: '1px solid var(--border)',
                        background: 'var(--bg)',
                        color: 'var(--text)',
                      }}
                    />
                    <button type="button" className="btn btn-sm" onClick={() => void handleApplyCoupon()}>
                      Apply
                    </button>
                  </div>
                  {couponInfo && selectedPlan && (
                    <div style={{ fontSize: 12, color: 'var(--ok-text)', marginTop: 6 }}>
                      Discount applied: -{formatMoney(couponInfo.discount_cents, selectedPlan.currency, 'en', 2)}
                    </div>
                  )}
                  {couponErr && (
                    <div style={{ fontSize: 12, color: '#fca5a5', marginTop: 6 }}>{couponErr}</div>
                  )}
                </div>

                {methods.length > 1 && (
                  <div>
                    <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8 }}>Payment method</div>
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                      {methods.map((m) => (
                        <button
                          key={m.channel}
                          type="button"
                          className={`btn btn-sm ${selectedChannel === m.channel ? 'btn-primary' : ''}`}
                          onClick={() => setSelectedChannel(m.channel)}
                        >
                          {m.channel === 'stripe' ? 'Card (Stripe)' : m.channel === 'sandbox' ? 'Sandbox Test' : m.name}
                        </button>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              {/* Right: Account + Summary */}
              <div className="card" style={{ padding: 26, display: 'flex', flexDirection: 'column', gap: 16 }}>
                {!user ? (
                  <form onSubmit={handleAuth} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <h2 style={{ margin: 0, fontSize: 18 }}>
                        {authMode === 'register' ? 'Create account' : 'Sign in'}
                      </h2>
                      <button
                        type="button"
                        className="link-btn"
                        onClick={() => {
                          setAuthMode(authMode === 'register' ? 'login' : 'register');
                          setAuthErr('');
                        }}
                      >
                        {authMode === 'register' ? 'Already have one?' : 'Need an account?'}
                      </button>
                    </div>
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
                      minLength={6}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder="Password (min 6 characters)"
                      style={{
                        padding: '10px 12px',
                        borderRadius: 8,
                        border: '1px solid var(--border)',
                        background: 'var(--bg)',
                        color: 'var(--text)',
                      }}
                    />
                    {authErr && <div style={{ fontSize: 13, color: '#fca5a5' }}>{authErr}</div>}
                    <button type="submit" className="btn btn-primary btn-full" disabled={authBusy}>
                      {authBusy ? 'Please wait…' : authMode === 'register' ? 'Continue' : 'Sign In'}
                    </button>
                  </form>
                ) : (
                  <div style={{ fontSize: 13, color: 'var(--muted)', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span>Account: <strong style={{ color: 'var(--text)' }}>{user.email}</strong></span>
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
                      Switch
                    </button>
                  </div>
                )}

                {selectedPlan && (
                  <div style={{ borderTop: '1px solid var(--border)', paddingTop: 14, display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 14 }}>
                      <span style={{ color: 'var(--muted)' }}>{localizePlan(selectedPlan, 'en').name}</span>
                      <span>{formatMoney(selectedPlan.price_cents, selectedPlan.currency, 'en', 2)}</span>
                    </div>
                    {couponInfo && (
                      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 14, color: 'var(--ok-text)' }}>
                        <span>Promo ({couponCode})</span>
                        <span>-{formatMoney(couponInfo.discount_cents, selectedPlan.currency, 'en', 2)}</span>
                      </div>
                    )}
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontWeight: 700, fontSize: 18 }}>
                      <span>Total due</span>
                      <span>{formatMoney(displayPriceCents, selectedPlan.currency, 'en', 2)}</span>
                    </div>
                  </div>
                )}

                {error && <div style={{ fontSize: 13, color: '#fca5a5' }}>{error}</div>}

                {sandboxOrder ? (
                  <div style={{ border: '1px solid var(--accent)', borderRadius: 10, padding: 14, display: 'flex', flexDirection: 'column', gap: 10 }}>
                    <div style={{ fontSize: 13 }}>Sandbox order ready: <code>{sandboxOrder.order_no}</code></div>
                    <button type="button" className="btn btn-primary btn-full" disabled={submitting} onClick={() => void handleSandboxConfirm()}>
                      Confirm Sandbox Payment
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
                      ? 'Checkout not enabled yet'
                      : submitting
                        ? 'Redirecting…'
                        : billingMode === 'subscription' && activeMethod?.channel === 'stripe'
                          ? 'Subscribe Securely'
                          : 'Proceed to Payment'}
                  </button>
                )}

                <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--subtle)' }}>
                  <ShieldIcon size={14} />
                  <span>
                    Covered by our <Link href="/refund" style={{ color: 'var(--accent)' }}>30-day refund policy</Link> &amp;{' '}
                    <Link href="/terms" style={{ color: 'var(--accent)' }}>Terms</Link>.
                  </span>
                </div>
              </div>
            </div>
          )}
        </div>
      </main>
    </>
  );
}

export default function CheckoutPage() {
  return (
    <Suspense fallback={<div className="wrap section">Loading checkout…</div>}>
      <CheckoutInner />
    </Suspense>
  );
}
