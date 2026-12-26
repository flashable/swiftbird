'use client';

import Link from 'next/link';
import type { Locale } from '../lib/i18n';

interface SiteFooterProps {
  locale: Locale;
}

export function SiteFooter({ locale }: SiteFooterProps) {
  const zh = locale === 'zh';
  return (
    <footer className="site-footer">
      <div className="wrap">
        <div className="footer-top">
          <div className="footer-brand">
            <strong>{zh ? '飞羽加速 SwiftBird' : 'SwiftBird'}</strong>
            <span>{zh ? '跨平台智能网络工具' : 'Cross-Platform Smart VPN'}</span>
          </div>
          <div className="footer-links">
            <Link href="/">{zh ? '首页' : 'Home'}</Link>
            <Link href="/account">{zh ? '我的账号' : 'Manage Account'}</Link>
            <Link href="/privacy">{zh ? '隐私政策' : 'Privacy Policy'}</Link>
            <Link href="/terms">{zh ? '服务条款' : 'Terms of Service'}</Link>
            <Link href="/refund">{zh ? '退款政策' : 'Refund Policy'}</Link>
            <Link href="/no-logs">{zh ? '无日志说明' : 'No-Logs'}</Link>
            <Link href="/affiliates">{zh ? '联盟合作' : 'Affiliates'}</Link>
            <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>
          </div>
        </div>
        <div className="footer-bottom">
          <span>
            {zh
              ? '© 2026 SwiftBird · 仅面向合规海外地区提供服务'
              : '© 2026 SwiftBird · Service not offered in restricted jurisdictions.'}
          </span>
          <Link href="/">{zh ? '返回首页 →' : 'Back to Home →'}</Link>
        </div>
      </div>
    </footer>
  );
}
