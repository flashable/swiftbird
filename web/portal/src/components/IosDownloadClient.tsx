'use client';

import { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { SwiftBirdApiClient } from '@swiftbird/api-sdk';
import type { AppRelease } from '@swiftbird/shared-types';
import { captureReferralFromURL } from '../lib/referral';
import { usePortalLocale } from '../lib/useLocale';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { ArrowRightIcon, CheckIcon, CopyIcon, DownloadIcon, PlatformIcon } from './Icons';
import {
  IOS_GITHUB_RELEASE_URL,
  resolveAppStoreUrl,
  resolveTestFlightUrl,
} from './IosDownloadModal';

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
      zh: 'iOS / iPadOS 下载与 TestFlight 安装说明 — 飞羽加速 SwiftBird',
      en: 'Download SwiftBird VPN for iOS (TestFlight) — SwiftBird',
    }),
    [],
  );
  const { locale, setLocale } = usePortalLocale(titles);
  const zh = locale === 'zh';

  const client = useMemo(() => new SwiftBirdApiClient(resolveApiBase()), []);
  const [release, setRelease] = useState<AppRelease | null>(null);
  const [copiedLink, setCopiedLink] = useState(false);

  useEffect(() => {
    captureReferralFromURL();
    void client
      .listLatestReleases()
      .then((res) => {
        const match = (res.releases || []).find((r) => r.platform === 'ios') || null;
        setRelease(match);
      })
      .catch(() => {
        // Keep static SEO content intact on transient network failure
      });
  }, [client]);

  const tfUrl = resolveTestFlightUrl(release?.download_url);
  const storeUrl = resolveAppStoreUrl(release?.download_url);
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
          <div className="card subpage-card" style={{ marginBottom: 20 }}>
            <div className="dl-subpage-hero">
              <span className="platform-icon-box dl-subpage-icon">
                <PlatformIcon platform="ios" size={26} />
              </span>
              <div>
                <h1 className="subpage-title" style={{ fontSize: 'clamp(24px, 3.6vw, 34px)', marginBottom: 4 }}>
                  {zh ? '飞羽加速 iOS / iPadOS 版' : 'SwiftBird for iOS & iPadOS'}
                </h1>
                <div style={{ fontSize: 13, color: 'var(--muted)' }}>
                  {zh
                    ? `v${versionLabel} · iOS 15.0+ · TestFlight 官方签名分发`
                    : `v${versionLabel} · iOS 15.0+ · Signed TestFlight distribution`}
                </div>
              </div>
            </div>

            <p style={{ color: 'var(--muted)', fontSize: 15, lineHeight: 1.65, margin: '0 0 22px' }}>
              {zh
                ? '基于 Apple Network Extension 与 sing-box 低内存内核构建，安装 TestFlight 后即可一键连接，与 Windows / macOS / Android 账号通用。'
                : 'Built on Apple Network Extension with a low-memory sing-box core. Install via TestFlight for one-tap connection synced with Windows, macOS, and Android.'}
            </p>

            <div className="ios-option-grid" style={{ marginBottom: 18 }}>
              <div className="ios-option-card recommended">
                <div className="ios-option-top">
                  <span className="ios-option-title">{zh ? 'TestFlight 版（推荐）' : 'TestFlight Beta'}</span>
                  <span className="badge badge-accent">
                    {tfUrl ? (zh ? '已开放' : 'Open') : (zh ? '内测中' : 'Invite Only')}
                  </span>
                </div>
                <p className="ios-option-desc">
                  {tfUrl
                    ? zh
                      ? '请使用 iPhone Safari 打开下方链接接受测试并安装。'
                      : 'Open the link below in iPhone Safari to accept and install.'
                    : zh
                      ? 'v1.0.11 (112) 已上架 TestFlight 内部测试；公开邀请链接待 Beta 审核通过后开放。'
                      : 'v1.0.11 (112) is live in TestFlight internal testing. Public join link opens after Beta review.'}
                </p>
                {tfUrl ? (
                  <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                    <a href={tfUrl} target="_blank" rel="noreferrer" className="btn btn-sm btn-primary" style={{ flex: 1 }}>
                      <span>{zh ? '前往 TestFlight 安装' : 'Open in TestFlight'}</span>
                      <ArrowRightIcon size={13} />
                    </a>
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() => {
                        void navigator.clipboard.writeText(tfUrl);
                        setCopiedLink(true);
                        setTimeout(() => setCopiedLink(false), 2000);
                      }}
                    >
                      {copiedLink ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
                      <span>{copiedLink ? (zh ? '已复制' : 'Copied') : (zh ? '复制链接' : 'Copy')}</span>
                    </button>
                  </div>
                ) : (
                  <a href={IOS_GITHUB_RELEASE_URL} target="_blank" rel="noreferrer" className="btn btn-sm btn-primary btn-full">
                    <DownloadIcon size={14} />
                    <span>{zh ? '查看 GitHub v1.0.11 与 .ipa 归档' : 'View GitHub v1.0.11 & .ipa'}</span>
                  </a>
                )}
              </div>

              <div className="ios-option-card">
                <div className="ios-option-top">
                  <span className="ios-option-title">{zh ? 'App Store 版' : 'App Store'}</span>
                  <span className="badge">
                    {storeUrl ? (zh ? '正式版' : 'Release') : (zh ? '即将上架' : 'Coming Soon')}
                  </span>
                </div>
                <p className="ios-option-desc">
                  {storeUrl
                    ? zh
                      ? '前往官方 App Store 下载安装。'
                      : 'Download directly from Apple App Store.'
                    : zh
                      ? '正式版筹备中，请先通过 TestFlight 渠道安装体验。'
                      : 'Store listing coming soon. Please install via TestFlight for now.'}
                </p>
                {storeUrl ? (
                  <a href={storeUrl} target="_blank" rel="noreferrer" className="btn btn-sm btn-full">
                    <span>{zh ? '前往 App Store' : 'Get on App Store'}</span>
                    <ArrowRightIcon size={13} />
                  </a>
                ) : (
                  <button type="button" className="btn btn-sm btn-full" disabled>
                    {zh ? '暂未上架' : 'Coming Soon'}
                  </button>
                )}
              </div>
            </div>

            <div className="dl-subpage-actions">
              <Link href="/checkout" className="btn btn-sm">
                {zh ? '查看套餐方案' : 'View Plans'}
              </Link>
              <a href={IOS_GITHUB_RELEASE_URL} target="_blank" rel="noreferrer" className="btn btn-sm">
                <ArrowRightIcon size={13} />
                <span>{zh ? 'GitHub Release 下载页' : 'GitHub Releases'}</span>
              </a>
            </div>
          </div>

          <div className="card legal-article">
            <section>
              <h2>{zh ? 'TestFlight 安装步骤（约 1 分钟）' : 'TestFlight Install Guide'}</h2>
              <ol>
                <li>
                  {zh
                    ? '在 iPhone 的 App Store 搜索并安装苹果官方「TestFlight」（蓝底螺旋桨图标）。'
                    : 'Search for "TestFlight" in the App Store on your iPhone and install Apple’s official app.'}
                </li>
                <li>
                  {tfUrl
                    ? zh
                      ? '使用 iPhone 自带的 Safari 浏览器打开本页，点击「前往 TestFlight 安装」。'
                      : 'Open this page in iPhone Safari and tap "Open in TestFlight".'
                    : zh
                      ? '收到测试邀请邮件后，在 iPhone 上点击邮件中的「View in TestFlight」（公开链接审核通过后可直接点击免邀请加入）。'
                      : 'After receiving an invitation email, tap "View in TestFlight" on your iPhone.'}
                </li>
                <li>
                  {zh
                    ? '在 TestFlight 内点击「接受 → 安装」，完成后桌面出现飞羽加速蓝图标。'
                    : 'Tap Accept → Install inside TestFlight. SwiftBird will appear on your Home Screen.'}
                </li>
                <li>
                  {zh
                    ? '首次打开允许「无线数据 / VPN 配置」权限，即可登录账号或自动领取体验流量连接。'
                    : 'Allow network access and approve the iOS VPN configuration prompt on first connect.'}
                </li>
              </ol>
            </section>

            <section>
              <h2>{zh ? '常见问题' : 'FAQ'}</h2>
              <ul>
                <li>
                  <strong>{zh ? '收不到 TestFlight 邀请邮件？' : 'Did not receive the invite email?'}</strong>{' '}
                  {zh
                    ? 'QQ 邮箱容易拦截苹果发信，请先查垃圾箱和收信拦截记录，搜索 TestFlight 或把 no_reply@email.apple.com 加入白名单。'
                    : 'Check your spam folder and allowlist no_reply@email.apple.com.'}
                </li>
                <li>
                  <strong>{zh ? 'iPhone 登录的 Apple ID 与收信邮箱不一致？' : 'Different Apple ID on iPhone?'}</strong>{' '}
                  {zh
                    ? '不需要切换 Apple ID。找到邀请邮件里的 8 位兑换码，打开 TestFlight → 右上角「兑换」输入即可安装。'
                    : 'No need to switch Apple IDs. Copy the 8-character redeem code from the email and paste it under Redeem in TestFlight.'}
                </li>
                <li>
                  <strong>{zh ? 'GitHub 上的 .ipa 文件可以直接点开安装吗？' : 'Can I sideload the .ipa from GitHub directly?'}</strong>{' '}
                  {zh
                    ? '不可以。GitHub 上传的是 Apple App Store / TestFlight 正式签名包（供归档校验与重签核对），普通 iPhone 必须通过 TestFlight 安装才能正常启用 Network Extension 隧道。'
                    : 'No. The GitHub .ipa is signed for App Store Connect / TestFlight distribution. Regular iPhones must install through TestFlight so Network Extension entitlements work properly.'}
                </li>
              </ul>
            </section>
          </div>
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
