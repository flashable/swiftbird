import type { Metadata } from 'next';
import { IosDownloadClient } from '../../../components/IosDownloadClient';

export const metadata: Metadata = {
  title: 'Download SwiftBird VPN for iOS & iPadOS (TestFlight)',
  description: 'Install SwiftBird VPN on iPhone and iPad via Apple TestFlight with step-by-step instructions and cross-device sync.',
  alternates: { canonical: '/download/ios' },
};

export default function IOSDownloadPage() {
  return <IosDownloadClient />;
}
