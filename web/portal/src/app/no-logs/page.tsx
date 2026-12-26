import type { Metadata } from 'next';
import { LegalPageShell } from '../../components/LegalPageShell';

export const metadata: Metadata = {
  title: 'No-Logs Commitment — SwiftBird',
  description: 'A transparent breakdown of what SwiftBird does not record and the minimal operational counters required to run plans.',
  alternates: { canonical: '/no-logs' },
};

export default function NoLogsPage() {
  return (
    <LegalPageShell
      title="No-Logs Commitment"
      subtitle="Transparent engineering boundaries — we state clearly what is never logged and what minimal counters exist."
    >
      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Never Recorded</h2>
        <ul style={{ margin: 0, paddingLeft: 20 }}>
          <li>Browsing history, visited websites, or destination IP addresses</li>
          <li>DNS query contents or traffic payloads</li>
          <li>Session content or packet inspection records</li>
          <li>Third-party advertising profiles or behavioral telemetry</li>
        </ul>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Minimal Operational State</h2>
        <p style={{ margin: 0 }}>
          To keep plans fair and prevent abuse, our control plane stores only:
        </p>
        <ul style={{ margin: '8px 0 0', paddingLeft: 20 }}>
          <li>Aggregate upload/download byte counts per subscription cycle (not per site)</li>
          <li>Active device slots to enforce simultaneous connection limits</li>
          <li>Short-lived ephemeral session keys held in memory while connected</li>
          <li>Hourly aggregate node health/load metrics for automatic failover routing</li>
        </ul>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Verifiable Client Builds</h2>
        <p style={{ margin: 0 }}>
          Every direct installer published on our homepage includes its SHA256 checksum so you can verify
          integrity before installation. Questions? Reach us at{' '}
          <a href="mailto:support@swiftbird.app" style={{ color: 'var(--accent)' }}>support@swiftbird.app</a>.
        </p>
      </section>
    </LegalPageShell>
  );
}
