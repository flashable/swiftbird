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
      title="SwiftBird for macOS"
      requirements="macOS 12+ · Apple Silicon (M-series) & Intel"
      subtitle="Fast, quiet macOS VPN client designed for remote work and public Wi-Fi protection. Zero manual setup required."
      ctaFallbackLabel="Download for macOS"
      verifyCommand="shasum -a 256 ~/Downloads/SwiftBird-*.dmg"
      steps={[
        'Download the latest SwiftBird .dmg matching your Mac architecture.',
        'Optional: run shasum -a 256 in Terminal to verify the checksum.',
        'Drag SwiftBird into Applications, launch it, and tap Connect.',
      ]}
      notes={[
        'Dedicated builds for Apple Silicon (arm64) and Intel (x64) Macs.',
        '3 GB free trial data automatically issued on new devices — no card required.',
        'Strict no-browsing-logs posture with 30-day money-back guarantee.',
      ]}
    />
  );
}
