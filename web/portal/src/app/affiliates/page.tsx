import type { Metadata } from 'next';
import { LegalPageView } from '../../components/LegalPageView';

export const metadata: Metadata = {
  title: 'Affiliate & Creator Partner Program — SwiftBird',
  description: 'Earn up to 50% commission promoting SwiftBird VPN. 60-day attribution cookie, custom creator promo codes, and PayPal/Wise payouts.',
  alternates: { canonical: '/affiliates' },
};

export default function AffiliatesPage() {
  return <LegalPageView page="affiliates" />;
}
