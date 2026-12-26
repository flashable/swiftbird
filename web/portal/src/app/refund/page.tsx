import type { Metadata } from 'next';
import { LegalPageShell } from '../../components/LegalPageShell';

export const metadata: Metadata = {
  title: 'Refund Policy — SwiftBird',
  description: 'SwiftBird offers a 30-day money-back guarantee on eligible direct subscriptions.',
  alternates: { canonical: '/refund' },
};

export default function RefundPage() {
  return (
    <LegalPageShell
      title="Refund Policy"
      subtitle="Try SwiftBird risk-free with 3 GB of free data first, backed by our 30-day money-back guarantee."
    >
      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>1. 30-Day Money-Back Guarantee</h2>
        <p style={{ margin: 0 }}>
          If you purchase your first direct SwiftBird subscription and are not satisfied for any reason,
          you may request a full refund within <strong>30 calendar days</strong> of the initial charge.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>2. How to Request a Refund</h2>
        <p style={{ margin: 0 }}>
          Email <a href="mailto:support@swiftbird.app" style={{ color: 'var(--accent)' }}>support@swiftbird.app</a>{' '}
          from the email address tied to your account with your order number. Approved refunds are issued
          back to the original payment method within 5–10 business days, depending on your bank or card issuer.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>3. App Store &amp; Google Play Purchases</h2>
        <p style={{ margin: 0 }}>
          Subscriptions billed through Apple App Store or Google Play are governed directly by Apple&apos;s
          or Google&apos;s refund systems. Please submit refund requests through your store purchase history.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>4. Exclusions</h2>
        <p style={{ margin: 0 }}>
          Accounts terminated for violating our{' '}
          <a href="/terms" style={{ color: 'var(--accent)' }}>Terms of Service</a> (such as spam, network
          attacks, or payment fraud) are not eligible for refunds. Affiliate commissions tied to refunded
          or disputed orders are automatically reversed.
        </p>
      </section>
    </LegalPageShell>
  );
}
