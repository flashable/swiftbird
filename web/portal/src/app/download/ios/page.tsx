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
      title="SwiftBird for iOS"
      requirements="iOS 15.0+ / iPadOS"
      subtitle="Low-memory Apple Network Extension VPN engineered for instant connect on iPhone and iPad."
      ctaFallbackLabel="Get on App Store"
      steps={[
        'Open the official App Store listing from the button above.',
        'Install SwiftBird and approve the iOS VPN configuration prompt once.',
        'Tap Connect to start with 3 GB free or sign in to sync your subscription.',
      ]}
      notes={[
        'Store-signed builds verified automatically by iOS.',
        'Supports cross-platform account syncing with Windows, macOS, and Android.',
        'Not distributed in restricted App Store storefronts.',
      ]}
    />
  );
}
