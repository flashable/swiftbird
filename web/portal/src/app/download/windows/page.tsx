import type { Metadata } from 'next';
import { PlatformDownloadPage } from '../../../components/PlatformDownloadPage';

export const metadata: Metadata = {
  title: 'Download SwiftBird VPN for Windows 10/11 (64-bit)',
  description: 'One-tap Windows VPN with Smart Routing, zero proxy config, and SHA256-verified installer. Start with 3 GB free.',
  alternates: { canonical: '/download/windows' },
};

export default function WindowsDownloadPage() {
  return (
    <PlatformDownloadPage
      platform="windows"
      verifyCommand="Get-FileHash .\\SwiftBird-*.exe -Algorithm SHA256"
      copy={{
        zh: {
          title: 'SwiftBird Windows 版',
          requirements: 'Windows 10 / 11 (64 位)',
          subtitle: '轻量桌面客户端，打开点一下即可连接；默认智能分流，所有直链包均附 SHA256 供校验。',
          ctaFallbackLabel: '下载 Windows 安装包',
          steps: [
            '点击上方按钮下载官方 Windows 安装包 (.exe)。',
            '可选：在 PowerShell 中运行下方命令核对 SHA256 哈希。',
            '运行安装程序并点击连接，新设备自动获得 3 GB 免费体验流量。',
          ],
          notes: [
            '默认开启智能分流，本地网站和局域网服务直接走宽带。',
            '无需导入订阅地址、JSON 配置或手动调整系统代理。',
            '一个账号最多支持 4 台 Windows / macOS / Android / iOS 设备同时在线。',
          ],
        },
        en: {
          title: 'SwiftBird for Windows',
          requirements: 'Windows 10 / 11 (64-bit)',
          subtitle: 'Lightweight desktop VPN client with one-tap connect, Smart Routing to keep local apps direct, and verified SHA256 installers.',
          ctaFallbackLabel: 'Download for Windows',
          steps: [
            'Download the official Windows installer (.exe) above.',
            'Optional: verify the SHA256 checksum using PowerShell.',
            'Run the installer and press Connect — new devices receive 3 GB free automatically.',
          ],
          notes: [
            'Smart Routing keeps local websites and LAN services direct by default.',
            'No manual subscription URLs, JSON imports, or system proxy tweaking.',
            'One account syncs cleanly across up to 4 Windows, macOS, Android, and iOS devices.',
          ],
        },
      }}
    />
  );
}
