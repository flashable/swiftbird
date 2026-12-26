import type { Metadata } from 'next';
import { LegalPageShell } from '../../components/LegalPageShell';

export const metadata: Metadata = {
  title: 'Affiliate & Creator Partner Program — SwiftBird',
  description: 'Earn up to 50% commission promoting SwiftBird VPN. 60-day attribution cookie, custom creator promo codes, and PayPal/Wise payouts.',
  alternates: { canonical: '/affiliates' },
};

export default function AffiliatesPage() {
  return (
    <LegalPageShell
      title="Affiliate & Creator Program"
      subtitle="Partner with a zero-setup VPN your audience can test free (3 GB) before paying."
    >
      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Commission Highlights</h2>
        <ul style={{ margin: 0, paddingLeft: 20 }}>
          <li><strong>Single-tier direct commission:</strong> up to 50% on qualifying annual plans (or custom recurring rev-share for long-term partners)</li>
          <li><strong>60-day attribution window:</strong> first-party cookie + persistent promo code tracking</li>
          <li><strong>Creator promo codes:</strong> give viewers 10%–20% off while crediting every conversion to your account</li>
          <li><strong>Payouts:</strong> USD via PayPal, Wise, or Bank Wire once balance reaches $50</li>
          <li><strong>Hold window:</strong> T+35 days to cover our 30-day money-back guarantee</li>
        </ul>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Who We Work With</h2>
        <p style={{ margin: 0 }}>
          Tech reviewers, privacy and Linux YouTubers, digital nomad creators, router/NAS communities,
          and independent software publications targeting compliant international audiences.
        </p>
      </section>

      <section>
        <h2 style={{ color: 'var(--text)', fontSize: 18, margin: '0 0 8px' }}>Program Rules</h2>
        <ul style={{ margin: 0, paddingLeft: 20 }}>
          <li>No trademark/brand-bidding on paid search ads (&ldquo;SwiftBird&rdquo;)</li>
          <li>No self-referrals, cookie stuffing, or misleading &ldquo;free forever&rdquo; claims</li>
          <li>No promotion targeting restricted jurisdictions (see <a href="/terms" style={{ color: 'var(--accent)' }}>Terms of Service</a>)</li>
          <li>Commissions on refunded or disputed orders are automatically reversed</li>
        </ul>
      </section>

      <section style={{ paddingTop: 6 }}>
        <a
          href="mailto:partners@swiftbird.app?subject=SwiftBird%20Affiliate%20Application"
          className="btn btn-primary"
          style={{ display: 'inline-flex' }}
        >
          Apply via partners@swiftbird.app
        </a>
      </section>
    </LegalPageShell>
  );
}
