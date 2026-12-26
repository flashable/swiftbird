import type { Metadata } from 'next';
import { LegalPageView } from '../../components/LegalPageView';

export const metadata: Metadata = {
  title: 'Privacy Policy — SwiftBird',
  description: 'How SwiftBird handles minimal account, billing, and diagnostic data with a strict no-browsing-logs posture.',
  alternates: { canonical: '/privacy' },
};

export default function PrivacyPage() {
  return <LegalPageView page="privacy" />;
}
