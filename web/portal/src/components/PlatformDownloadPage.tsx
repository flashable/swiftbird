'use client';

import { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { formatFileSize } from '../lib/i18n';
import { captureReferralFromURL } from '../lib/referral';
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

interface PlatformDownloadPageProps {
  platform: 'windows' | 'macos' | 'android' | 'ios';
  title: string;
  subtitle: string;
  requirements: string;
  ctaFallbackLabel: string;
  verifyCommand?: string;
  steps: string[];
  notes: string[];
}

export function PlatformDownloadPage({
  platform,
  title,
  subtitle,
  requirements,
  ctaFallbackLabel,
  verifyCommand,
  steps,
  notes,
}: PlatformDownloadPageProps) {
  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);
  const [release, setRelease] = useState<AppRelease | null>(null);
  const [copied, setCopied] = useState(false);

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
      <header className="site-nav scrolled">
        <div className="wrap nav-inner">
          <Link href="/" className="brand" aria-label="SwiftBird Home">
            <img src="/logo.svg" alt="" width={34} height={34} className="brand-logo" />
            <span className="brand-text">
              <span className="brand-title">SwiftBird</span>
              <span className="brand-sub">Smart VPN</span>
            </span>
          </Link>
          <nav className="nav-links" aria-label="Downloads">
            <Link href="/download/windows" className={platform === 'windows' ? 'active' : ''}>Windows</Link>
            <Link href="/download/macos" className={platform === 'macos' ? 'active' : ''}>macOS</Link>
            <Link href="/download/android" className={platform === 'android' ? 'active' : ''}>Android</Link>
            <Link href="/download/ios" className={platform === 'ios' ? 'active' : ''}>iOS</Link>
          </nav>
          <div className="nav-actions">
            <Link href="/checkout" className="btn btn-primary btn-sm">
              View Plans
            </Link>
          </div>
        </div>
      </header>

      <main className="section">
        <div className="wrap" style={{ maxWidth: 820 }}>
          <div className="card" style={{ padding: '32px 28px', marginBottom: 20 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 14, marginBottom: 16 }}>
              <span className="platform-icon-box" style={{ width: 46, height: 46 }}>
                <PlatformIcon platform={platform} size={24} />
              </span>
              <div>
                <h1 style={{ margin: 0, fontSize: 'clamp(24px, 3.6vw, 34px)' }}>{title}</h1>
                <div style={{ fontSize: 13, color: 'var(--muted)', marginTop: 4 }}>{requirements}</div>
              </div>
            </div>

            <p style={{ color: 'var(--muted)', fontSize: 15, lineHeight: 1.65, margin: '0 0 22px' }}>
              {subtitle}
            </p>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'center' }}>
              <a
                href={release?.download_url || '/#download'}
                download={isDirectBinary ? release?.file_name || true : undefined}
                className="btn btn-primary"
              >
                <DownloadIcon size={16} />
                <span>
                  {release?.version ? `${ctaFallbackLabel} v${release.version}` : ctaFallbackLabel}
                </span>
              </a>
              <Link href="/checkout" className="btn">
                30-Day Money-Back Plans
              </Link>
              {release && (
                <span className="mono" style={{ fontSize: 12, color: 'var(--subtle)' }}>
                  {formatFileSize(release.file_size_bytes, 'en')}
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
                  <span>{copied ? 'Copied SHA256' : `SHA256: ${release.sha256}`}</span>
                </button>
              </div>
            )}
          </div>

          <div className="card" style={{ padding: '26px 28px', display: 'flex', flexDirection: 'column', gap: 18 }}>
            <div>
              <h2 style={{ margin: '0 0 10px', fontSize: 18 }}>Quick Install</h2>
              <ol style={{ margin: 0, paddingLeft: 20, color: 'var(--muted)', lineHeight: 1.8 }}>
                {steps.map((s) => (
                  <li key={s}>{s}</li>
                ))}
              </ol>
            </div>

            {verifyCommand && (
              <div>
                <h2 style={{ margin: '0 0 8px', fontSize: 16 }}>Verify File Integrity (SHA256)</h2>
                <div className="cmd-box">
                  <code>{verifyCommand}</code>
                </div>
              </div>
            )}

            <div>
              <h2 style={{ margin: '0 0 8px', fontSize: 16 }}>Included with Every Build</h2>
              <ul style={{ margin: 0, paddingLeft: 20, color: 'var(--muted)', lineHeight: 1.8 }}>
                {notes.map((n) => (
                  <li key={n}>{n}</li>
                ))}
              </ul>
            </div>
          </div>
        </div>
      </main>

      <footer className="site-footer">
        <div className="wrap">
          <div className="footer-top">
            <div className="footer-brand">
              <strong>SwiftBird</strong>
              <span>Cross-Platform Smart VPN</span>
            </div>
            <div className="footer-links">
              <Link href="/">Home</Link>
              <Link href="/privacy">Privacy Policy</Link>
              <Link href="/terms">Terms of Service</Link>
              <Link href="/refund">Refund Policy</Link>
              <Link href="/no-logs">No-Logs</Link>
              <Link href="/affiliates">Affiliates</Link>
            </div>
          </div>
        </div>
      </footer>
    </>
  );
}
