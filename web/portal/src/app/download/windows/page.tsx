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
      title="SwiftBird for Windows"
      requirements="Windows 10 / 11 (64-bit)"
      subtitle="Lightweight desktop VPN client with one-tap connect, Smart Routing to keep local apps direct, and verified SHA256 installers."
      ctaFallbackLabel="Download for Windows"
      verifyCommand="Get-FileHash .\\SwiftBird-*.exe -Algorithm SHA256"
      steps={[
        'Download the official Windows installer (.exe) above.',
        'Optional: verify the SHA256 checksum using PowerShell.',
        'Run the installer and press Connect — new devices receive 3 GB free automatically.',
      ]}
      notes={[
        'Smart Routing keeps local websites and LAN services direct by default.',
        'No manual subscription URLs, JSON imports, or system proxy tweaking.',
        'One account syncs cleanly across up to 4 Windows, macOS, Android, and iOS devices.',
      ]}
    />
  );
}
