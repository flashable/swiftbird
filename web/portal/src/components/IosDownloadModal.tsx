'use client';

import { useEffect } from 'react';
import Link from 'next/link';
import type { Locale } from '../lib/i18n';
import { ArrowRightIcon, CloseIcon, PlatformIcon } from './Icons';

export const IOS_TESTFLIGHT_PUBLIC_URL = (process.env.NEXT_PUBLIC_IOS_TESTFLIGHT_URL || 'https://testflight.apple.com/join/Zu5eeU9V').trim();
export const IOS_APP_STORE_URL = (process.env.NEXT_PUBLIC_IOS_APP_STORE_URL || '').trim();
export const IOS_GITHUB_RELEASE_URL = 'https://github.com/flashable/swiftbird/releases/tag/v1.0.11';

export function resolveTestFlightUrl(releaseUrl?: string): string {
  const candidate = (releaseUrl || '').trim();
  if (candidate.startsWith('https://testflight.apple.com/')) return candidate;
  if (IOS_TESTFLIGHT_PUBLIC_URL.startsWith('https://testflight.apple.com/')) return IOS_TESTFLIGHT_PUBLIC_URL;
  return '';
}

export function resolveAppStoreUrl(releaseUrl?: string): string {
  const candidate = (releaseUrl || '').trim();
  if (candidate.startsWith('https://apps.apple.com/') && !candidate.includes('id000000000')) {
    return candidate;
  }
  if (IOS_APP_STORE_URL.startsWith('https://apps.apple.com/') && !IOS_APP_STORE_URL.includes('id000000000')) {
    return IOS_APP_STORE_URL;
  }
  return '';
}

interface IosDownloadModalProps {
  open: boolean;
  locale: Locale;
  version?: string;
  releaseUrl?: string;
  onClose: () => void;
}

