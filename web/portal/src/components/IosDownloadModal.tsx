'use client';

import { useEffect, useState } from 'react';
import type { Locale } from '../lib/i18n';
import { ArrowRightIcon, CheckIcon, CloseIcon, CopyIcon } from './Icons';

export const IOS_TESTFLIGHT_PUBLIC_URL = (
  process.env.NEXT_PUBLIC_IOS_TESTFLIGHT_URL || 'https://testflight.apple.com/join/Zu5eeU9V'
).trim();

export const APPLE_TESTFLIGHT_APP_STORE_URL = 'https://apps.apple.com/app/testflight/id899247664';

export function resolveTestFlightUrl(releaseUrl?: string): string {
  const candidate = (releaseUrl || '').trim();
  if (candidate.startsWith('https://testflight.apple.com/')) return candidate;
  return IOS_TESTFLIGHT_PUBLIC_URL;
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
  const [copied, setCopied] = useState(false);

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
      <div className="modal-card ios-modal-card ios-modal-simple">
        <div className="modal-head">
          <div>
            <h3 id="ios-modal-title" className="modal-title">
              {zh ? 'iOS 安装飞羽加速（2 步）' : 'Install SwiftBird on iOS (2 Steps)'}
            </h3>
            <p className="modal-sub">
              {zh
                ? `飞羽加速 v${version || '1.0.11'} · 支持 iOS 15.0+`
                : `SwiftBird v${version || '1.0.11'} · iOS 15.0+`}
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
                  width={132}
                  height={132}
                />
              </div>
              <div className="ios-step2-text">
                <p className="ios-step-desc">
                  {zh
                    ? '用 iPhone 扫码或点下方按钮打开链接，会自动跳进 TestFlight，点「接受 → 安装」即可。'
                    : 'Scan with your iPhone camera or tap below to open TestFlight, then tap Accept → Install.'}
                </p>
                <div className="ios-qr-actions" style={{ justifyContent: 'flex-start' }}>
                  <a href={tfUrl} target="_blank" rel="noreferrer" className="btn btn-sm btn-primary">
                    <span>{zh ? '在 TestFlight 中打开' : 'Open in TestFlight'}</span>
                    <ArrowRightIcon size={13} />
                  </a>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => {
                      void navigator.clipboard.writeText(tfUrl);
                      setCopied(true);
                      setTimeout(() => setCopied(false), 2000);
                    }}
                  >
                    {copied ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
                    <span>{copied ? (zh ? '已复制' : 'Copied') : (zh ? '复制链接' : 'Copy')}</span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
