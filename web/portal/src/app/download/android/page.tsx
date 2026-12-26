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
      title="SwiftBird for Android"
      requirements="Android 7.0+ (ARM64-v8a)"
      subtitle="Battery-friendly Android VPN app with one-tap protection for travel, coffee shops, and everyday mobile browsing."
      ctaFallbackLabel="Download Android APK"
      steps={[
        'Download the verified SwiftBird APK directly to your Android device.',
        'Approve installation from your browser or file manager when prompted.',
        'Open SwiftBird and tap Connect to claim your 3 GB free trial.',
      ]}
      notes={[
        'Compatible with modern 16 KB page-size Android devices.',
        'Smart Routing keeps local banking and everyday apps direct.',
        'Sign in with the same email to share your plan across desktop and mobile.',
      ]}
    />
  );
}
