import type { Metadata } from 'next';
import { LegalPageView } from '../../components/LegalPageView';

export const metadata: Metadata = {
  title: 'Refund Policy — SwiftBird',
  description: 'SwiftBird offers a 30-day money-back guarantee on eligible direct subscriptions.',
  alternates: { canonical: '/refund' },
};

export default function RefundPage() {
  return <LegalPageView page="refund" />;
}
