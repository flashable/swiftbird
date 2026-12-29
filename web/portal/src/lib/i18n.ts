import type { AppRelease, Plan } from '@swiftbird/shared-types';

export type Locale = 'zh' | 'en';

export const LOCALE_STORAGE_KEY = 'sb_portal_lang';

export type PlatformKey = 'windows' | 'macos' | 'android' | 'ios' | 'harmony';

export interface PlatformMeta {
  key: PlatformKey;
  label: string;
  shortDesc: string;
  ctaLabel: string;
}

export interface PortalDictionary {
  metaTitle: string;
  metaDescription: string;
  skipToContent: string;
  brandName: string;
  brandSub: string;
  nav: {
    download: string;
    features: string;
    pricing: string;
    faq: string;
    cta: string;
    menuOpen: string;
    menuClose: string;
    langLabel: string;
  };
  noticePrefix: string;
  noticeClose: string;
  hero: {
    eyebrow: string;
    titleLine1: string;
    titleLine2: string;
    desc: string;
    primaryCta: (osLabel: string, version?: string) => string;
    secondaryCta: string;
    facts: { value: string; label: string }[];
  };
  preview: {
    windowLabel: string;
    accountHint: string;
    announcementFallback: string;
    btnConnected: string;
    durationSample: string;
    downSample: string;
    upSample: string;
    modeSmart: string;
    modeSmartHint: string;
    modeGlobal: string;
    modeGlobalHint: string;
    autoSelectTitle: string;
    autoSelectSub: string;
    memberTitle: string;
    memberSub: string;
    memberBtn: string;
  };
  features: {
    title: string;
    subtitle: string;
    items: { key: 'zero' | 'split' | 'shield' | 'devices'; title: string; desc: string }[];
  };
  download: {
    title: string;
    subtitle: string;
    countBadge: (n: number) => string;
    detectedHint: (osLabel: string) => string;
    verifyGuideBtn: string;
    currentDevice: string;
    storeLabel: string;
    storeVerify: string;
    copySha: string;
    copiedSha: string;
    copiedToast: (platform: string) => string;
    defaultChangelog: string;
    emptyTitle: string;
    emptyDesc: string;
    errorTitle: string;
    errorDesc: string;
    retry: string;
    platforms: PlatformMeta[];
  };
  verifyModal: {
    title: string;
    subtitle: string;
    close: string;
    copyCmd: string;
    copiedCmd: string;
    items: { os: string; tip: string; command?: string }[];
  };
  pricing: {
    title: string;
    subtitle: string;
    ctaTop: string;
    popularBadge: string;
    saveBadge: (pct: number) => string;
    perDays: (days: number, daily: string) => string;
    devices: (n: number) => string;
    traffic: (gb: number) => string;
    platformsLine: string;
    cardCta: string;
    emptyDesc: string;
    errorDesc: string;
    retry: string;
    footnote: string;
  };
  faq: {
    title: string;
    subtitle: string;
    items: { q: string; a: string }[];
  };
  footer: {
    brandLine: string;
    platforms: string;
    account: string;
    privacy: string;
    terms: string;
    refund: string;
    noLogs: string;
    affiliates: string;
    telegram: string;
    github: string;
    releases: string;
    backToTop: string;
    copyright: string;
  };
}

