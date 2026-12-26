'use client';

import { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { formatFileSize, type Locale } from '../lib/i18n';
import { captureReferralFromURL } from '../lib/referral';
import { usePortalLocale } from '../lib/useLocale';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { CheckIcon, CopyIcon, DownloadIcon, PlatformIcon } from './Icons';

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

export interface PlatformDownloadCopy {
  title: string;
  subtitle: string;
  requirements: string;
  ctaFallbackLabel: string;
  steps: string[];
  notes: string[];
}

interface PlatformDownloadPageProps {
  platform: 'windows' | 'macos' | 'android' | 'ios';
  verifyCommand?: string;
  copy: Record<Locale, PlatformDownloadCopy>;
}

export function PlatformDownloadPage({
  platform,
  verifyCommand,
  copy,
}: PlatformDownloadPageProps) {
  const titles = useMemo(
    () => ({
      zh: `${copy.zh.title} — 飞羽加速 SwiftBird`,
      en: `${copy.en.title} — SwiftBird`,
    }),
    [copy.en.title, copy.zh.title],
  );
  const { locale, setLocale } = usePortalLocale(titles);
  const t = copy[locale];
  const zh = locale === 'zh';

  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);
  const [release, setRelease] = useState<AppRelease | null>(null);
  const [copied, setCopied] = useState(false);
  const [copiedCmd, setCopiedCmd] = useState(false);

  useEffect(() => {
    captureReferralFromURL();
    void client
      .listLatestReleases()
      .then((res) => {
        const match = (res.releases || []).find((r) => r.platform === platform) || null;
        setRelease(match);
      })
      .catch(() => {
        // Keep static SEO content intact on transient network failure
      });
  }, [client, platform]);

  const isDirectBinary = Boolean(release && /\.(exe|msi|dmg|apk|zip)$/i.test(release.download_url || ''));

  return (
    <>
      <SiteHeader
        locale={locale}
        onLocaleChange={setLocale}
        navItems={[
          { href: '/download/windows', label: 'Windows', active: platform === 'windows' },
          { href: '/download/macos', label: 'macOS', active: platform === 'macos' },
          { href: '/download/android', label: 'Android', active: platform === 'android' },
          { href: '/download/ios', label: 'iOS', active: platform === 'ios' },
        ]}
        ctaHref="/checkout"
        ctaLabel={zh ? '查看套餐' : 'View Plans'}
      />

      <main className="subpage-main">
        <div className="wrap subpage-narrow">
          <div className="card subpage-card" style={{ marginBottom: 20 }}>
            <div className="dl-subpage-hero">
              <span className="platform-icon-box dl-subpage-icon">
                <PlatformIcon platform={platform} size={26} />
              </span>
              <div>
                <h1 className="subpage-title" style={{ fontSize: 'clamp(24px, 3.6vw, 34px)', marginBottom: 4 }}>
                  {t.title}
                </h1>
                <div style={{ fontSize: 13, color: 'var(--muted)' }}>{t.requirements}</div>
              </div>
            </div>

            <p style={{ color: 'var(--muted)', fontSize: 15, lineHeight: 1.65, margin: '0 0 22px' }}>
              {t.subtitle}
            </p>

            <div className="dl-subpage-actions">
              <a
                href={release?.download_url || '/#download'}
                download={isDirectBinary ? release?.file_name || true : undefined}
                className="btn btn-primary"
              >
                <DownloadIcon size={16} />
                <span>
                  {release?.version ? `${t.ctaFallbackLabel} v${release.version}` : t.ctaFallbackLabel}
                </span>
              </a>
              <Link href="/checkout" className="btn">
                {zh ? '30 天退款保障方案' : '30-Day Money-Back Plans'}
              </Link>
              {release && (
                <span className="mono" style={{ fontSize: 12, color: 'var(--subtle)' }}>
                  {formatFileSize(release.file_size_bytes, locale)}
                </span>
              )}
            </div>

            {release?.sha256 && (
              <div style={{ marginTop: 18 }}>
                <button
                  type="button"
                  className={`mono sha-btn ${copied ? 'copied' : ''}`}
                  onClick={() => {
                    void navigator.clipboard.writeText(release.sha256);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 2000);
                  }}
                >
                  {copied ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
                  <span>
                    {copied
                      ? zh ? '已复制 SHA256' : 'Copied SHA256'
                      : `SHA256: ${release.sha256}`}
                  </span>
                </button>
              </div>
            )}
          </div>

          <div className="card legal-article">
            <section>
              <h2>{zh ? '快速安装步骤' : 'Quick Install'}</h2>
              <ol>
                {t.steps.map((s) => (
                  <li key={s}>{s}</li>
                ))}
              </ol>
            </section>

            {verifyCommand && (
              <section>
                <h2>{zh ? '校验安装包完整性 (SHA256)' : 'Verify File Integrity (SHA256)'}</h2>
                <div className="cmd-box">
                  <code>{verifyCommand}</code>
                  <button
                    type="button"
                    className={`cmd-copy ${copiedCmd ? 'copied' : ''}`}
                    onClick={() => {
                      void navigator.clipboard.writeText(verifyCommand);
                      setCopiedCmd(true);
                      setTimeout(() => setCopiedCmd(false), 2000);
                    }}
                  >
                    {copiedCmd ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
                    <span>{copiedCmd ? (zh ? '已复制' : 'Copied') : (zh ? '复制' : 'Copy')}</span>
                  </button>
                </div>
              </section>
            )}

            <section>
              <h2>{zh ? '全版本内置特性' : 'Included with Every Build'}</h2>
              <ul>
                {t.notes.map((n) => (
                  <li key={n}>{n}</li>
                ))}
              </ul>
            </section>
          </div>
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
