'use client';

import Link from 'next/link';
import { useMemo } from 'react';
import type { Locale } from '../lib/i18n';
import { usePortalLocale } from '../lib/useLocale';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';

type LegalSlug = 'privacy' | 'terms' | 'refund' | 'no-logs' | 'affiliates';

const UPDATED_AT: Record<Locale, string> = {
  zh: '2026 年 12 月 27 日',
  en: 'December 27, 2026',
};

const HEADERS: Record<LegalSlug, { title: Record<Locale, string>; subtitle: Record<Locale, string> }> = {
  privacy: {
    title: { zh: '隐私政策', en: 'Privacy Policy' },
    subtitle: {
      zh: '我们如何仅处理最少的账号、账单与设备运维信息，并坚持无浏览日志原则。',
      en: 'What minimal data SwiftBird processes to run your account, prevent abuse, and honor privacy rights.',
    },
  },
  terms: {
    title: { zh: '服务条款', en: 'Terms of Service' },
    subtitle: {
      zh: '使用 SwiftBird 客户端、加密节点与订阅账号的适用规则与地区限制说明。',
      en: 'Clear rules governing access to SwiftBird apps, encrypted network nodes, and subscription accounts.',
    },
  },
  refund: {
    title: { zh: '退款政策', en: 'Refund Policy' },
    subtitle: {
      zh: '新设备可先免卡试用 3 GB 流量；首次直购享受 30 天无理由退款保障。',
      en: 'Try SwiftBird risk-free with 3 GB of free data first, backed by our 30-day money-back guarantee.',
    },
  },
  'no-logs': {
    title: { zh: '无日志说明', en: 'No-Logs Commitment' },
    subtitle: {
      zh: '透明披露工程边界：明确哪些数据绝不记录，以及维持方案运行所需的最少计数项。',
      en: 'Transparent engineering boundaries — we state clearly what is never logged and what minimal counters exist.',
    },
  },
  affiliates: {
    title: { zh: '联盟与创作者合作计划', en: 'Affiliate & Creator Program' },
    subtitle: {
      zh: '面向海外科技博主与内容创作者的长期分成计划，用户可先免费试用 3 GB。',
      en: 'Partner with a zero-setup VPN your audience can test free (3 GB) before paying.',
    },
  },
};

