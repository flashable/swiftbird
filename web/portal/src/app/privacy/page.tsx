import type { Metadata } from 'next';
import { LegalPageShell } from '../../components/LegalPageShell';

export const metadata: Metadata = {
  title: 'Privacy Policy — SwiftBird',
  description: 'How SwiftBird handles minimal account, billing, and diagnostic data with a strict no-browsing-logs posture.',
  alternates: { canonical: '/privacy' },
};

export default function PrivacyPage() {
  return (
    <LegalPageShell
      title="Privacy Policy"
      subtitle="What minimal data SwiftBird processes to run your account, prevent abuse, and honor privacy rights."
    >
      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>1. Data We Collect</h2>
        <p style={{ margin: 0 }}>
          We collect only the minimum operational information needed to deliver and secure the service:
          account email address (when you bind or register), hashed password credentials, device identifier
          and platform name (for multi-device slot management), subscription status, and aggregate byte
          counters for quota enforcement.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>2. Data We Do Not Collect</h2>
        <p style={{ margin: 0 }}>
          SwiftBird does not inspect, log, or store your browsing history, destination URLs, DNS queries,
          traffic payloads, or application content transmitted through encrypted tunnels. See our{' '}
          <a href="/no-logs" style={{ color: 'var(--accent)' }}>No-Logs Commitment</a> for details.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>3. Payments &amp; Third Parties</h2>
        <p style={{ margin: 0 }}>
          Subscription payments are processed by regulated third-party providers (such as Stripe, Apple App
          Store, or Google Play). SwiftBird never receives or stores your full payment card number.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>4. Cookies &amp; Referral Attribution</h2>
        <p style={{ margin: 0 }}>
          We use essential browser storage for language preference and first-party referral attribution
          (up to 60 days when you visit via a partner link such as <code>?ref=CODE</code>). We do not sell
          personal data or run third-party cross-site advertising trackers.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>5. Your Rights (GDPR / CCPA)</h2>
        <p style={{ margin: 0 }}>
          You may request access, export, correction, or permanent deletion of your account data at any
          time by emailing <a href="mailto:support@swiftbird.app" style={{ color: 'var(--accent)' }}>support@swiftbird.app</a>.
          Verified deletion requests are processed within 30 days.
        </p>
      </section>
    </LegalPageShell>
  );
}
