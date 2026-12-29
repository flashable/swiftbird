'use client';

import { useEffect, useState } from 'react';
import type { Locale } from '../lib/i18n';
import { ArrowRightIcon, CheckIcon, CloseIcon, CopyIcon } from './Icons';

export const IOS_TESTFLIGHT_PUBLIC_URL = (
  process.env.NEXT_PUBLIC_IOS_TESTFLIGHT_URL || 'https://testflight.apple.com/join/Zu5eeU9V'
).trim();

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
              {zh ? 'iPhone 扫码安装（TestFlight）' : 'Install on iPhone (TestFlight)'}
            </h3>
            <p className="modal-sub">
              {zh
                ? `飞羽加速 iOS 版${version ? ` v${version}` : ''} · 支持 iOS 15.0+`
                : `SwiftBird for iOS${version ? ` v${version}` : ''} · iOS 15.0+`}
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

        <div className="ios-qr-panel">
          <div className="ios-qr-frame">
            <img
              src="/testflight-qr.svg"
              alt={zh ? 'TestFlight 安装二维码' : 'TestFlight install QR code'}
              width={180}
              height={180}
            />
          </div>
          <ol className="ios-steps-simple">
            <li>{zh ? '先在 App Store 装好官方「TestFlight」' : 'Install Apple TestFlight from the App Store'}</li>
            <li>{zh ? 'iPhone 扫码打开，点「接受 → 安装」' : 'Scan with iPhone camera, tap Accept → Install'}</li>
          </ol>
          <div className="ios-qr-actions">
            <a href={tfUrl} target="_blank" rel="noreferrer" className="btn btn-sm btn-primary">
              <span>{zh ? '直接打开 TestFlight' : 'Open TestFlight'}</span>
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
              <span>{copied ? (zh ? '已复制链接' : 'Copied') : (zh ? '复制链接' : 'Copy link')}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
