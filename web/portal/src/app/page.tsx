'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { Announcement, AppRelease, Plan } from '@swiftbird/shared-types';
import { captureReferralFromURL } from '../lib/referral';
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
import { IosDownloadModal } from '../components/IosDownloadModal';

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

type DetectedArch = 'arm64' | 'x64' | 'x86' | 'unknown';
interface LocalDeviceInfo {
  os: PlatformKey;
  arch: DetectedArch;
  bitness?: string;
}

interface NavigatorUADataLike {
  platform?: string;
  getHighEntropyValues?: (hints: string[]) => Promise<{
    architecture?: string;
    bitness?: string;
    platform?: string;
  }>;
}

function detectVisitorPlatform(): PlatformKey {
  if (typeof navigator === 'undefined') return 'windows';
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes('openharmony') || ua.includes('harmonyos')) return 'harmony';
  if (ua.includes('android')) return 'android';
  if (ua.includes('iphone') || ua.includes('ipad')) return 'ios';
  if (ua.includes('mac os')) return 'macos';
  return 'windows';
}

function detectMacArchFromWebGL(): DetectedArch {
  if (typeof document === 'undefined') return 'unknown';
  try {
    const canvas = document.createElement('canvas');
    const gl = (canvas.getContext('webgl') || canvas.getContext('experimental-webgl')) as WebGLRenderingContext | null;
    if (!gl) return 'unknown';
    const ext = gl.getExtension('WEBGL_debug_renderer_info');
    if (!ext) return 'unknown';
    const renderer = String(gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) || '');
    if (/apple\s*m\d/i.test(renderer)) return 'arm64';
    if (/(intel|radeon|amd|nvidia|geforce|iris|uhd)/i.test(renderer)) return 'x64';
    return 'unknown';
  } catch {
    return 'unknown';
  }
}

async function detectLocalDevice(): Promise<LocalDeviceInfo> {
  const os = detectVisitorPlatform();
  if (typeof navigator === 'undefined') return { os, arch: 'unknown' };

  const navAny = navigator as Navigator & { userAgentData?: NavigatorUADataLike };
  if (navAny.userAgentData?.getHighEntropyValues) {
    try {
      const hints = await navAny.userAgentData.getHighEntropyValues(['architecture', 'bitness', 'platform']);
      const rawArch = (hints.architecture || '').toLowerCase();
      const bitness = hints.bitness || '';
      if (rawArch === 'arm' || rawArch === 'arm64') {
        return { os, arch: 'arm64', bitness };
      }
      if (rawArch === 'x86') {
        if (os === 'macos' || bitness === '64') return { os, arch: 'x64', bitness };
        if (bitness === '32') return { os, arch: 'x86', bitness };
        return { os, arch: 'x64', bitness };
      }
    } catch {
      // Fallback below
    }
  }

  const ua = navigator.userAgent.toLowerCase();
  if (os === 'macos') {
    return { os, arch: detectMacArchFromWebGL() };
  }
  if (os === 'windows') {
    if (ua.includes('arm64') || ua.includes('woa64')) return { os, arch: 'arm64', bitness: '64' };
    if (ua.includes('win64') || ua.includes('x64') || ua.includes('wow64')) return { os, arch: 'x64', bitness: '64' };
    return { os, arch: 'x86', bitness: '32' };
  }
  if (os === 'android') {
    return { os, arch: 'arm64' };
  }
  return { os, arch: 'unknown' };
}

function getMacVariantUrl(rel: AppRelease | undefined, variant: 'arm64' | 'x64'): string {
  if (!rel?.download_url) return '#download';
  if (variant === 'x64') {
    if (rel.download_url.includes('-arm64.dmg')) return rel.download_url.replace('-arm64.dmg', '-x64.dmg');
    return rel.download_url;
  }
  if (rel.download_url.includes('-x64.dmg')) return rel.download_url.replace('-x64.dmg', '-arm64.dmg');
  return rel.download_url;
}