function renderBody(page: LegalSlug, locale: Locale) {
  const zh = locale === 'zh';

  switch (page) {
    case 'privacy':
      return zh ? (
        <>
          <section>
            <h2>1. 我们收集的信息</h2>
            <p>
              我们仅收集提供和保护服务所需的最小运维数据：注册或绑定时的电子邮箱、加盐哈希后的密码凭证、用于多设备槽位管理的设备标识符与系统平台名称、订阅状态，以及用于流量配额控制的汇总字节计数。
            </p>
          </section>
          <section>
            <h2>2. 我们绝不收集的信息</h2>
            <p>
              SwiftBird 不会检测、记录或存储你的浏览历史、访问域名、DNS 查询记录、加密隧道传输载荷或应用内容。详情请参阅
              {' '}<Link href="/no-logs">无日志说明</Link>。
            </p>
          </section>
          <section>
            <h2>3. 支付与第三方处理方</h2>
            <p>
              订阅付款由受监管的第三方支付机构（例如 Stripe、Apple App Store 或 Google Play）处理。SwiftBird 不会接收或保存你的完整银行卡号。
            </p>
          </section>
          <section>
            <h2>4. Cookie 与渠道归因</h2>
            <p>
              我们使用必要的浏览器本地存储来记住界面语言偏好，并在你通过合作链接（如 <code>?ref=CODE</code>）访问时记录最多 60 天的一方归因信息。我们不出售个人数据，也不接入第三方跨站广告追踪器。
            </p>
          </section>
          <section>
            <h2>5. 你的权利（GDPR / CCPA）</h2>
            <p>
              你随时可以发送邮件至 <a href="mailto:support@swiftbird.app">support@swiftbird.app</a> 申请查阅、导出、更正或永久删除账号数据。经核验的删除请求将在 30 天内处理完毕。
            </p>
          </section>
        </>
      ) : (
        <>
          <section>
            <h2>1. Data We Collect</h2>
            <p>
              We collect only the minimum operational information needed to deliver and secure the service:
              account email address (when you bind or register), hashed password credentials, device identifier
              and platform name (for multi-device slot management), subscription status, and aggregate byte
              counters for quota enforcement.
            </p>
          </section>
          <section>
            <h2>2. Data We Do Not Collect</h2>
            <p>
              SwiftBird does not inspect, log, or store your browsing history, destination URLs, DNS queries,
              traffic payloads, or application content transmitted through encrypted tunnels. See our{' '}
              <Link href="/no-logs">No-Logs Commitment</Link> for details.
            </p>
          </section>
          <section>
            <h2>3. Payments &amp; Third Parties</h2>
            <p>
              Subscription payments are processed by regulated third-party providers (such as Stripe, Apple App
              Store, or Google Play). SwiftBird never receives or stores your full payment card number.
            </p>
          </section>
          <section>
            <h2>4. Cookies &amp; Referral Attribution</h2>
            <p>
              We use essential browser storage for language preference and first-party referral attribution
              (up to 60 days when you visit via a partner link such as <code>?ref=CODE</code>). We do not sell
              personal data or run third-party cross-site advertising trackers.
            </p>
          </section>
          <section>
            <h2>5. Your Rights (GDPR / CCPA)</h2>
            <p>
              You may request access, export, correction, or permanent deletion of your account data at any
              time by emailing <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>.
              Verified deletion requests are processed within 30 days.
            </p>
          </section>
        </>
      );

    case 'terms':
      return zh ? (
        <>
          <section>
            <h2>1. 适用资格与地区限制</h2>
            <p>
              SwiftBird 仅面向合规海外地区的合法隐私保护、网络安全与远程办公场景提供服务。<strong>本服务不在中国大陆地区提供、营销或提供客户支持</strong>，亦不面向当地法律禁止使用加密 VPN 服务的地区。你有责任确保自身使用行为符合所在地法律。
            </p>
          </section>
          <section>
            <h2>2. 合理使用规范</h2>
            <p>
              禁止将 SwiftBird 用于非法活动、网络攻击、端口扫描、垃圾邮件/SMTP 滥用、恶意软件分发、钓鱼或侵犯版权/DMCA。网络层自动化规则会拦截高风险滥用流量（如未认证 SMTP 中继及 P2P 侵权流量）。违规滥用账号将被封禁且不予退款。
            </p>
          </section>
          <section>
            <h2>3. 订阅与设备上限</h2>
            <p>
              每个套餐明确标注月度流量配额与同时在线设备数。禁止公开共享账号凭证或在未经授权的合作协议外转售服务。取消续费与退款规则详见
              {' '}<Link href="/refund">退款政策</Link>。
            </p>
          </section>
          <section>
            <h2>4. 滥用举报与联系方式</h2>
            <p>
              如需举报网络滥用或提交版权通知，请联系 <a href="mailto:abuse@swiftbird.app">abuse@swiftbird.app</a>。一般支持与咨询请发送至 <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>。
            </p>
          </section>
        </>
      ) : (
        <>
          <section>
            <h2>1. Eligibility &amp; Geographic Restrictions</h2>
            <p>
              SwiftBird is provided for lawful privacy, security, and remote-access use outside restricted
              jurisdictions. <strong>Our service is not offered, marketed, or supported in Mainland China</strong> or
              any territory where using encrypted VPN services is prohibited by applicable local law. You are
              responsible for complying with the laws of your jurisdiction.
            </p>
          </section>
          <section>
            <h2>2. Acceptable Use</h2>
            <p>
              You may not use SwiftBird for illegal activities, cyberattacks, port scanning, spam/SMTP abuse,
              malware distribution, phishing, or infringing copyright/DMCA rights. Automated network rules block
              high-abuse traffic such as unauthenticated SMTP relays and peer-to-peer copyright infringement.
              Accounts engaging in abuse may be suspended without refund.
            </p>
          </section>
          <section>
            <h2>3. Subscriptions &amp; Device Limits</h2>
            <p>
              Each plan specifies monthly bandwidth allowance and simultaneous device limits. Sharing account
              credentials publicly or reselling access outside an approved partner agreement is prohibited.
              For cancellations and refunds, review our <Link href="/refund">Refund Policy</Link>.
            </p>
          </section>
          <section>
            <h2>4. Abuse Reports &amp; Contact</h2>
            <p>
              To report network abuse or copyright notices, contact{' '}
              <a href="mailto:abuse@swiftbird.app">abuse@swiftbird.app</a>. General support inquiries can be sent
              to <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>.
            </p>
          </section>
        </>
      );

    case 'refund':
      return zh ? (
        <>
          <section>
            <h2>1. 30 天退款保障</h2>
            <p>
              如果你首次直接购买 SwiftBird 订阅并在体验后不满意，可在首次扣款后的 <strong>30 个自然日</strong>内申请全额退款。
            </p>
          </section>
          <section>
            <h2>2. 退款申请方式</h2>
            <p>
              请使用绑定账号的电子邮箱发送邮件至 <a href="mailto:support@swiftbird.app">support@swiftbird.app</a> 并附上订单号。审核通过后，款项将在 5–10 个工作日内原路退回（具体到账时间取决于发卡行或支付机构）。
            </p>
          </section>
          <section>
            <h2>3. App Store 与 Google Play 购买</h2>
            <p>
              通过 Apple App Store 或 Google Play 扣费的订阅由相应应用商店的退款系统直接管理，请前往你的商店购买记录页面提交退款申请。
            </p>
          </section>
          <section>
            <h2>4. 不适用情形</h2>
            <p>
              因违反<Link href="/terms">服务条款</Link>（如发送垃圾邮件、网络攻击或支付欺诈）而被停用的账号不享受退款保障。已退款或发生拒付争议的订单，其关联的联盟佣金将被自动追回。
            </p>
          </section>
        </>
      ) : (
        <>
          <section>
            <h2>1. 30-Day Money-Back Guarantee</h2>
            <p>
              If you purchase your first direct SwiftBird subscription and are not satisfied for any reason,
              you may request a full refund within <strong>30 calendar days</strong> of the initial charge.
            </p>
          </section>
          <section>
            <h2>2. How to Request a Refund</h2>
            <p>
              Email <a href="mailto:support@swiftbird.app">support@swiftbird.app</a> from the email address
              tied to your account with your order number. Approved refunds are issued back to the original
              payment method within 5–10 business days, depending on your bank or card issuer.
            </p>
          </section>
          <section>
            <h2>3. App Store &amp; Google Play Purchases</h2>
            <p>
              Subscriptions billed through Apple App Store or Google Play are governed directly by Apple&apos;s
              or Google&apos;s refund systems. Please submit refund requests through your store purchase history.
            </p>
          </section>
          <section>
            <h2>4. Exclusions</h2>
            <p>
              Accounts terminated for violating our <Link href="/terms">Terms of Service</Link> (such as spam,
              network attacks, or payment fraud) are not eligible for refunds. Affiliate commissions tied to
              refunded or disputed orders are automatically reversed.
            </p>
          </section>
        </>
      );

    case 'no-logs':
      return zh ? (
        <>
          <section>
            <h2>绝不记录的数据</h2>
            <ul>
              <li>浏览历史、访问网站或目标 IP 地址</li>
              <li>DNS 查询内容或传输载荷</li>
              <li>会话明文内容或深度包检测记录</li>
              <li>第三方广告画像或跨站行为遥测</li>
            </ul>
          </section>
          <section>
            <h2>维持运行所需的最少状态</h2>
            <p>为保障套餐公平分配并防止滥用，控制面仅保存以下聚合或临时状态：</p>
            <ul style={{ marginTop: 8 }}>
              <li>每个订阅周期的上下行汇总字节数（不按网站拆分）</li>
              <li>用于限制并发设备数的在线设备槽位</li>
              <li>连接期间仅驻留内存的短期会话密钥</li>
              <li>用于自动故障切换的节点每小时聚合健康与负载指标</li>
            </ul>
          </section>
          <section>
            <h2>可校验的客户端安装包</h2>
            <p>
              首页发布的每个直链安装包均公开对应的 SHA256 校验和，方便你在安装前自行核验文件完整性。如有疑问，请联系 <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>。
            </p>
          </section>
        </>
      ) : (
        <>
          <section>
            <h2>Never Recorded</h2>
            <ul>
              <li>Browsing history, visited websites, or destination IP addresses</li>
              <li>DNS query contents or traffic payloads</li>
              <li>Session content or packet inspection records</li>
              <li>Third-party advertising profiles or behavioral telemetry</li>
            </ul>
          </section>
          <section>
            <h2>Minimal Operational State</h2>
            <p>To keep plans fair and prevent abuse, our control plane stores only:</p>
            <ul style={{ marginTop: 8 }}>
              <li>Aggregate upload/download byte counts per subscription cycle (not per site)</li>
              <li>Active device slots to enforce simultaneous connection limits</li>
              <li>Short-lived ephemeral session keys held in memory while connected</li>
              <li>Hourly aggregate node health/load metrics for automatic failover routing</li>
            </ul>
          </section>
          <section>
            <h2>Verifiable Client Builds</h2>
            <p>
              Every direct installer published on our homepage includes its SHA256 checksum so you can verify
              integrity before installation. Questions? Reach us at{' '}
              <a href="mailto:support@swiftbird.app">support@swiftbird.app</a>.
            </p>
          </section>
        </>
      );

    case 'affiliates':
      return zh ? (
        <>
          <section>
            <h2>佣金与结算亮点</h2>
            <ul>
              <li><strong>单层直推佣金：</strong>符合条件的年付订单最高享 50% 分成（长期合作渠道可定制续费分成）</li>
              <li><strong>60 天归因周期：</strong>一方 Cookie 归因 + 永久优惠码双重追踪</li>
              <li><strong>达人专属优惠码：</strong>观众享 10%–20% 首单折扣，成交自动归因到你的账号</li>
              <li><strong>结算打款：</strong>美元结算，满 $50 可通过 PayPal、Wise 或银行电汇提现</li>
              <li><strong>冻结周期：</strong>T+35 天结算期，覆盖 30 天退款保障窗口</li>
            </ul>
          </section>
          <section>
            <h2>适合合作的伙伴</h2>
            <p>
              科技评测媒体、隐私与 Linux 方向 YouTuber、数字游民创作者、路由器/NAS 社区，以及面向合规国际用户的独立软件站长。
            </p>
          </section>
          <section>
            <h2>合作规范</h2>
            <ul>
              <li>禁止在付费搜索广告中竞价品牌词（“SwiftBird”）</li>
              <li>禁止自我推荐、恶意塞 Cookie 或夸大“永久免费”宣传</li>
              <li>禁止面向受限制地区进行推广（详见<Link href="/terms">服务条款</Link>）</li>
              <li>发生退款或拒付争议的订单佣金将自动追回</li>
            </ul>
          </section>
          <section>
            <a
              href="mailto:partners@swiftbird.app?subject=SwiftBird%20Affiliate%20Application"
              className="btn btn-primary"
            >
              发送申请至 partners@swiftbird.app
            </a>
          </section>
        </>
      ) : (
        <>
          <section>
            <h2>Commission Highlights</h2>
            <ul>
              <li><strong>Single-tier direct commission:</strong> up to 50% on qualifying annual plans (or custom recurring rev-share for long-term partners)</li>
              <li><strong>60-day attribution window:</strong> first-party cookie + persistent promo code tracking</li>
              <li><strong>Creator promo codes:</strong> give viewers 10%–20% off while crediting every conversion to your account</li>
              <li><strong>Payouts:</strong> USD via PayPal, Wise, or Bank Wire once balance reaches $50</li>
              <li><strong>Hold window:</strong> T+35 days to cover our 30-day money-back guarantee</li>
            </ul>
          </section>
          <section>
            <h2>Who We Work With</h2>
            <p>
              Tech reviewers, privacy and Linux YouTubers, digital nomad creators, router/NAS communities,
              and independent software publications targeting compliant international audiences.
            </p>
          </section>
          <section>
            <h2>Program Rules</h2>
            <ul>
              <li>No trademark/brand-bidding on paid search ads (&ldquo;SwiftBird&rdquo;)</li>
              <li>No self-referrals, cookie stuffing, or misleading &ldquo;free forever&rdquo; claims</li>
              <li>No promotion targeting restricted jurisdictions (see <Link href="/terms">Terms of Service</Link>)</li>
              <li>Commissions on refunded or disputed orders are automatically reversed</li>
            </ul>
          </section>
          <section>
            <a
              href="mailto:partners@swiftbird.app?subject=SwiftBird%20Affiliate%20Application"
              className="btn btn-primary"
            >
              Apply via partners@swiftbird.app
            </a>
          </section>
        </>
      );
  }
}

