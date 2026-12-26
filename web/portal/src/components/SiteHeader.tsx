'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import type { Locale } from '../lib/i18n';
import { CloseIcon, GlobeIcon, MenuIcon } from './Icons';

export interface NavItem {
  href: string;
  label: string;
  active?: boolean;
}

interface SiteHeaderProps {
  locale: Locale;
  onLocaleChange: (next: Locale) => void;
  subtitle?: string;
  navItems: NavItem[];
  ctaHref?: string;
  ctaLabel?: string;
  rightText?: string;
  onSignOut?: () => void;
  signOutLabel?: string;
}

export function SiteHeader({
  locale,
  onLocaleChange,
  subtitle,
  navItems,
  ctaHref,
  ctaLabel,
  rightText,
  onSignOut,
  signOutLabel,
}: SiteHeaderProps) {
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    if (!menuOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenuOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [menuOpen]);

  const brandTitle = locale === 'zh' ? '飞羽加速' : 'SwiftBird';
  const brandSub = subtitle || (locale === 'zh' ? 'SwiftBird' : 'Smart VPN');

  return (
    <header className="site-nav scrolled">
      <div className="wrap nav-inner">
        <Link href="/" className="brand" aria-label={brandTitle}>
          <img src="/logo.svg" alt="" width={34} height={34} className="brand-logo" />
          <span className="brand-text">
            <span className="brand-title">{brandTitle}</span>
            <span className="brand-sub">{brandSub}</span>
          </span>
        </Link>

        <nav className="nav-links" aria-label={locale === 'zh' ? '主导航' : 'Main navigation'}>
          {navItems.map((item) => (
            <Link key={item.href} href={item.href} className={item.active ? 'active' : ''}>
              {item.label}
            </Link>
          ))}
        </nav>

        <div className="nav-actions">
          {rightText && <span className="nav-user-pill">{rightText}</span>}

          <div className="lang-switch" role="group" aria-label={locale === 'zh' ? '切换语言' : 'Switch language'}>
            <span className="lang-icon">
              <GlobeIcon size={14} />
            </span>
            <button
              type="button"
              className={`lang-btn ${locale === 'zh' ? 'active' : ''}`}
              aria-pressed={locale === 'zh'}
              onClick={() => onLocaleChange('zh')}
            >
              中
            </button>
            <button
              type="button"
              className={`lang-btn ${locale === 'en' ? 'active' : ''}`}
              aria-pressed={locale === 'en'}
              onClick={() => onLocaleChange('en')}
            >
              EN
            </button>
          </div>

          {onSignOut && signOutLabel && (
            <button type="button" className="btn btn-sm nav-cta-desktop" onClick={onSignOut}>
              {signOutLabel}
            </button>
          )}

          {ctaHref && ctaLabel && (
            <Link href={ctaHref} className="btn btn-primary btn-sm nav-cta-desktop">
              {ctaLabel}
            </Link>
          )}

          <button
            type="button"
            className="menu-toggle"
            aria-label={menuOpen ? (locale === 'zh' ? '关闭菜单' : 'Close menu') : (locale === 'zh' ? '打开菜单' : 'Open menu')}
            aria-expanded={menuOpen}
            onClick={() => setMenuOpen((v) => !v)}
          >
            {menuOpen ? <CloseIcon size={18} /> : <MenuIcon size={20} />}
          </button>
        </div>
      </div>

      <div className={`mobile-menu ${menuOpen ? 'open' : ''}`}>
        <div className="mobile-menu-links">
          {navItems.map((item) => (
            <Link key={item.href} href={item.href} onClick={() => setMenuOpen(false)}>
              {item.label}
            </Link>
          ))}
        </div>
        {onSignOut && signOutLabel && (
          <button
            type="button"
            className="btn btn-full"
            onClick={() => {
              setMenuOpen(false);
              onSignOut();
            }}
          >
            {signOutLabel}
          </button>
        )}
        {ctaHref && ctaLabel && (
          <Link href={ctaHref} className="btn btn-primary btn-full" onClick={() => setMenuOpen(false)}>
            {ctaLabel}
          </Link>
        )}
      </div>
    </header>
  );
}