export const DICT: Record<Locale, PortalDictionary> = {
  zh: {
    metaTitle: '飞羽加速 SwiftBird — 跨平台网络加速工具',
    metaDescription: '支持 Windows、macOS、Android、iOS 和鸿蒙 NEXT，下载打开点一下就能连，一个账号多设备通用。',
    skipToContent: '跳到主要内容',
    brandName: '飞羽加速',
    brandSub: 'SwiftBird',
    nav: {
      download: '客户端下载',
      features: '产品特点',
      pricing: '方案规格',
      faq: '常见问题',
      cta: '下载客户端',
      menuOpen: '打开导航菜单',
      menuClose: '关闭导航菜单',
      langLabel: '切换界面语言',
    },
    noticePrefix: '公告',
    noticeClose: '关闭公告',
    hero: {
      eyebrow: 'Windows · macOS · Android · iOS · 鸿蒙 NEXT',
      titleLine1: '装好就能连，',
      titleLine2: '手机电脑用一个号',
      desc: '不用导入配置，也不用自己改代理设置。下载打开点一下就能连，默认智能分流，本地常用应用直接走宽带。',
      primaryCta: (osLabel, version) => `下载 ${osLabel} 版${version ? ` v${version}` : ''}`,
      secondaryCta: '查看全平台版本',
      facts: [
        { value: '3 GB', label: '新设备体验流量' },
        { value: '最多 4 台', label: '手机电脑同时在线' },
        { value: '五端通用', label: '账号自动同步' },
      ],
    },
    preview: {
      windowLabel: '飞羽加速客户端界面',
      accountHint: '试用账号 · 点此登录/绑定',
      announcementFallback: '新版本已发布，支持五端同步连接',
      btnConnected: '已连接',
      durationSample: '00:12:38',
      downSample: '6.42 MB/s',
      upSample: '1.84 MB/s',
      modeSmart: '智能分流',
      modeSmartHint: '国内直连',
      modeGlobal: '全局模式',
      modeGlobalHint: '全部加速',
      autoSelectTitle: '自动选择 · 香港 01',
      autoSelectSub: '自动连接最快可用地区',
      memberTitle: '剩余 2.82 GB 体验流量',
      memberSub: '已用 184 MB · 体验方案 · 支持 2 台设备',
      memberBtn: '详情',
    },
    features: {
      title: '产品特点',
      subtitle: '打开就能用，不用折腾参数。',
      items: [
        {
          key: 'zero',
          title: '打开就用',
          desc: '不用导入订阅地址，打开后自动选较快线路。',
        },
        {
          key: 'split',
          title: '智能分流',
          desc: '本地网站和应用直接走宽带，只加速需要走的流量。',
        },
        {
          key: 'shield',
          title: '加密与哈希校验',
          desc: '全程加密传输，所有直链包都附 SHA256 供下载后核对。',
        },
        {
          key: 'devices',
          title: '五端通用',
          desc: '支持 Windows、macOS、Android、iOS 和鸿蒙 NEXT，换设备登录即同步。',
        },
      ],
    },
    download: {
      title: '客户端下载',
      subtitle: '版本与 SHA256 与官方发布同步，新版直接覆盖安装。',
      countBadge: (n) => `当前已发布 ${n} 个平台`,
      detectedHint: (osLabel) => `识别到你的系统是 ${osLabel}，已在下方标出对应版本。`,
      verifyGuideBtn: '安装与校验说明',
      currentDevice: '当前设备',
      storeLabel: '官方商店分发',
      storeVerify: '商店官方签名',
      copySha: '复制 SHA256',
      copiedSha: '已复制 SHA256',
      copiedToast: (platform) => `已复制 ${platform} 安装包 SHA256`,
      defaultChangelog: '常规更新与稳定性修复',
      emptyTitle: '暂无已发布的安装包',
      emptyDesc: '请稍后刷新页面，或联系页脚 Telegram 群获取最新包。',
      errorTitle: '暂时拉不到版本信息',
      errorDesc: '网络波动或服务繁忙，点右侧按钮重试。',
      retry: '重试',
      platforms: [
        { key: 'windows', label: 'Windows', shortDesc: 'Windows 10 / 11 (64位)', ctaLabel: '下载 .exe' },
        { key: 'macos', label: 'macOS', shortDesc: 'Apple Silicon / Intel 通用', ctaLabel: '下载 .dmg' },
        { key: 'android', label: 'Android', shortDesc: 'Android 7.0+ (ARM64)', ctaLabel: '下载 APK' },
        { key: 'ios', label: 'iOS / iPadOS', shortDesc: 'iOS 15.0+ · TestFlight 公测版', ctaLabel: '获取 iOS 版' },
        { key: 'harmony', label: '鸿蒙 NEXT', shortDesc: 'HarmonyOS NEXT 5.0+', ctaLabel: '获取鸿蒙版' },
      ],
    },
    verifyModal: {
      title: '安装与 SHA256 校验',
      subtitle: '安装前可以比对哈希值，确认文件完整。',
      close: '关闭弹窗',
      copyCmd: '复制命令',
      copiedCmd: '已复制',
      items: [
        {
          os: 'Windows (PowerShell)',
          tip: '如果弹出 SmartScreen 提示，核对哈希一致后点「更多信息 → 仍要运行」。',
          command: 'Get-FileHash .\\SwiftBird-*.exe -Algorithm SHA256',
        },
        {
          os: 'macOS (Terminal)',
          tip: '首次打开若被拦截，在「系统设置 → 隐私与安全性」里点「仍要打开」。',
          command: 'shasum -a 256 ~/Downloads/SwiftBird-*.dmg',
        },
        {
          os: 'Android',
          tip: '安装 APK 时，按系统提示临时允许当前浏览器或文件管理器安装。',
        },
        {
          os: 'iOS (TestFlight)',
          tip: '在 App Store 安装苹果官方 TestFlight，通过测试邀请链接或兑换码接受安装，无需自签。',
        },
        {
          os: '鸿蒙 NEXT',
          tip: '通过商店或签名通道安装，系统会自动校验签名。',
        },
      ],
    },
    pricing: {
      title: '方案规格',
      subtitle: '可先在客户端免费体验 3 GB，或在下方直接订阅开通。',
      ctaTop: '前往收银台',
      popularBadge: '推荐',
      saveBadge: (pct) => `省 ${pct}%`,
      perDays: (days, daily) => `/ ${days} 天（约 ${daily}/天）`,
      devices: (n) => `${n} 台设备同时在线`,
      traffic: (gb) => `每月 ${gb} GB 流量`,
      platformsLine: 'Windows / macOS / Android / iOS / 鸿蒙通用',
      cardCta: '选择方案',
      emptyDesc: '暂无公开方案，请在客户端查看。',
      errorDesc: '暂时拉不到方案列表，请稍后重试。',
      retry: '重试',
      footnote: '首次直购享受 30 天退款保障，付款由受监管第三方支付机构安全处理。',
    },
    faq: {
      title: '常见问题',
      subtitle: '安装和使用里常见的几个问题。',
      items: [
        {
          q: '新用户怎么试用？',
          a: '下载对应客户端打开就能自动领 3 GB 体验流量，先测测速度再决定。',
        },
        {
          q: '手机和电脑能同时用吗？',
          a: '能。同一个账号支持多台设备同时在线，新设备登录就行。',
        },
        {
          q: '会影响国内常用应用吗？',
          a: '不会。默认开着智能分流，微信、淘宝和国内视频直接走本地宽带。',
        },
        {
          q: '怎么更新版本？',
          a: '客户端里有更新提示，也可以直接在本页下最新包覆盖安装，原有设置不会丢。',
        },
        {
          q: '怎么确认下载包没被改过？',
          a: '点下载卡片底部的 SHA256 复制下来，再用「安装与校验说明」里的命令核对一下。',
        },
      ],
    },
    footer: {
      brandLine: '飞羽加速 SwiftBird',
      platforms: 'Windows / macOS / Android / iOS / HarmonyOS NEXT',
      account: '我的账号',
      privacy: '隐私政策',
      terms: '服务条款',
      refund: '退款政策',
      noLogs: '无日志说明',
      affiliates: '联盟合作',
      telegram: 'Telegram 群',
      github: 'GitHub 仓库',
      releases: '版本下载',
      backToTop: '回到顶部',
      copyright: '© 2026 SwiftBird',
    },
  },
  en: {
    metaTitle: 'SwiftBird — One-Tap VPN with Smart Routing & Zero Setup',
    metaDescription: 'Install, tap once, and protect every device with one account. Smart Routing keeps local apps direct, with SHA256-verified builds for Windows, macOS, Android, and iOS.',
    skipToContent: 'Skip to main content',
    brandName: 'SwiftBird',
    brandSub: 'Smart VPN',
    nav: {
      download: 'Downloads',
      features: 'Features',
      pricing: 'Plans',
      faq: 'FAQ',
      cta: 'Download',
      menuOpen: 'Open navigation menu',
      menuClose: 'Close navigation menu',
      langLabel: 'Switch language',
    },
    noticePrefix: 'Notice',
    noticeClose: 'Dismiss notice',
    hero: {
      eyebrow: 'Windows · macOS · Android · iOS · No-Logs Policy',
      titleLine1: 'One-tap VPN built',
      titleLine2: 'for zero setup.',
      desc: 'No config files or proxy tweaking. Smart Routing keeps local apps direct, with encrypted cross-platform apps synced under one account.',
      primaryCta: (osLabel, version) => `Download for ${osLabel}${version ? ` v${version}` : ''}`,
      secondaryCta: 'All Platforms',
      facts: [
        { value: '3 GB Free', label: 'No card required to test' },
        { value: '30-Day', label: 'Money-back guarantee' },
        { value: 'Up to 4', label: 'Devices online at once' },
      ],
    },
    preview: {
      windowLabel: 'SwiftBird app home screen',
      accountHint: 'Trial account · Tap to sign in',
      announcementFallback: 'Latest release available across 5 platforms',
      btnConnected: 'Connected',
      durationSample: '00:12:38',
      downSample: '6.42 MB/s',
      upSample: '1.84 MB/s',
      modeSmart: 'Smart Routing',
      modeSmartHint: 'Local direct',
      modeGlobal: 'Global Mode',
      modeGlobalHint: 'All traffic',
      autoSelectTitle: 'Auto · Frankfurt 01',
      autoSelectSub: 'Connects to the fastest available region',
      memberTitle: '2.82 GB trial data left',
      memberSub: '184 MB used · 2 devices',
      memberBtn: 'Details',
    },
    features: {
      title: 'Features',
      subtitle: 'Open and connect. No tuning needed.',
      items: [
        {
          key: 'zero',
          title: 'Open and connect',
          desc: 'No subscription URLs or manual proxy rules. Picks a fast route on launch.',
        },
        {
          key: 'split',
          title: 'Smart Routing',
          desc: 'Local apps stay direct on your broadband. Only target traffic uses the tunnel.',
        },
        {
          key: 'shield',
          title: 'Encrypted & verified',
          desc: 'Encrypted in transit. Every direct download publishes its SHA256 checksum.',
        },
        {
          key: 'devices',
          title: '5 platforms, one account',
          desc: 'Windows, macOS, Android, iOS, and HarmonyOS NEXT stay synced when you sign in.',
        },
      ],
    },
    download: {
      title: 'Downloads',
      subtitle: 'Versions and SHA256 checksums match the official release channel. Install over the old version to update.',
      countBadge: (n) => `${n} platform${n === 1 ? '' : 's'} published`,
      detectedHint: (osLabel) => `Detected ${osLabel}. Matching download is highlighted below.`,
      verifyGuideBtn: 'Install & verify',
      currentDevice: 'Your OS',
      storeLabel: 'App Store',
      storeVerify: 'Store signed',
      copySha: 'Copy SHA256',
      copiedSha: 'Copied',
      copiedToast: (platform) => `Copied SHA256 for ${platform}`,
      defaultChangelog: 'General updates and stability fixes',
      emptyTitle: 'No installers published yet',
      emptyDesc: 'Check back soon or ask in the Telegram group in the footer.',
      errorTitle: 'Could not load releases',
      errorDesc: 'Please try again in a moment.',
      retry: 'Retry',
      platforms: [
        { key: 'windows', label: 'Windows', shortDesc: 'Windows 10 / 11 (64-bit)', ctaLabel: 'Download .exe' },
        { key: 'macos', label: 'macOS', shortDesc: 'Apple Silicon & Intel', ctaLabel: 'Download .dmg' },
        { key: 'android', label: 'Android', shortDesc: 'Android 7.0+ (ARM64)', ctaLabel: 'Download APK' },
        { key: 'ios', label: 'iOS / iPadOS', shortDesc: 'iOS 15.0+ · TestFlight Beta', ctaLabel: 'Get for iOS' },
        { key: 'harmony', label: 'HarmonyOS', shortDesc: 'HarmonyOS NEXT 5.0+', ctaLabel: 'Get HarmonyOS' },
      ],
    },
    verifyModal: {
      title: 'Install & SHA256 check',
      subtitle: 'Compare the file hash with the checksum on the download card.',
      close: 'Close dialog',
      copyCmd: 'Copy',
      copiedCmd: 'Copied',
      items: [
        {
          os: 'Windows (PowerShell)',
          tip: 'If SmartScreen warns you, verify the hash first, then click "More info → Run anyway".',
          command: 'Get-FileHash .\\SwiftBird-*.exe -Algorithm SHA256',
        },
        {
          os: 'macOS (Terminal)',
          tip: 'If blocked on first open, allow it in System Settings → Privacy & Security.',
          command: 'shasum -a 256 ~/Downloads/SwiftBird-*.dmg',
        },
        {
          os: 'Android',
          tip: 'Allow your browser or file manager to install this APK when prompted.',
        },
        {
          os: 'iOS (TestFlight)',
          tip: 'Install Apple TestFlight from the App Store and join via the official invite link or redeem code.',
        },
        {
          os: 'HarmonyOS NEXT',
          tip: 'Installed through signed store channels with automatic OS verification.',
        },
      ],
    },
    pricing: {
      title: 'Plans',
      subtitle: 'Start with 3 GB free in the app, or subscribe directly below.',
      ctaTop: 'Go to Checkout',
      popularBadge: 'Popular',
      saveBadge: (pct) => `Save ${pct}%`,
      perDays: (days, daily) => `/ ${days} days (~${daily}/day)`,
      devices: (n) => `${n} devices online at once`,
      traffic: (gb) => `${gb} GB data per month`,
      platformsLine: 'Windows, macOS, Android, iOS & HarmonyOS',
      cardCta: 'Select Plan',
      emptyDesc: 'No public plans listed right now. Check inside the app.',
      errorDesc: 'Could not load plans. Please try again.',
      retry: 'Retry',
      footnote: 'Backed by our 30-day money-back guarantee. Secure payments handled by regulated providers.',
    },
    faq: {
      title: 'FAQ',
      subtitle: 'Common questions about privacy, billing, and installing SwiftBird.',
      items: [
        {
          q: 'How do I try it before paying?',
          a: 'Download the app and open it. New devices receive 3 GB of free trial data automatically — no credit card required.',
        },
        {
          q: 'Do you keep browsing logs?',
          a: 'No. We never record browsing history, visited domains, DNS queries, or traffic contents. See our No-Logs Commitment page for full engineering details.',
        },
        {
          q: 'What is your refund policy?',
          a: 'First-time direct purchases are backed by a 30-day money-back guarantee. Contact support@swiftbird.app with your order number.',
        },
        {
          q: 'Can I use it on my phone and computer at the same time?',
          a: 'Yes. Sign in with the same account on up to 4 devices simultaneously across Windows, macOS, Android, and iOS.',
        },
        {
          q: 'How do I verify an installer checksum?',
          a: 'Copy the SHA256 on the download card and run the command inside "Install & verify" to confirm the binary is untouched.',
        },
      ],
    },
    footer: {
      brandLine: 'SwiftBird',
      platforms: 'Cross-Platform Smart VPN',
      account: 'Manage Account',
      privacy: 'Privacy Policy',
      terms: 'Terms of Service',
      refund: 'Refund Policy',
      noLogs: 'No-Logs',
      affiliates: 'Affiliates',
      telegram: 'Community',
      github: 'GitHub',
      releases: 'Releases',
      backToTop: 'Back to top',
      copyright: '© 2026 SwiftBird · support@swiftbird.app',
    },
  },
};

