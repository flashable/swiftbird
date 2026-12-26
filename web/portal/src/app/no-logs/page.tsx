import type { Metadata } from 'next';
import { LegalPageView } from '../../components/LegalPageView';

export const metadata: Metadata = {
  title: 'No-Logs Commitment — SwiftBird',
  description: 'A transparent breakdown of what SwiftBird does not record and the minimal operational counters required to run plans.',
  alternates: { canonical: '/no-logs' },
};

export default function NoLogsPage() {
  return <LegalPageView page="no-logs" />;
}
