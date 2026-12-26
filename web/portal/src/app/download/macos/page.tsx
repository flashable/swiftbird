import type { Metadata } from 'next';
import { PlatformDownloadPage } from '../../../components/PlatformDownloadPage';

export const metadata: Metadata = {
  title: 'Download SwiftBird VPN for macOS (Apple Silicon & Intel)',
  description: 'Native macOS VPN app supporting Apple M-series and Intel Macs with Smart Routing and SHA256 verification.',
  alternates: { canonical: '/download/macos' },
};

export default function MacOSDownloadPage() {
  return (
    <PlatformDownloadPage
      platform="macos"
      verifyCommand="shasum -a 256 ~/Downloads/SwiftBird-*.dmg"
      copy={{
        zh: {
          title: 'SwiftBird macOS 版',
          requirements: 'macOS 12+ · Apple Silicon (M 系列) 与 Intel',
          subtitle: '简洁低占用的 macOS 原生客户端，适合远程办公与公共 Wi-Fi 加密保护，零手动配置。',
          ctaFallbackLabel: '下载 macOS 安装包',
          steps: [
            '下载与你的 Mac 芯片架构匹配的 SwiftBird .dmg 安装包。',
            '可选：在终端运行 shasum -a 256 校验文件哈希。',
            '将 SwiftBird 拖入「应用程序」文件夹，启动后点一下连接。',
          ],
          notes: [
            '同时提供 Apple Silicon (arm64) 与 Intel (x64) 独立原生版本。',
            '新设备自动赠送 3 GB 免费体验流量，无需绑定银行卡。',
            '坚持无浏览日志原则，首次直购享 30 天退款保障。',
          ],
        },
        en: {
          title: 'SwiftBird for macOS',
          requirements: 'macOS 12+ · Apple Silicon (M-series) & Intel',
          subtitle: 'Fast, quiet macOS VPN client designed for remote work and public Wi-Fi protection. Zero manual setup required.',
          ctaFallbackLabel: 'Download for macOS',
          steps: [
            'Download the latest SwiftBird .dmg matching your Mac architecture.',
            'Optional: run shasum -a 256 in Terminal to verify the checksum.',
            'Drag SwiftBird into Applications, launch it, and tap Connect.',
          ],
          notes: [
            'Dedicated builds for Apple Silicon (arm64) and Intel (x64) Macs.',
            '3 GB free trial data automatically issued on new devices — no card required.',
            'Strict no-browsing-logs posture with 30-day money-back guarantee.',
          ],
        },
      }}
    />
  );
}