function getMacVariantFileName(rel: AppRelease | undefined, variant: 'arm64' | 'x64'): string | undefined {
  if (!rel?.file_name) return undefined;
  if (variant === 'x64') return rel.file_name.replace('-arm64.dmg', '-x64.dmg');
  return rel.file_name.replace('-x64.dmg', '-arm64.dmg');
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

  const [locale, setLocale] = useState<Locale>('en');
  const [refCode, setRefCode] = useState<string | null>(null);
  const [detectedOS, setDetectedOS] = useState<PlatformKey>('windows');
  const [deviceInfo, setDeviceInfo] = useState<LocalDeviceInfo>({ os: 'windows', arch: 'unknown' });
  const [menuOpen, setMenuOpen] = useState(false);
  const [verifyOpen, setVerifyOpen] = useState(false);
  const [iosModalOpen, setIosModalOpen] = useState(false);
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
    const captured = captureReferralFromURL();
    if (captured) setRefCode(captured);
    const os = detectVisitorPlatform();
    setDetectedOS(os);
    setDeviceInfo({ os, arch: 'unknown' });
    void detectLocalDevice().then((info) => {
      setDetectedOS(info.os);
      setDeviceInfo(info);
    });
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

  // Always keep iOS visible with TestFlight guidance alongside published platforms
  const hasReleasesLoaded = !loading && !loadError;
  const liveDownloads = t.download.platforms
    .map((meta) => ({
      meta,
      rel: releases.find((r) => r.platform === meta.key),
    }))
    .filter((item) => !hasReleasesLoaded || Boolean(item.rel) || item.meta.key === 'ios');

  const detectedMeta =
    t.download.platforms.find((p) => p.key === detectedOS) || t.download.platforms[0];

  const primaryEntry =
    liveDownloads.find((item) => item.meta.key === detectedOS) ||
    liveDownloads[0] || { meta: detectedMeta, rel: undefined };

  const isMacReleaseDual =
    primaryEntry.meta.key === 'macos' &&
    Boolean(primaryEntry.rel?.download_url?.includes('-arm64.dmg'));
  const macArchResolved =
    deviceInfo.os === 'macos' && (deviceInfo.arch === 'arm64' || deviceInfo.arch === 'x64')
      ? deviceInfo.arch
      : null;

  const heroPrimaryHref = (() => {
    if (!primaryEntry.rel) return '#download';
    if (isMacReleaseDual) {
      if (!macArchResolved) return '#download';
      return getMacVariantUrl(primaryEntry.rel, macArchResolved);
    }
    return primaryEntry.rel.download_url || '#download';
  })();

  const heroPrimaryDownload = (() => {
    if (!primaryEntry.rel) return undefined;
    if (isMacReleaseDual) {
      if (!macArchResolved) return undefined;
      return getMacVariantFileName(primaryEntry.rel, macArchResolved) || true;
    }
    return /\.(exe|msi|dmg|apk|hap|zip)$/i.test(primaryEntry.rel.download_url || '')
      ? primaryEntry.rel.file_name || true
      : undefined;
  })();

  const heroPrimaryLabel = (() => {
    const ver = primaryEntry.rel?.version ? ` v${primaryEntry.rel.version}` : '';
    if (isMacReleaseDual) {
      if (macArchResolved === 'x64') {
        return locale === 'zh' ? `下载 macOS Intel 版${ver}` : `Download macOS Intel${ver}`;
      }
      if (macArchResolved === 'arm64') {
        return locale === 'zh' ? `下载 macOS M 系列版${ver}` : `Download macOS Silicon${ver}`;
      }
      return locale === 'zh' ? `选择适合你的 macOS 版本${ver}` : `Choose macOS Build${ver}`;
    }
    return t.hero.primaryCta(primaryEntry.meta.label, primaryEntry.rel?.version);
  })();

  const detectedSummaryText = (() => {
    const osLabel = detectedMeta.label;
    if (deviceInfo.os === 'macos') {
      if (deviceInfo.arch === 'arm64') {
        return locale === 'zh'
          ? '已自动检测本机：macOS · Apple Silicon（M 系列），已为你高亮适配版本。'
          : 'Detected: macOS · Apple Silicon (arm64). Matching build highlighted below.';
      }
      if (deviceInfo.arch === 'x64') {
        return locale === 'zh'
          ? '已自动检测本机：macOS · Intel 芯片（x64），已为你高亮适配版本。'
          : 'Detected: macOS · Intel (x64). Matching build highlighted below.';
      }
      return locale === 'zh'
        ? '已检测本机：macOS（芯片类型待确认），请点左上角  → 关于本机核对芯片后选择对应版本。'
        : 'Detected: macOS (chip unknown). Check  → About This Mac to pick Apple Silicon or Intel.';
    }
    if (deviceInfo.os === 'windows') {
      if (deviceInfo.arch === 'arm64') {
        return locale === 'zh'
          ? '已自动检测本机：Windows ARM64（当前提供 x64 安装包，通常可通过仿真运行）。'
          : 'Detected: Windows ARM64 (x64 installer provided, runs via emulation).';
      }
      if (deviceInfo.arch === 'x86') {
        return locale === 'zh'
          ? '已检测本机：Windows 32 位（当前安装包仅支持 64 位 Windows 10/11）。'
          : 'Detected: 32-bit Windows (current installer requires 64-bit Windows 10/11).';
      }
      return locale === 'zh'
        ? '已自动检测本机：Windows · x64（64 位），已为你高亮适配版本。'
        : 'Detected: Windows · x64 (64-bit). Matching build highlighted below.';
    }
    if (deviceInfo.os === 'android') {
      return locale === 'zh'
        ? '已自动检测本机：Android（arm64-v8a），已为你高亮适配版本。'
        : 'Detected: Android (arm64-v8a). Matching build highlighted below.';
    }
    return t.download.detectedHint(osLabel);
  })();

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
            <Link href="/account">
              {t.footer.account}
            </Link>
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
            <Link href="/account" onClick={() => setMenuOpen(false)}>
              {t.footer.account}
            </Link>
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

      {refCode && (
        <div className="notice-bar" role="status">
          <div className="wrap notice-inner">
            <div className="notice-text">
              <span className="notice-dot" aria-hidden="true" />
              <span>
                <strong>
                  {locale === 'zh' ? '已记录邀请码' : 'Partner invite applied'}: {refCode}
                </strong>
                {locale === 'zh'
                  ? ' · 下载客户端或注册时自动归因'
                  : ' · Attribution saved for 60 days'}
              </span>
            </div>
            <button
              type="button"
              className="notice-close"
              aria-label={t.noticeClose}
              onClick={() => setRefCode(null)}
            >
              <CloseIcon size={15} />
            </button>
          </div>
        </div>
      )}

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
                    href={heroPrimaryHref}
                    download={heroPrimaryDownload}
                    className="btn btn-primary"
                  >
                    <DownloadIcon size={16} />
                    <span>{heroPrimaryLabel}</span>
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
                <span>{detectedSummaryText}</span>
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
                        <span className="mono dl-version">
                          v{rel?.version || (meta.key === 'ios' ? '1.0.11' : '1.0.0')}
                        </span>
                        <span className="mono dl-size">
                          {meta.key === 'ios'
                            ? locale === 'zh' ? 'TestFlight 分发' : 'TestFlight'
                            : formatFileSize(rel?.file_size_bytes, locale)}
                        </span>
                      </div>

                      <div className="dl-changelog">
                        {meta.key === 'ios' && !rel
                          ? locale === 'zh'
                            ? '基于 Apple Network Extension 与低内存内核，点下方查看 TestFlight 安装方法。'
                            : 'Apple Network Extension + low-memory core. Click below for TestFlight install steps.'
                          : localizeReleaseChangelog(rel, locale)}
                      </div>

                      {meta.key === 'ios' ? (
                        <>
                          <button
                            type="button"
                            className={`btn btn-sm btn-full ${isRec ? 'btn-primary' : ''}`}
                            onClick={() => setIosModalOpen(true)}
                          >
                            <DownloadIcon size={14} />
                            <span>{meta.ctaLabel}</span>
                          </button>
                          <Link href="/download/ios" className="btn btn-sm btn-full">
                            <span>{locale === 'zh' ? '查看 TestFlight 安装教程' : 'TestFlight Install Guide'}</span>
                          </Link>
                        </>
                      ) : meta.key === 'macos' &&
                      rel?.arch === 'arm64' &&
                      rel.download_url?.includes('-arm64.dmg') ? (
                        <>
                          <a
                            href={getMacVariantUrl(rel, 'arm64')}
                            download={getMacVariantFileName(rel, 'arm64') || true}
                            className={`btn btn-sm btn-full ${isRec && macArchResolved === 'arm64' ? 'btn-primary' : ''}`}
                          >
                            <DownloadIcon size={14} />
                            <span>
                              {locale === 'zh'
                                ? `Apple Silicon M 系列${isRec && macArchResolved === 'arm64' ? '（匹配本机）' : ' (.dmg)'}`
                                : `Apple Silicon${isRec && macArchResolved === 'arm64' ? ' (Matches Mac)' : ' (.dmg)'}`}
                            </span>
                          </a>
                          <a
                            href={getMacVariantUrl(rel, 'x64')}
                            download={getMacVariantFileName(rel, 'x64') || true}
                            className={`btn btn-sm btn-full ${isRec && macArchResolved === 'x64' ? 'btn-primary' : ''}`}
                          >
                            <DownloadIcon size={14} />
                            <span>
                              {locale === 'zh'
                                ? `Intel 芯片版${isRec && macArchResolved === 'x64' ? '（匹配本机）' : ' (x64 .dmg)'}`
                                : `Intel Mac${isRec && macArchResolved === 'x64' ? ' (Matches Mac)' : ' (x64 .dmg)'}`}
                            </span>
                          </a>
                        </>
                      ) : (
                        <a
                          href={rel?.download_url || '#download'}
                          download={
                            rel && /\.(exe|msi|dmg|apk|hap|zip)$/i.test(rel.download_url || '')
                              ? rel.file_name || true
                              : undefined
                          }
                          target={
                            rel && /\.(exe|msi|dmg|apk|hap|zip)$/i.test(rel.download_url || '')
                              ? undefined
                              : '_blank'
                          }
                          rel={
                            rel && /\.(exe|msi|dmg|apk|hap|zip)$/i.test(rel.download_url || '')
                              ? undefined
                              : 'noreferrer'
                          }
                          className={`btn btn-sm btn-full ${isRec ? 'btn-primary' : ''}`}
                        >
                          <DownloadIcon size={14} />
                          <span>{meta.ctaLabel}</span>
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
              <Link href="/checkout" className="btn btn-sm">
                <span>{t.pricing.ctaTop}</span>
                <ArrowRightIcon size={14} />
              </Link>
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

                      <Link
                        href={`/checkout?plan=${encodeURIComponent(p.code)}`}
                        className={`btn btn-full ${featured ? 'btn-primary' : ''}`}
                      >
                        {t.pricing.cardCta}
                      </Link>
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
              <Link href="/account">{t.footer.account}</Link>
              <Link href="/privacy">{t.footer.privacy}</Link>
              <Link href="/terms">{t.footer.terms}</Link>
              <Link href="/refund">{t.footer.refund}</Link>
              <Link href="/no-logs">{t.footer.noLogs}</Link>
              <Link href="/affiliates">{t.footer.affiliates}</Link>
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

      <IosDownloadModal
        open={iosModalOpen}
        locale={locale}
        version={releases.find((r) => r.platform === 'ios')?.version || '1.0.11'}
        releaseUrl={releases.find((r) => r.platform === 'ios')?.download_url}
        onClose={() => setIosModalOpen(false)}
      />

      {toast && (
        <div className="toast" role="status" aria-live="polite">
          <CheckIcon size={15} />
          <span>{toast}</span>
        </div>
      )}
    </>
  );
}
