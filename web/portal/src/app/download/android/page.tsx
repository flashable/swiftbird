import type { Metadata } from 'next';
import { PlatformDownloadPage } from '../../../components/PlatformDownloadPage';

export const metadata: Metadata = {
  title: 'Download SwiftBird VPN for Android (APK / ARM64)',
  description: 'One-tap Android VPN built on official VpnService with Smart Routing and 3 GB free trial.',
  alternates: { canonical: '/download/android' },
};

export default function AndroidDownloadPage() {
  return (
    <PlatformDownloadPage
      platform="android"
      copy={{
        zh: {
          title: 'SwiftBird Android 版',
          requirements: 'Android 7.0+ (ARM64-v8a)',
          subtitle: '基于系统官方 VpnService 构建，省电稳定，适合差旅、咖啡馆及日常移动浏览加密。',
          ctaFallbackLabel: '下载 Android APK',
          steps: [
            '点击上方按钮将经过校验的 APK 下载到手机。',
            '按系统提示允许当前浏览器或文件管理器安装未知应用。',
            '打开 SwiftBird 点击连接即可自动领取 3 GB 体验流量。',
          ],
          notes: [
            '兼容新一代 16 KB 内存页大小 Android 设备。',
            '智能分流默认让本地银行与日常应用直连。',
            '登录同一邮箱即可在电脑和手机间共享套餐与流量。',
          ],
        },
        en: {
          title: 'SwiftBird for Android',
          requirements: 'Android 7.0+ (ARM64-v8a)',
          subtitle: 'Battery-friendly Android VPN app with one-tap protection for travel, coffee shops, and everyday mobile browsing.',
          ctaFallbackLabel: 'Download Android APK',
          steps: [
            'Download the verified SwiftBird APK directly to your Android device.',
            'Approve installation from your browser or file manager when prompted.',
            'Open SwiftBird and tap Connect to claim your 3 GB free trial.',
          ],
          notes: [
            'Compatible with modern 16 KB page-size Android devices.',
            'Smart Routing keeps local banking and everyday apps direct.',
            'Sign in with the same email to share your plan across desktop and mobile.',
          ],
        },
      }}
    />
  );
}
