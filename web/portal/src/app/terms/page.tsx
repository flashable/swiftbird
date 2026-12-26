import type { Metadata } from 'next';
import { LegalPageShell } from '../../components/LegalPageShell';

export const metadata: Metadata = {
  title: 'Terms of Service — SwiftBird',
  description: 'Eligibility, acceptable use, restricted jurisdictions, billing terms, and abuse reporting for SwiftBird.',
  alternates: { canonical: '/terms' },
};

export default function TermsPage() {
  return (
    <LegalPageShell
      title="Terms of Service"
      subtitle="Clear rules governing access to SwiftBird apps, encrypted network nodes, and subscription accounts."
    >
      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>1. Eligibility &amp; Geographic Restrictions</h2>
        <p style={{ margin: 0 }}>
          SwiftBird is provided for lawful privacy, security, and remote-access use outside restricted
          jurisdictions. <strong>Our service is not offered, marketed, or supported in Mainland China</strong> or
          any territory where using encrypted VPN services is prohibited by applicable local law. You are
          responsible for complying with the laws of your jurisdiction.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>2. Acceptable Use</h2>
        <p style={{ margin: 0 }}>
          You may not use SwiftBird for illegal activities, cyberattacks, port scanning, spam/SMTP abuse,
          malware distribution, phishing, or infringing copyright/DMCA rights. Automated network rules block
          high-abuse traffic such as unauthenticated SMTP relays and peer-to-peer copyright infringement.
          Accounts engaging in abuse may be suspended without refund.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>3. Subscriptions &amp; Device Limits</h2>
        <p style={{ margin: 0 }}>
          Each plan specifies monthly bandwidth allowance and simultaneous device limits. Sharing account
          credentials publicly or reselling access outside an approved partner agreement is prohibited.
          For cancellations and refunds, review our{' '}
          <a href="/refund" style={{ color: 'var(--accent)' }}>Refund Policy</a>.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>4. Abuse Reports &amp; Contact</h2>
        <p style={{ margin: 0 }}>
          To report network abuse or copyright notices, contact{' '}
          <a href="mailto:abuse@swiftbird.app" style={{ color: 'var(--accent)' }}>abuse@swiftbird.app</a>.
          General support inquiries can be sent to{' '}
          <a href="mailto:support@swiftbird.app" style={{ color: 'var(--accent)' }}>support@swiftbird.app</a>.
        </p>
      </section>
    </LegalPageShell>
  );
}