export function detectInitialLocale(): Locale {
  if (typeof window === 'undefined') return 'en';
  try {
    const param = new URLSearchParams(window.location.search).get('lang')?.toLowerCase();
    if (param === 'en' || param === 'zh') return param;
  } catch {
    // ignore URL parse errors
  }
  try {
    const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY);
    if (saved === 'zh' || saved === 'en') return saved;
  } catch {
    // ignore storage errors
  }
  return 'en';
}

export function formatFileSize(bytes: number | undefined, locale: Locale): string {
  if (!bytes || bytes <= 0) return DICT[locale].download.storeLabel;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function formatMoney(cents: number, currency: string | undefined, locale: Locale, decimals = 0): string {
  const cur = (currency || 'USD').toUpperCase();
  const value = (cents / 100).toFixed(decimals);
  if (cur === 'USD') return `$${value}`;
  if (cur === 'EUR') return `€${value}`;
  if (cur === 'GBP') return `£${value}`;
  return locale === 'zh' ? `¥${value}` : `CN¥${value}`;
}

const HAS_CJK = /[\u4e00-\u9fff]/;

export function localizePlan(plan: Plan, locale: Locale): { name: string; description: string } {
  const code = (plan.code || '').toLowerCase();
  let name = plan.name;
  let description = plan.description;

  if (locale === 'zh') {
    if (!HAS_CJK.test(name)) {
      if (code.includes('month') || plan.duration_days <= 35) name = '月卡';
      else if (code.includes('quarter') || plan.duration_days <= 100) name = '季卡';
      else if (code.includes('half') || plan.duration_days <= 190) name = '半年卡';
      else if (code.includes('year') || code.includes('annual') || plan.duration_days >= 350) name = '年卡';
      else name = `${plan.duration_days} 天方案`;
    }
    if (!HAS_CJK.test(description)) {
      const gb = Math.round(plan.monthly_traffic_bytes / 1024 / 1024 / 1024);
      description = `${plan.duration_days} 天有效，每月 ${gb} GB，支持 ${plan.max_devices} 台设备同时在线`;
    }
    return { name, description };
  }

  if (HAS_CJK.test(name)) {
    if (code.includes('month') || plan.duration_days <= 35) name = 'Monthly';
    else if (code.includes('quarter') || plan.duration_days <= 100) name = 'Quarterly';
    else if (code.includes('half') || plan.duration_days <= 190) name = 'Semi-Annual';
    else if (code.includes('year') || code.includes('annual') || plan.duration_days >= 350) name = 'Annual';
    else name = `${plan.duration_days}-Day Plan`;
  }

  if (HAS_CJK.test(description)) {
    const gb = Math.round(plan.monthly_traffic_bytes / 1024 / 1024 / 1024);
    description = `Valid for ${plan.duration_days} days, up to ${plan.max_devices} devices online, ${gb} GB/mo.`;
  }

  return { name, description };
}

export function localizeReleaseChangelog(rel: AppRelease | undefined, locale: Locale): string {
  const fallback = DICT[locale].download.defaultChangelog;
  if (!rel?.changelog) return fallback;
  if (locale === 'en' && HAS_CJK.test(rel.changelog)) return fallback;
  if (locale === 'zh' && !HAS_CJK.test(rel.changelog)) return fallback;
  return rel.changelog;
}

export function localizeReleaseOs(rel: AppRelease | undefined, fallback: string, locale: Locale): string {
  if (!rel?.min_os_version) return fallback;
  if (locale === 'en' && HAS_CJK.test(rel.min_os_version)) return fallback;
  return rel.min_os_version;
}
