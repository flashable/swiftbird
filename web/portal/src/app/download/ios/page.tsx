import type { Metadata } from 'next';
import { PlatformDownloadPage } from '../../../components/PlatformDownloadPage';

export const metadata: Metadata = {
  title: 'Download SwiftBird VPN for iOS & iPadOS',
  description: 'SwiftBird VPN for iPhone and iPad with one-tap connect, Smart Routing, and cross-device account sync.',
  alternates: { canonical: '/download/ios' },
};

export default function IOSDownloadPage() {
  return (
    <PlatformDownloadPage
      platform="ios"
      copy={{
        zh: {
          title: 'SwiftBird iOS / iPadOS 版',
          requirements: 'iOS 15.0+ / iPadOS',
          subtitle: '基于 Apple Network Extension 的低内存客户端，在 iPhone 与 iPad 上实现秒级连接。',
          ctaFallbackLabel: '前往 App Store',
          steps: [
            '点击上方按钮打开官方 App Store 页面。',
            '安装 SwiftBird，并在首次连接时允许添加 VPN 配置。',
            '点击连接免费体验 3 GB，或登录账号同步现有订阅。',
          ],
          notes: [
            '由官方商店签名分发，iOS 自动完成签名校验。',
            '与 Windows、macOS 和 Android 账号无缝同步。',
            '不在受限制地区的 App Store 区域上架分发。',
          ],
        },
        en: {
          title: 'SwiftBird for iOS',
          requirements: 'iOS 15.0+ / iPadOS',
          subtitle: 'Low-memory Apple Network Extension VPN engineered for instant connect on iPhone and iPad.',
          ctaFallbackLabel: 'Get on App Store',
          steps: [
            'Open the official App Store listing from the button above.',
            'Install SwiftBird and approve the iOS VPN configuration prompt once.',
            'Tap Connect to start with 3 GB free or sign in to sync your subscription.',
          ],
          notes: [
            'Store-signed builds verified automatically by iOS.',
            'Supports cross-platform account syncing with Windows, macOS, and Android.',
            'Not distributed in restricted App Store storefronts.',
          ],
        },
      }}
    />
  );
}