export function IosDownloadModal({
  open,
  locale,
  version,
  releaseUrl,
  onClose,
}: IosDownloadModalProps) {
  const zh = locale === 'zh';
  const tfUrl = resolveTestFlightUrl(releaseUrl);
  const storeUrl = resolveAppStoreUrl(releaseUrl);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="ios-modal-title"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="modal-card ios-modal-card">
        <div className="modal-head">
          <div>
            <h3 id="ios-modal-title" className="modal-title">
              {zh ? '选择 iOS 下载方式' : 'Choose iOS Install Method'}
            </h3>
            <p className="modal-sub">
              {zh
                ? `飞羽加速 iOS 版${version ? ` v${version}` : ''} · 支持 iOS 15.0 及以上`
                : `SwiftBird for iOS${version ? ` v${version}` : ''} · iOS 15.0 or later`}
            </p>
          </div>
          <button
            type="button"
            className="notice-close"
            aria-label={zh ? '关闭弹窗' : 'Close dialog'}
            onClick={onClose}
          >
            <CloseIcon size={18} />
          </button>
        </div>

        <div className="ios-option-grid">
          <div className="ios-option-card recommended">
            <div className="ios-option-top">
              <span className="platform-icon-box ios-tf-icon" aria-hidden="true">
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M12 12c-2.5 0-4.5-2-4.5-4.5a4.5 4.5 0 0 1 9 0" />
                  <path d="M12 12c0 2.5-2 4.5-4.5 4.5a4.5 4.5 0 0 1 0-9" />
                  <path d="M12 12c2.5 0 4.5 2 4.5 4.5a4.5 4.5 0 0 1-9 0" />
                  <path d="M12 12c0-2.5 2-4.5 4.5-4.5a4.5 4.5 0 0 1 0 9" />
                  <circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none" />
                </svg>
              </span>
              <span className="badge badge-accent">
                {zh ? '推荐' : 'Recommended'}
              </span>
            </div>
            <div className="ios-option-title">
              {zh ? 'TestFlight 版' : 'TestFlight Beta'}
            </div>
            <p className="ios-option-desc">
              {tfUrl
                ? zh
                  ? '官方测试通道，Safari 打开链接即可一键安装。'
                  : 'Official Apple beta channel. Open on iPhone Safari to install.'
                : zh
                  ? '内测包已上架 TestFlight，公开邀请链接审核通过后将在此直接开放。'
                  : 'Build is live on TestFlight. Public invite link will open here after Beta review.'}
            </p>
            {tfUrl ? (
              <a
                href={tfUrl}
                target="_blank"
                rel="noreferrer"
                className="btn btn-sm btn-primary btn-full"
              >
                <span>{zh ? '前往 TestFlight 安装' : 'Open in TestFlight'}</span>
                <ArrowRightIcon size={13} />
              </a>
            ) : (
              <Link href="/download/ios" className="btn btn-sm btn-primary btn-full" onClick={onClose}>
                <span>{zh ? '查看 TestFlight 安装步骤' : 'View TestFlight Guide'}</span>
              </Link>
            )}
          </div>

          <div className="ios-option-card">
            <div className="ios-option-top">
              <span className="platform-icon-box" aria-hidden="true">
                <PlatformIcon platform="ios" size={20} />
              </span>
              <span className="badge">
                {storeUrl ? (zh ? '正式版' : 'Release') : (zh ? '即将上架' : 'Coming Soon')}
              </span>
            </div>
            <div className="ios-option-title">
              {zh ? 'App Store 版' : 'App Store'}
            </div>
            <p className="ios-option-desc">
              {storeUrl
                ? zh
                  ? '通过 Apple App Store 下载并自动更新。'
                  : 'Download and auto-update via Apple App Store.'
                : zh
                  ? '正式版正在筹备上架，目前请优先使用左侧 TestFlight 安装体验。'
                  : 'App Store listing is in preparation. Use TestFlight for early access.'}
            </p>
            {storeUrl ? (
              <a
                href={storeUrl}
                target="_blank"
                rel="noreferrer"
                className="btn btn-sm btn-full"
              >
                <span>{zh ? '前往 App Store' : 'Get on App Store'}</span>
                <ArrowRightIcon size={13} />
              </a>
            ) : (
              <button type="button" className="btn btn-sm btn-full" disabled>
                {zh ? '暂未上架' : 'Not Available Yet'}
              </button>
            )}
          </div>
        </div>

        <div className="ios-steps-box">
          <div className="ios-steps-title">
            {zh ? 'TestFlight 快速安装（3 步）' : 'TestFlight Quick Install (3 Steps)'}
          </div>
          <ol className="ios-steps-list">
            <li>
              {zh
                ? '在 iPhone 的 App Store 搜索并安装苹果官方「TestFlight」。'
                : 'Install Apple’s official TestFlight app from the App Store on your iPhone.'}
            </li>
            <li>
              {tfUrl
                ? zh
                  ? '用 iPhone Safari 打开上方 TestFlight 链接（或扫描教程页二维码）。'
                  : 'Open the TestFlight link above in iPhone Safari.'
                : zh
                  ? '打开内测邀请邮件点击「View in TestFlight」（若 Apple ID 不同，在 TestFlight 右上角「兑换」输入邮件中的兑换码）。'
                  : 'Open your invite email and tap "View in TestFlight" (or use Redeem Code in TestFlight).'}
            </li>
            <li>
              {zh
                ? '点「接受 → 安装」，首次打开允许联网，点击连接时允许添加 VPN 配置即可使用。'
                : 'Tap Accept → Install. Allow network access and the iOS VPN configuration prompt on first connect.'}
            </li>
          </ol>
          <div className="ios-modal-foot">
            <Link href="/download/ios" className="link-btn" onClick={onClose}>
              {zh ? '查看完整 iOS 安装说明与常见问题 →' : 'Full iOS install guide & FAQ →'}
            </Link>
            <a href={IOS_GITHUB_RELEASE_URL} target="_blank" rel="noreferrer" className="link-btn">
              {zh ? 'GitHub 版本与 .ipa 归档' : 'GitHub Release & .ipa'}
            </a>
          </div>
        </div>
      </div>
    </div>
  );
}
