import Link from 'next/link';
import type { ReactNode } from 'react';

interface LegalPageShellProps {
  title: string;
  subtitle: string;
  updatedAt?: string;
  children: ReactNode;
}

export function LegalPageShell({
  title,
  subtitle,
  updatedAt = 'December 27, 2026',
  children,
}: LegalPageShellProps) {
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

          <nav className="nav-links" aria-label="Legal navigation">
            <Link href="/privacy">Privacy</Link>
            <Link href="/terms">Terms</Link>
            <Link href="/refund">Refunds</Link>
            <Link href="/no-logs">No-Logs</Link>
            <Link href="/affiliates">Affiliates</Link>
          </nav>

          <div className="nav-actions">
            <Link href="/#download" className="btn btn-primary btn-sm">
              Download App
            </Link>
          </div>
        </div>
      </header>

      <main className="section">
        <div className="wrap" style={{ maxWidth: 820 }}>
          <div style={{ marginBottom: 32 }}>
            <div className="eyebrow" style={{ marginBottom: 14 }}>
              <span className="eyebrow-dot" aria-hidden="true" />
              <span>Last updated: {updatedAt}</span>
            </div>
            <h1 style={{ fontSize: 'clamp(28px, 4vw, 40px)', lineHeight: 1.15, margin: '0 0 12px' }}>
              {title}
            </h1>
            <p className="section-sub" style={{ fontSize: 16 }}>
              {subtitle}
            </p>
          </div>

          <article
            className="card"
            style={{
              padding: '32px 28px',
              display: 'flex',
              flexDirection: 'column',
              gap: 20,
              color: 'var(--muted)',
              fontSize: 15,
              lineHeight: 1.72,
            }}
          >
            {children}
          </article>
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
              <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>
            </div>
          </div>
          <div className="footer-bottom">
            <span>© 2026 SwiftBird. Service not offered in restricted jurisdictions.</span>
            <Link href="/">Back to Home →</Link>
          </div>
        </div>
      </footer>
    </>
  );
}
