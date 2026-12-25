import type { Metadata, Viewport } from 'next';
import './globals.css';

export const viewport: Viewport = {
  themeColor: '#070b14',
  width: 'device-width',
  initialScale: 1,
};

export const metadata: Metadata = {
  title: '飞羽加速 SwiftBird — 跨平台网络加速工具',
  description: '支持 Windows、macOS、Android、iOS 和鸿蒙 NEXT，下载打开点一下就能连，一个账号多设备通用。',
  openGraph: {
    title: '飞羽加速 SwiftBird — 跨平台网络加速工具',
    description: 'Apps for Windows, macOS, Android, iOS, and HarmonyOS NEXT.',
    type: 'website',
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body>{children}</body>
    </html>
  );
}
