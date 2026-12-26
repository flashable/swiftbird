'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Announcement, AppRelease, Plan } from '@swiftbird/shared-types';
import {
  DICT,
  LOCALE_STORAGE_KEY,
  detectInitialLocale,
  formatFileSize,
  formatMoney,
  localizePlan,
  localizeReleaseChangelog,
  localizeReleaseOs,
  type Locale,
  type PlatformKey,
} from '../lib/i18n';
import {
  ArrowDownIcon,
  ArrowRightIcon,
  ArrowUpIcon,
  AwardIcon,
  CampaignIcon,
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  CloseIcon,
  CopyIcon,
  DevicesIcon,
  DownloadIcon,
  GitHubIcon,
  GlobeIcon,
  InfoIcon,
  MenuIcon,
  MoreHorizIcon,
  PlatformIcon,
  PowerIcon,
  ShieldIcon,
  SplitRouteIcon,
  TelegramIcon,
  ZapIcon,
} from '../components/Icons';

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

const TELEGRAM_URL = 'https://t.me/+g_z0-MwpD6M2YTRl';
const GITHUB_REPO_URL = 'https://github.com/flashable/swiftbird';
const GITHUB_RELEASES_URL = 'https://github.com/flashable/swiftbird/releases';
const SECTION_IDS = ['features', 'download', 'pricing', 'faq'] as const;
type SectionId = (typeof SECTION_IDS)[number];

function detectVisitorPlatform(): PlatformKey {
  if (typeof navigator === 'undefined') return 'windows';
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes('openharmony') || ua.includes('harmonyos')) return 'harmony';
  if (ua.includes('android')) return 'android';
  if (ua.includes('iphone') || ua.includes('ipad')) return 'ios';
  if (ua.includes('mac os')) return 'macos';
  return 'windows';
}

function renderFeatureIcon(key: 'zero' | 'split' | 'shield' | 'devices') {
  switch (key) {
    case 'zero':
      return <ZapIcon size={20} />;
    case 'split':
      return <SplitRouteIcon size={20} />;
    case 'shield':
      return <ShieldIcon size={20} />;
    case 'devices':
      return <DevicesIcon size={20} />;
  }
}

