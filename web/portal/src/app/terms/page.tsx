import type { Metadata } from 'next';
import { LegalPageView } from '../../components/LegalPageView';

export const metadata: Metadata = {
  title: 'Terms of Service — SwiftBird',
  description: 'Eligibility, acceptable use, restricted jurisdictions, billing terms, and abuse reporting for SwiftBird.',
  alternates: { canonical: '/terms' },
};

export default function TermsPage() {
  return <LegalPageView page="terms" />;
}