export function LegalPageView({ page }: { page: LegalSlug }) {
  const meta = HEADERS[page];
  const titles = useMemo(
    () => ({
      zh: `${meta.title.zh} — 飞羽加速 SwiftBird`,
      en: `${meta.title.en} — SwiftBird`,
    }),
    [meta.title.en, meta.title.zh],
  );
  const { locale, setLocale } = usePortalLocale(titles);
  const zh = locale === 'zh';

  return (
    <>
      <SiteHeader
        locale={locale}
        onLocaleChange={setLocale}
        navItems={[
          { href: '/privacy', label: zh ? '隐私' : 'Privacy', active: page === 'privacy' },
          { href: '/terms', label: zh ? '条款' : 'Terms', active: page === 'terms' },
          { href: '/refund', label: zh ? '退款' : 'Refunds', active: page === 'refund' },
          { href: '/no-logs', label: zh ? '无日志' : 'No-Logs', active: page === 'no-logs' },
          { href: '/affiliates', label: zh ? '联盟' : 'Affiliates', active: page === 'affiliates' },
        ]}
        ctaHref="/#download"
        ctaLabel={zh ? '下载客户端' : 'Download App'}
      />

      <main className="subpage-main">
        <div className="wrap subpage-narrow">
          <div className="subpage-header">
            <div className="eyebrow" style={{ marginBottom: 14 }}>
              <span className="eyebrow-dot" aria-hidden="true" />
              <span>{zh ? `最后更新：${UPDATED_AT.zh}` : `Last updated: ${UPDATED_AT.en}`}</span>
            </div>
            <h1 className="subpage-title">{meta.title[locale]}</h1>
            <p className="subpage-lead">{meta.subtitle[locale]}</p>
          </div>

          <article className="card legal-article">{renderBody(page, locale)}</article>
        </div>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
