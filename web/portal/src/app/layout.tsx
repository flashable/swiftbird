import type { Metadata, Viewport } from 'next';
import './globals.css';

const SITE_URL = process.env.NEXT_PUBLIC_SITE_URL || 'https://swiftbird.app';

export const viewport: Viewport = {
  themeColor: '#070b14',
  width: 'device-width',
  initialScale: 1,
};

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: 'SwiftBird — One-Tap VPN with Smart Routing & Zero Setup',
  description:
    'Install, tap once, and protect every device with one account. Smart Routing keeps local apps direct, with SHA256-verified builds for Windows, macOS, Android, and iOS.',
  alternates: {
    canonical: '/',
  },
  openGraph: {
    title: 'SwiftBird — One-Tap VPN with Smart Routing',
    description:
      'Zero-config cross-platform VPN for Windows, macOS, Android, and iOS. No-logs commitment, 3 GB free trial, and 30-day money-back guarantee.',
    type: 'website',
    locale: 'en_US',
    url: '/',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'SwiftBird — One-Tap VPN with Smart Routing',
    description:
      'Install, tap once, and keep local apps direct. Start with 3 GB free on new devices.',
  },
  robots: {
    index: true,
    follow: true,
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
