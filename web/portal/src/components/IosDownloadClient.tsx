'use client';

import { useEffect, useMemo, useState } from 'react';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { captureReferralFromURL } from '../lib/referral';
import { usePortalLocale } from '../lib/useLocale';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { ArrowRightIcon, CheckIcon, CopyIcon, PlatformIcon } from './Icons';
import { APPLE_TESTFLIGHT_APP_STORE_URL, resolveTestFlightUrl } from './IosDownloadModal';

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
          <div className="card subpage-card">
            <div className="dl-subpage-hero" style={{ marginBottom: 22 }}>
              <span className="platform-icon-box dl-subpage-icon">
                <PlatformIcon platform="ios" size={26} />
              </span>
              <div>
                <h1 className="subpage-title" style={{ fontSize: 'clamp(22px, 3.2vw, 30px)', marginBottom: 4 }}>
                  {zh ? 'iOS 安装飞羽加速（2 步）' : 'Install SwiftBird on iOS (2 Steps)'}
                </h1>
                <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                  {`v${versionLabel} · iOS 15.0+ · TestFlight`}
                </div>
              </div>
            </div>

            <div className="ios-two-steps">
              <div className="ios-step-card">
                <div className="ios-step-head">
                  <span className="badge badge-accent">{zh ? '第一步' : 'Step 1'}</span>
                  <strong>{zh ? '检查是否已安装 TestFlight' : 'Check if TestFlight is installed'}</strong>
                </div>
                <p className="ios-step-desc">
                  {zh
                    ? '看看手机桌面有没有蓝底螺旋桨图标的「TestFlight」。没有的话，打开 App Store 搜索「TestFlight」下载安装。'
                    : 'Look for Apple’s TestFlight app on your iPhone. If missing, download it from the App Store first.'}
                </p>
                <a
                  href={zh ? 'https://apps.apple.com/cn/app/testflight/id899247664' : APPLE_TESTFLIGHT_APP_STORE_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="btn btn-sm"
                >
                  <span>{zh ? '前往 App Store 下载 TestFlight' : 'Get TestFlight on App Store'}</span>
                  <ArrowRightIcon size={13} />
                </a>
              </div>

              <div className="ios-step-card recommended">
                <div className="ios-step-head">
                  <span className="badge badge-ok">{zh ? '第二步' : 'Step 2'}</span>
                  <strong>{zh ? '在 TestFlight 中安装飞羽加速' : 'Install SwiftBird in TestFlight'}</strong>
                </div>
                <div className="ios-step2-body">
                  <div className="ios-qr-frame ios-qr-frame-sm">
                    <img
                      src="/testflight-qr.svg"
                      alt={zh ? 'TestFlight 安装二维码' : 'TestFlight install QR code'}
                      width={160}
                      height={160}
                    />
                  </div>
                  <div className="ios-step2-text">
                    <p className="ios-step-desc">
                      {zh
                        ? '用 iPhone 扫码或点下方按钮打开链接，会自动跳进 TestFlight，点击「接受 → 安装」即可使用。'
                        : 'Scan with your iPhone camera or tap below to open TestFlight, then tap Accept → Install.'}
                    </p>
                    <div className="ios-qr-actions" style={{ justifyContent: 'flex-start' }}>
                      <a href={tfUrl} target="_blank" rel="noreferrer" className="btn btn-primary">
                        <span>{zh ? '在 TestFlight 中打开' : 'Open in TestFlight'}</span>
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
            </div>
          </div>
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
