'use client';

import { useEffect, useMemo, useState } from 'react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { captureReferralFromURL } from '../lib/referral';
import { usePortalLocale } from '../lib/useLocale';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { ArrowRightIcon, CheckIcon, CopyIcon, PlatformIcon } from './Icons';
import { resolveTestFlightUrl } from './IosDownloadModal';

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

export function IosDownloadClient() {
  const titles = useMemo(
    () => ({
      zh: 'iOS 下载（TestFlight）— 飞羽加速 SwiftBird',
      en: 'Download SwiftBird for iOS (TestFlight)',
    }),
    [],
  );
  const { locale, setLocale } = usePortalLocale(titles);
  const zh = locale === 'zh';

  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);
  const [release, setRelease] = useState<AppRelease | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    captureReferralFromURL();
    void client
      .listLatestReleases()
      .then((res) => {
        const match = (res.releases || []).find((r) => r.platform === 'ios') || null;
        setRelease(match);
      })
      .catch(() => {});
  }, [client]);

  const tfUrl = resolveTestFlightUrl(release?.download_url);
  const versionLabel = release?.version || '1.0.11';

  return (
    <>
      <SiteHeader
        locale={locale}
        onLocaleChange={setLocale}
        navItems={[
          { href: '/download/windows', label: 'Windows' },
          { href: '/download/macos', label: 'macOS' },
          { href: '/download/android', label: 'Android' },
          { href: '/download/ios', label: 'iOS', active: true },
        ]}
        ctaHref="/checkout"
        ctaLabel={zh ? '查看套餐' : 'View Plans'}
      />

      <main className="subpage-main">
        <div className="wrap subpage-narrow">
          <div className="card subpage-card" style={{ textAlign: 'center' }}>
            <div className="dl-subpage-hero" style={{ justifyContent: 'center' }}>
              <span className="platform-icon-box dl-subpage-icon">
                <PlatformIcon platform="ios" size={26} />
              </span>
              <div style={{ textAlign: 'left' }}>
                <h1 className="subpage-title" style={{ fontSize: 'clamp(22px, 3.2vw, 30px)', marginBottom: 4 }}>
                  {zh ? '飞羽加速 iOS 版' : 'SwiftBird for iOS'}
                </h1>
                <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                  {`v${versionLabel} · iOS 15.0+ · TestFlight`}
                </div>
              </div>
            </div>

            <div className="ios-qr-panel">
              <div className="ios-qr-frame">
                <img
                  src="/testflight-qr.svg"
                  alt={zh ? 'TestFlight 安装二维码' : 'TestFlight install QR code'}
                  width={200}
                  height={200}
                />
              </div>
              <ol className="ios-steps-simple">
                <li>{zh ? '先在 App Store 装好官方「TestFlight」' : 'Install Apple TestFlight from the App Store'}</li>
                <li>{zh ? '用 iPhone 扫码或点下方按钮，接受并安装' : 'Scan with iPhone or tap below, then Accept → Install'}</li>
              </ol>
              <div className="ios-qr-actions">
                <a href={tfUrl} target="_blank" rel="noreferrer" className="btn btn-primary">
                  <span>{zh ? '前往 TestFlight 安装' : 'Open in TestFlight'}</span>
                  <ArrowRightIcon size={14} />
                </a>
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    void navigator.clipboard.writeText(tfUrl);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 2000);
                  }}
                >
                  {copied ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
                  <span>{copied ? (zh ? '已复制链接' : 'Copied') : (zh ? '复制链接' : 'Copy link')}</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