export default function HomePage() {
  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);

  const [locale, setLocale] = useState<Locale>('zh');
  const [detectedOS, setDetectedOS] = useState<PlatformKey>('windows');
  const [menuOpen, setMenuOpen] = useState(false);
  const [verifyOpen, setVerifyOpen] = useState(false);
  const [noticeDismissed, setNoticeDismissed] = useState(false);
  const [openFaq, setOpenFaq] = useState<number>(0);
  const [scrolled, setScrolled] = useState(false);
  const [activeSection, setActiveSection] = useState<SectionId | ''>('');

  const [plans, setPlans] = useState<Plan[]>([]);
  const [releases, setReleases] = useState<AppRelease[]>([]);
  const [announcements, setAnnouncements] = useState<Announcement[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);

  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [copiedCmdIdx, setCopiedCmdIdx] = useState<number | null>(null);
  const [toast, setToast] = useState('');
  const toastTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const t = DICT[locale];

  const applyLocaleMeta = useCallback((next: Locale) => {
    const d = DICT[next];
    document.documentElement.lang = next === 'zh' ? 'zh-CN' : 'en';
    document.title = d.metaTitle;
    const descMeta = document.querySelector('meta[name="description"]');
    if (descMeta) descMeta.setAttribute('content', d.metaDescription);
  }, []);

  const switchLocale = useCallback(
    (next: Locale) => {
      setLocale(next);
      try {
        window.localStorage.setItem(LOCALE_STORAGE_KEY, next);
      } catch {
        // ignore storage errors
      }
      applyLocaleMeta(next);
    },
    [applyLocaleMeta],
  );

  const loadPortalData = useCallback(async () => {
    setLoading(true);
    setLoadError(false);
    try {
      const [p, r, a] = await Promise.all([
        client.listPublicPlans(),
        client.listLatestReleases(),
        client.listPublicAnnouncements(),
      ]);
      setPlans(Array.isArray(p.plans) ? p.plans : []);
      setReleases(Array.isArray(r.releases) ? r.releases : []);
      setAnnouncements(Array.isArray(a.announcements) ? a.announcements : []);
    } catch {
      setLoadError(true);
    } finally {
      setLoading(false);
    }
  }, [client]);

  useEffect(() => {
    const initial = detectInitialLocale();
    setLocale(initial);
    setDetectedOS(detectVisitorPlatform());
    void loadPortalData();
  }, [loadPortalData]);

  // Keep <html lang>, document.title, and meta description synced after Next hydration
  useEffect(() => {
    applyLocaleMeta(locale);
    const raf = window.requestAnimationFrame(() => applyLocaleMeta(locale));
    return () => window.cancelAnimationFrame(raf);
  }, [locale, applyLocaleMeta]);

  // Sticky header shadow + Scroll Spy active section
  useEffect(() => {
    const onScroll = () => {
      setScrolled(window.scrollY > 12);
      const marker = window.scrollY + 140;
      let current: SectionId | '' = '';
      for (const id of SECTION_IDS) {
        const el = document.getElementById(id);
        if (el && el.offsetTop <= marker) current = id;
      }
      setActiveSection(current);
    };
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    if (!menuOpen && !verifyOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setMenuOpen(false);
        setVerifyOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [menuOpen, verifyOpen]);

  useEffect(() => {
    return () => {
      if (toastTimerRef.current) clearTimeout(toastTimerRef.current);
    };
  }, []);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    if (toastTimerRef.current) clearTimeout(toastTimerRef.current);
    toastTimerRef.current = setTimeout(() => setToast(''), 2600);
  }, []);

  const copyChecksum = useCallback(
    async (platformKey: string, platformLabel: string, sha256: string) => {
      try {
        await navigator.clipboard.writeText(sha256);
        setCopiedKey(platformKey);
        showToast(t.download.copiedToast(platformLabel));
        setTimeout(() => {
          setCopiedKey((curr) => (curr === platformKey ? null : curr));
        }, 2000);
      } catch {
        showToast(sha256.slice(0, 20) + '…');
      }
    },
    [showToast, t.download],
  );

  const copyCommand = useCallback(
    async (idx: number, cmd: string) => {
      try {
        await navigator.clipboard.writeText(cmd);
        setCopiedCmdIdx(idx);
        showToast(t.verifyModal.copiedCmd);
        setTimeout(() => {
          setCopiedCmdIdx((curr) => (curr === idx ? null : curr));
        }, 2000);
      } catch {
        showToast(cmd);
      }
    },
    [showToast, t.verifyModal.copiedCmd],
  );

  // Strictly show ONLY the latest published installer per platform once loaded
  const hasReleasesLoaded = !loading && !loadError;
  const liveDownloads = t.download.platforms
    .map((meta) => ({
      meta,
      rel: releases.find((r) => r.platform === meta.key),
    }))
    .filter((item) => !hasReleasesLoaded || Boolean(item.rel));

  const detectedMeta =
    t.download.platforms.find((p) => p.key === detectedOS) || t.download.platforms[0];

  const primaryEntry =
    liveDownloads.find((item) => item.meta.key === detectedOS) ||
    liveDownloads[0] || { meta: detectedMeta, rel: undefined };

  // Derive real savings % relative to the shortest enabled plan (same currency)
  const baseDailyByCurrency = useMemo(() => {
    const map = new Map<string, number>();
    const sorted = [...plans].sort((a, b) => a.duration_days - b.duration_days);
    for (const p of sorted) {
      const cur = (p.currency || 'CNY').toUpperCase();
      if (!map.has(cur) && p.duration_days > 0 && p.price_cents > 0) {
        map.set(cur, p.price_cents / p.duration_days);
      }
    }
    return map;
  }, [plans]);

  const latestNotice = !noticeDismissed
    ? announcements.find((a) => a.enabled)
    : undefined;

  return (
    <>
      <a href="#main" className="skip-link">
        {t.skipToContent}
      </a>

      <header className={`site-nav ${scrolled ? 'scrolled' : ''}`}>
        <div className="wrap nav-inner">
          <a href="#" className="brand" aria-label={t.brandName}>
            <img
              src="/logo.svg"
              alt=""
              width={34}
              height={34}
              className="brand-logo"
            />
            <span className="brand-text">
              <span className="brand-title">{t.brandName}</span>
              <span className="brand-sub">{t.brandSub}</span>
            </span>
          </a>

          <nav className="nav-links" aria-label="Main navigation">
            <a href="#features" className={activeSection === 'features' ? 'active' : ''}>
              {t.nav.features}
            </a>
            <a href="#download" className={activeSection === 'download' ? 'active' : ''}>
              {t.nav.download}
            </a>
            <a href="#pricing" className={activeSection === 'pricing' ? 'active' : ''}>
              {t.nav.pricing}
            </a>
            <a href="#faq" className={activeSection === 'faq' ? 'active' : ''}>
              {t.nav.faq}
            </a>
          </nav>

          <div className="nav-actions">
            <div className="lang-switch" role="group" aria-label={t.nav.langLabel}>
              <span className="lang-icon">
                <GlobeIcon size={14} />
              </span>
              <button
                type="button"
                className={`lang-btn ${locale === 'zh' ? 'active' : ''}`}
                aria-pressed={locale === 'zh'}
                onClick={() => switchLocale('zh')}
              >
                中
              </button>
              <button
                type="button"
                className={`lang-btn ${locale === 'en' ? 'active' : ''}`}
                aria-pressed={locale === 'en'}
                onClick={() => switchLocale('en')}
              >
                EN
              </button>
            </div>

            <a href="#download" className="btn btn-primary btn-sm nav-cta-desktop">
              <DownloadIcon size={14} />
              <span>{t.nav.cta}</span>
            </a>

            <button
              type="button"
              className="menu-toggle"
              aria-label={menuOpen ? t.nav.menuClose : t.nav.menuOpen}
              aria-expanded={menuOpen}
              onClick={() => setMenuOpen((v) => !v)}
            >
              {menuOpen ? <CloseIcon size={18} /> : <MenuIcon size={20} />}
            </button>
          </div>
        </div>

        <div className={`mobile-menu ${menuOpen ? 'open' : ''}`}>
          <div className="mobile-menu-links">
            <a href="#features" onClick={() => setMenuOpen(false)}>
              {t.nav.features}
            </a>
            <a href="#download" onClick={() => setMenuOpen(false)}>
              {t.nav.download}
            </a>
            <a href="#pricing" onClick={() => setMenuOpen(false)}>
              {t.nav.pricing}
            </a>
            <a href="#faq" onClick={() => setMenuOpen(false)}>
              {t.nav.faq}
            </a>
          </div>
          <a
            href="#download"
            className="btn btn-primary btn-full"
            onClick={() => setMenuOpen(false)}
          >
            <DownloadIcon size={15} />
            <span>{t.nav.cta}</span>
          </a>
        </div>
      </header>

      {latestNotice && (
        <div className="notice-bar" role="status">
          <div className="wrap notice-inner">
            <div className="notice-text">
              <span className="notice-dot" aria-hidden="true" />
              <span>
                <strong>
                  {t.noticePrefix} · {latestNotice.title}
                </strong>
                ：{latestNotice.content}
              </span>
            </div>
            <button
              type="button"
              className="notice-close"
              aria-label={t.noticeClose}
              onClick={() => setNoticeDismissed(true)}
            >
              <CloseIcon size={15} />
            </button>
          </div>
        </div>
      )}

      <main id="main">
        {/* Hero */}
        <div className="hero-backdrop">
          <section className="hero-section">
            <div className="wrap hero-grid">
              <div className="hero-enter">
                <span className="eyebrow">
                  <span className="eyebrow-dot" aria-hidden="true" />
                  <span>{t.hero.eyebrow}</span>
                </span>

                <h1 className="hero-title">
                  {t.hero.titleLine1}
                  <br />
                  <span className="hero-title-accent">{t.hero.titleLine2}</span>
                </h1>

                <p className="hero-desc">{t.hero.desc}</p>

                <div className="hero-actions">
                  <a
                    href={primaryEntry.rel?.download_url || '#download'}
                    target={primaryEntry.rel ? '_blank' : undefined}
                    rel={primaryEntry.rel ? 'noreferrer' : undefined}
                    className="btn btn-primary"
                  >
                    <DownloadIcon size={16} />
                    <span>
                      {t.hero.primaryCta(primaryEntry.meta.label, primaryEntry.rel?.version)}
                    </span>
                  </a>
                  <a href="#download" className="btn">
                    <span>{t.hero.secondaryCta}</span>
                    <ArrowRightIcon size={15} />
                  </a>
                </div>

                <div className="hero-facts">
                  {t.hero.facts.map((fact) => (
                    <div key={fact.value}>
                      <div className="fact-val">{fact.value}</div>
                      <div className="fact-lbl">{fact.label}</div>
                    </div>
                  ))}
                </div>
              </div>

              {/* Static 1:1 Mirror of Flutter SwiftBird App Home Screen */}
              <div className="app-preview-wrap hero-enter-delay">
                <div
                  className="app-frame connected"
                  role="img"
                  aria-label={t.preview.windowLabel}
                >
                  <div className="sb-topbar">
                    <img src="/logo.svg" alt="" width={36} height={36} className="sb-logo" />
                    <div className="sb-user-col">
                      <div className="sb-app-name">{t.brandName}</div>
                      <div className="sb-app-sub">{t.preview.accountHint}</div>
                    </div>
                    <span className="sb-more-icon" aria-hidden="true">
                      <MoreHorizIcon size={22} />
                    </span>
                  </div>

                  <div className="sb-notice">
                    <span className="sb-notice-icon">
                      <CampaignIcon size={16} />
                    </span>
                    <span className="sb-notice-text">
                      {announcements[0]?.title || t.preview.announcementFallback}
                    </span>
                    <span className="sb-notice-arrow">
                      <ChevronRightIcon size={16} />
                    </span>
                  </div>

                  <div className="sb-center">
                    <div className="app-connect-circle">
                      <PowerIcon size={50} />
                      <span className="sb-connect-text">{t.preview.btnConnected}</span>
                      <span className="sb-connect-timer">{t.preview.durationSample}</span>
                    </div>

                    <div className="sb-metrics-row">
                      <span className="sb-metric-chip down">
                        <ArrowDownIcon size={12} />
                        <span>{t.preview.downSample}</span>
                      </span>
                      <span className="sb-metric-chip up">
                        <ArrowUpIcon size={12} />
                        <span>{t.preview.upSample}</span>
                      </span>
                    </div>
                  </div>

                  <div className="sb-mode-bar">
                    <div className="sb-mode-item active">
                      <span className="sb-mode-main">{t.preview.modeSmart}</span>
                      <span className="sb-mode-hint">{t.preview.modeSmartHint}</span>
                    </div>
                    <div className="sb-mode-item">
                      <span className="sb-mode-main">{t.preview.modeGlobal}</span>
                      <span className="sb-mode-hint">{t.preview.modeGlobalHint}</span>
                    </div>
                  </div>

                  <div className="sb-list-card">
                    <span className="sb-card-icon">
                      <GlobeIcon size={22} />
                    </span>
                    <div className="sb-card-body">
                      <div className="sb-card-title">{t.preview.autoSelectTitle}</div>
                      <div className="sb-card-sub">{t.preview.autoSelectSub}</div>
                    </div>
                    <span className="sb-card-chevron">
                      <ChevronRightIcon size={18} />
                    </span>
                  </div>

                  <div className="sb-list-card">
                    <span className="sb-card-icon amber">
                      <AwardIcon size={22} />
                    </span>
                    <div className="sb-card-body">
                      <div className="sb-card-title bold">{t.preview.memberTitle}</div>
                      <div className="sb-card-sub">{t.preview.memberSub}</div>
                    </div>
                    <span className="sb-renew-pill">{t.preview.memberBtn}</span>
                  </div>
                </div>
              </div>
            </div>
          </section>
        </div>

        {/* Core Features */}
        <section id="features" className="section section-alt">
          <div className="wrap">
            <div className="section-head">
              <div>
                <h2>{t.features.title}</h2>
                <p className="section-sub">{t.features.subtitle}</p>
              </div>
            </div>

            <div className="grid-4">
              {t.features.items.map((item) => (
                <article key={item.key} className="card card-hover feature-card">
                  <span className="feature-icon">{renderFeatureIcon(item.key)}</span>
                  <strong className="feature-title">{item.title}</strong>
                  <p className="feature-desc">{item.desc}</p>
                </article>
              ))}
            </div>
          </div>
        </section>

        {/* Downloads */}
        <section id="download" className="section">
          <div className="wrap">
            <div className="section-head">
              <div>
                <h2>{t.download.title}</h2>
                <p className="section-sub">{t.download.subtitle}</p>
              </div>
              {hasReleasesLoaded && liveDownloads.length > 0 && (
                <span className="badge badge-ok">
                  <span className="badge-dot" aria-hidden="true" />
                  <span>{t.download.countBadge(liveDownloads.length)}</span>
                </span>
              )}
            </div>

            <div className="download-toolbar">
              <div className="download-toolbar-left">
                <PlatformIcon platform={detectedMeta.key} size={16} />
                <span>{t.download.detectedHint(detectedMeta.label)}</span>
              </div>
              <button
                type="button"
                className="link-btn"
                onClick={() => setVerifyOpen(true)}
              >
                <InfoIcon size={14} />
                <span>{t.download.verifyGuideBtn}</span>
              </button>
            </div>

            {loading ? (
              <div className="download-grid" aria-busy="true">
                {t.download.platforms.map((meta) => (
                  <div key={meta.key} className="card dl-card">
                    <div className="skeleton" style={{ width: 38, height: 38, borderRadius: 10 }} />
                    <div className="skeleton" style={{ width: '58%', height: 20 }} />
                    <div className="skeleton" style={{ width: '82%', height: 14 }} />
                    <div className="skeleton" style={{ width: '48%', height: 14 }} />
                    <div className="skeleton" style={{ width: '100%', height: 36, marginTop: 'auto' }} />
                  </div>
                ))}
              </div>
            ) : loadError ? (
              <div className="state-box">
                <div>
                  <div className="state-box-title">{t.download.errorTitle}</div>
                  <div className="state-box-desc">{t.download.errorDesc}</div>
                </div>
                <button type="button" className="btn btn-sm" onClick={() => void loadPortalData()}>
                  {t.download.retry}
                </button>
              </div>
            ) : liveDownloads.length === 0 ? (
              <div className="state-box">
                <div>
                  <div className="state-box-title">{t.download.emptyTitle}</div>
                  <div className="state-box-desc">{t.download.emptyDesc}</div>
                </div>
                <a href={TELEGRAM_URL} target="_blank" rel="noreferrer" className="btn btn-sm">
                  <TelegramIcon size={14} />
                  <span>{t.footer.telegram}</span>
                </a>
              </div>
            ) : (
              <div className={`download-grid ${liveDownloads.length === 1 ? 'single' : ''}`}>
                {liveDownloads.map(({ meta, rel }) => {
                  const isRec = meta.key === detectedOS;
                  const isCopied = copiedKey === meta.key;
                  return (
                    <article
                      key={meta.key}
                      className={`card card-hover dl-card ${isRec ? 'recommended' : ''}`}
                    >
                      <div className="dl-top">
                        <span className="platform-icon-box">
                          <PlatformIcon platform={meta.key} size={20} />
                        </span>
                        {isRec && (
                          <span className="badge badge-accent">{t.download.currentDevice}</span>
                        )}
                      </div>

                      <div>
                        <div className="dl-title">{meta.label}</div>
                        <div className="dl-os">
                          {localizeReleaseOs(rel, meta.shortDesc, locale)}
                        </div>
                      </div>

                      <div className="dl-meta">
                        <span className="mono dl-version">v{rel?.version || '1.0.0'}</span>
                        <span className="mono dl-size">
                          {formatFileSize(rel?.file_size_bytes, locale)}
                        </span>
                      </div>

                      <div className="dl-changelog">
                        {localizeReleaseChangelog(rel, locale)}
                      </div>

                      <a
                        href={rel?.download_url || '#download'}
                        target="_blank"
                        rel="noreferrer"
                        className={`btn btn-sm btn-full ${isRec ? 'btn-primary' : ''}`}
                      >
                        <DownloadIcon size={14} />
                        <span>
                          {meta.key === 'macos' && rel?.arch === 'arm64'
                            ? locale === 'zh'
                              ? '下载 Apple Silicon (.dmg)'
                              : 'Download Apple Silicon (.dmg)'
                            : meta.ctaLabel}
                        </span>
                      </a>

                      {meta.key === 'macos' &&
                        rel?.arch === 'arm64' &&
                        rel.download_url?.includes('-arm64.dmg') && (
                          <a
                            href={rel.download_url.replace('-arm64.dmg', '-x64.dmg')}
                            target="_blank"
                            rel="noreferrer"
                            className="btn btn-sm btn-full"
                          >
                            <DownloadIcon size={14} />
                            <span>
                              {locale === 'zh' ? 'Intel 芯片版 (x64 .dmg)' : 'Intel Mac (x64 .dmg)'}
                            </span>
                          </a>
                        )}

                      {rel?.sha256 ? (
                        <button
                          type="button"
                          className={`mono sha-btn ${isCopied ? 'copied' : ''}`}
                          onClick={() => void copyChecksum(meta.key, meta.label, rel.sha256)}
                          title={rel.sha256}
                        >
                          {isCopied ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
                          <span>
                            {isCopied
                              ? t.download.copiedSha
                              : `${rel.sha256.slice(0, 12)}… · ${t.download.copySha}`}
                          </span>
                        </button>
                      ) : (
                        <div className="mono sha-static">{t.download.storeVerify}</div>
                      )}
                    </article>
                  );
                })}
              </div>
            )}
          </div>
        </section>

        {/* Pricing specs showcase */}
        <section id="pricing" className="section section-alt">
          <div className="wrap">
            <div className="section-head">
              <div>
                <h2>{t.pricing.title}</h2>
                <p className="section-sub">{t.pricing.subtitle}</p>
              </div>
              <a href="#download" className="btn btn-sm">
                <span>{t.pricing.ctaTop}</span>
                <ArrowRightIcon size={14} />
              </a>
            </div>

            {loading ? (
              <div className="grid-3" aria-busy="true">
                {[0, 1, 2].map((i) => (
                  <div key={i} className="card plan-card">
                    <div className="skeleton" style={{ width: '40%', height: 22 }} />
                    <div className="skeleton" style={{ width: '62%', height: 38 }} />
                    <div className="skeleton" style={{ width: '90%', height: 15 }} />
                    <div className="skeleton" style={{ width: '76%', height: 15 }} />
                    <div className="skeleton" style={{ width: '100%', height: 40, marginTop: 'auto' }} />
                  </div>
                ))}
              </div>
            ) : loadError ? (
              <div className="state-box">
                <div className="state-box-desc">{t.pricing.errorDesc}</div>
                <button type="button" className="btn btn-sm" onClick={() => void loadPortalData()}>
                  {t.pricing.retry}
                </button>
              </div>
            ) : plans.length === 0 ? (
              <div className="state-box">
                <div className="state-box-desc">{t.pricing.emptyDesc}</div>
                <a href="#download" className="btn btn-sm">
                  {t.pricing.ctaTop}
                </a>
              </div>
            ) : (
              <div className="grid-3">
                {plans.map((p, idx) => {
                  const locPlan = localizePlan(p, locale);
                  const cur = (p.currency || 'CNY').toUpperCase();
                  const dailyRaw = p.price_cents / Math.max(1, p.duration_days);
                  const baseDaily = baseDailyByCurrency.get(cur);
                  const savingsPct =
                    baseDaily && dailyRaw < baseDaily
                      ? Math.round(((baseDaily - dailyRaw) / baseDaily) * 100)
                      : 0;
                  const dailyStr = formatMoney(Math.round(dailyRaw), p.currency, locale, 2);
                  const priceStr = formatMoney(p.price_cents, p.currency, locale, 0);
                  const gb = Math.round(p.monthly_traffic_bytes / 1024 / 1024 / 1024);
                  const featured = idx === 1 || p.code.toLowerCase().includes('quarterly');
                  return (
                    <article
                      key={p.id}
                      className={`card card-hover plan-card ${featured ? 'featured' : ''}`}
                    >
                      <div className="plan-head">
                        <strong className="plan-name">{locPlan.name}</strong>
                        <span className="plan-badges">
                          {savingsPct >= 1 && (
                            <span className="badge badge-warn">
                              {t.pricing.saveBadge(savingsPct)}
                            </span>
                          )}
                          {featured && (
                            <span className="badge badge-accent">{t.pricing.popularBadge}</span>
                          )}
                        </span>
                      </div>

                      <div className="plan-price-row">
                        <span className="plan-price">{priceStr}</span>
                        <span className="plan-cycle">
                          {t.pricing.perDays(p.duration_days, dailyStr)}
                        </span>
                      </div>

                      <p className="plan-desc">{locPlan.description}</p>

                      <ul className="plan-features">
                        <li>
                          <span className="plan-check">
                            <CheckIcon size={14} />
                          </span>
                          <span>{t.pricing.devices(p.max_devices)}</span>
                        </li>
                        <li>
                          <span className="plan-check">
                            <CheckIcon size={14} />
                          </span>
                          <span>{t.pricing.traffic(gb)}</span>
                        </li>
                        <li>
                          <span className="plan-check">
                            <CheckIcon size={14} />
                          </span>
                          <span>{t.pricing.platformsLine}</span>
                        </li>
                      </ul>

                      <a
                        href="#download"
                        className={`btn btn-full ${featured ? 'btn-primary' : ''}`}
                      >
                        {t.pricing.cardCta}
                      </a>
                    </article>
                  );
                })}
              </div>
            )}

            <div className="pricing-footnote">{t.pricing.footnote}</div>
          </div>
        </section>

        {/* FAQ */}
        <section id="faq" className="section">
          <div className="wrap">
            <div className="section-head">
              <div>
                <h2>{t.faq.title}</h2>
                <p className="section-sub">{t.faq.subtitle}</p>
              </div>
            </div>

            <div className="faq-list">
              {t.faq.items.map((item, idx) => {
                const isOpen = openFaq === idx;
                const panelId = `faq-panel-${idx}`;
                return (
                  <div key={item.q} className={`faq-item ${isOpen ? 'open' : ''}`}>
                    <button
                      type="button"
                      className="faq-trigger"
                      aria-expanded={isOpen}
                      aria-controls={panelId}
                      onClick={() => setOpenFaq(isOpen ? -1 : idx)}
                    >
                      <span>{item.q}</span>
                      <ChevronDownIcon size={18} className="faq-chevron" />
                    </button>
                    <div id={panelId} className="faq-panel-wrap" aria-hidden={!isOpen}>
                      <div className="faq-panel-inner">
                        <div className="faq-panel">{item.a}</div>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </section>
      </main>

      <footer className="site-footer">
        <div className="wrap">
          <div className="footer-top">
            <div className="footer-brand">
              <strong>{t.footer.brandLine}</strong>
              <span>{t.footer.platforms}</span>
            </div>

            <div className="footer-links">
              <a href="#features">{t.nav.features}</a>
              <a href="#download">{t.nav.download}</a>
              <a href="#pricing">{t.nav.pricing}</a>
              <a href="#faq">{t.nav.faq}</a>
              <a
                href={GITHUB_RELEASES_URL}
                target="_blank"
                rel="noreferrer"
                className="footer-tg"
              >
                <DownloadIcon size={14} />
                <span>{t.footer.releases}</span>
              </a>
              <a
                href={GITHUB_REPO_URL}
                target="_blank"
                rel="noreferrer"
                className="footer-tg"
              >
                <GitHubIcon size={15} />
                <span>{t.footer.github}</span>
              </a>
              <a
                href={TELEGRAM_URL}
                target="_blank"
                rel="noreferrer"
                className="footer-tg"
              >
                <TelegramIcon size={15} />
                <span>{t.footer.telegram}</span>
              </a>
            </div>
          </div>

          <div className="footer-bottom">
            <span>{t.footer.copyright}</span>
            <a href="#">{t.footer.backToTop} ↑</a>
          </div>
        </div>
      </footer>

      {verifyOpen && (
        <div
          className="modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-labelledby="verify-modal-title"
          onClick={(e) => {
            if (e.target === e.currentTarget) setVerifyOpen(false);
          }}
        >
          <div className="modal-card">
            <div className="modal-head">
              <div>
                <h3 id="verify-modal-title" className="modal-title">
                  {t.verifyModal.title}
                </h3>
                <p className="modal-sub">{t.verifyModal.subtitle}</p>
              </div>
              <button
                type="button"
                className="notice-close"
                aria-label={t.verifyModal.close}
                onClick={() => setVerifyOpen(false)}
              >
                <CloseIcon size={18} />
              </button>
            </div>

            <div className="modal-list">
              {t.verifyModal.items.map((entry, idx) => (
                <div key={entry.os} className="modal-item">
                  <div className="modal-item-os">{entry.os}</div>
                  <p className="modal-item-tip">{entry.tip}</p>
                  {entry.command && (
                    <div className="cmd-box">
                      <code>{entry.command}</code>
                      <button
                        type="button"
                        className={`cmd-copy ${copiedCmdIdx === idx ? 'copied' : ''}`}
                        onClick={() => void copyCommand(idx, entry.command!)}
                      >
                        {copiedCmdIdx === idx ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
                        <span>
                          {copiedCmdIdx === idx ? t.verifyModal.copiedCmd : t.verifyModal.copyCmd}
                        </span>
                      </button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {toast && (
        <div className="toast" role="status" aria-live="polite">
          <CheckIcon size={15} />
          <span>{toast}</span>
        </div>
      )}
    </>
  );
}
