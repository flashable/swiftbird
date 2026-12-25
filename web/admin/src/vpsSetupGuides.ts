import type { VpsOffer } from '@swiftbird/shared-types';

export interface VpsSetupGuide {
  bestRegion: string;
  steps: string[];
  pitfall: string;
}

const PROVIDER_GUIDES: Record<string, VpsSetupGuide> = {
  'Oracle Cloud': {
    bestRegion: '新加坡 / 日本东京 / 韩国春川 / 大阪（主区域选定后终身不可改）',
    steps: [
      '关闭 VPN/代理，使用本人真实常用宽带与真实信用卡（Visa/Mastercard，非预付卡）注册。',
      '客户类型选 Individual；主区域优先选「新加坡」或「日本东京」（兼顾低延迟与可用性）。',
      '进入控制台后创建 Compute 实例，镜像选 Ubuntu 22.04/24.04；优先开 Always Free ARM A1（4C24G 可拆 2 台）。',
      '到 VCN → Security List 放行入站 TCP 443（及按需 UDP 端口），再回本页点「一键添为节点」。',
    ],
    pitfall: '主区域一旦选错无法修改；注册切勿开代理否则极易 ABC 报错拒卡。免费 ARM 缺货时可升级 PAYG 按量账户（仅使用免费额度仍为 0 元）。',
  },
  'Google Cloud': {
    bestRegion: '台湾 (asia-east1) / 东京 (asia-northeast1) / 新加坡 (asia-southeast1)',
    steps: [
      '绑定信用卡领取 $300 新客试用金，第一时间在 Billing 设置 $10 预算告警。',
      '创建 Compute Engine → 选 e2-micro / e2-small（Ubuntu 22.04），网络层级选 Standard Tier 更省出站费。',
      '在 VPC Firewall 新增规则放行 TCP 443 与所需 UDP 端口。',
      '记录公网 IP，回到本页点「一键添为节点」执行装机脚本。',
    ],
    pitfall: 'GCP Premium 网络出站流量单价较高，务必切 Standard Tier 并定期看账单；试用期结束前手动清理避免扣费。',
  },
  'Microsoft Azure': {
    bestRegion: '东亚香港 (East Asia) / 东南亚新加坡 (Southeast Asia) / 日本东部',
    steps: [
      '用 Microsoft 账号实名绑卡激活 $200 试用额度（或学生免卡 $100）。',
      '创建虚拟机选 B1s / B2pts v2，镜像 Ubuntu 22.04 LTS，区域优先东亚或新加坡。',
      '在「网络 → 入站端口规则」放行 TCP 443（及按需 UDP）。',
      '复制公网 IP 到本页一键接入，并在 Cost Management 设置预算提醒。',
    ],
    pitfall: 'Azure 出站流量超出免费 100GB 后计费较贵，且免费试用 30 天到期后需确认不自动升级付费。',
  },
  'AWS EC2': {
    bestRegion: '东京 (ap-northeast-1) / 新加坡 (ap-southeast-1) / 香港 (ap-east-1)',
    steps: [
      '注册 AWS 账号并立刻进入 Billing → Budgets 设置 $5 零超支预算告警。',
      '启动 EC2 实例，选 Ubuntu Server 22.04 LTS + t3.micro/t4g.micro，确认在免费计划额度内。',
      '安全组（Security Group）放行入站 TCP 443（SSH 22 建议限制为你自己的 IP）。',
      '绑定公网 IP 或弹性 IP 后，回本页一键添加为节点。',
    ],
    pitfall: '务必优先确认账户为新 Free Plan（带额度上限）还是老版按量免费层，超过 100GB 出站流量会产生费用。',
  },
  'AWS Activate': {
    bestRegion: '东京 (ap-northeast-1) / 新加坡 (ap-southeast-1)',
    steps: [
      '准备真实项目官网/域名与企业邮箱，填写初创公司产品信息提交 Activate Founders 申请。',
      '额度到账后在 AWS Billing → Credits 核对有效期与可用服务范围。',
      '优先用于 Lightsail 或 EC2（东京/新加坡），避免高单价 NAT 网关吞光额度。',
      '配置 Budgets 告警并定期检查剩余代金券。',
    ],
    pitfall: '审核注重真实业务网站与域名一致性；额度到期前提前迁移业务以免触发全价扣费。',
  },
  'Google Cloud Startups': {
    bestRegion: '台湾 (asia-east1) / 新加坡 (asia-southeast1)',
    steps: [
      '使用公司域名邮箱与可访问的产品官网提交 Cloud Startups 计划申请。',
      '获批后关联到结算账户，创建 Standard Tier 网络的 Ubuntu 虚机。',
      '防火墙放行 TCP 443 / 按需 UDP 并限制管理端口。',
      '设置月度预算告警，随时关注代金券消耗进度。',
    ],
    pitfall: '纯个人无官网或明显代理营销站点很难通过审核，请按真实软件/SaaS 项目资料提交。',
  },
  'Microsoft Founders Hub': {
    bestRegion: '东亚香港 / 东南亚新加坡 / 日本东部',
    steps: [
      '用真实 LinkedIn 与公司/产品说明提交 Microsoft for Startups 申请。',
      '通过后领取 Azure 额度，优先开 Ubuntu 22.04 小规格虚机做控制面或合规业务。',
      '配置网络安全组放行 443，回本页一键接入节点。',
      '按季度完成里程碑任务可解锁更高额度层级。',
    ],
    pitfall: '不要在免费额度账户里跑 BT/垃圾邮件/滥用扫描，否则整个 Azure 租户会被封禁。',
  },
  'DigitalOcean / Linode': {
    bestRegion: '新加坡 (SGP1) / 东京 (Tokyo)',
    steps: [
      '通过新客活动链接注册绑卡领取试用额度（注意通常 60 天有效）。',
      '创建 Droplet/Linode：镜像 Ubuntu 22.04 LTS，选最便宜 $4-$6 档即可跑稳定节点。',
      '选用 SSH 密钥登录并放行防火墙 TCP 443 / 按需 UDP。',
      '复制 IP 回本页一键添加节点；IP 若异常可直接删机重建免费换 IP。',
    ],
    pitfall: '试用额度到期不会自动清零资源，不用时务必手动 Destroy 实例。',
  },
  RackNerd: {
    bestRegion: '洛杉矶 DC-02 / 圣何塞 / 西雅图（大陆访问优先美西）',
    steps: [
      '优先在 Specials 促销页抢购 $10-$18/年 档位（看清流量包 ≥ 2TB）。',
      '下单选择 Ubuntu 22.04，机房优先 Los Angeles DC-02（联通/电信相对友好）。',
      '支付后在邮件获取 root IP/密码（或后台重装系统），第一时间改用 SSH 密钥。',
      '确认无端口封锁后，回本页点「一键添为节点」装机上线。',
    ],
    pitfall: '普通国际线路晚高峰偶有抖动，适合做高性价比备线；更换 IP 约 $3/次。',
  },
  CloudCone: {
    bestRegion: '洛杉矶 (Multacom / DC1)',
    steps: [
      '先在账户 Billing 充值小额余额（按小时或特价年付扣款）。',
      '在 VPS 活动页选洛杉矶低价 SC2/VPS 套餐，系统选 Ubuntu 22.04。',
      '开通后测试国内三网延迟与 443 连通性，再接入本后台。',
      '开启自动快照前留意是否额外计费。',
    ],
    pitfall: '促销库存变动快，下单时认准带退款保障或按小时可销毁的套餐；换 IP 约 $2/次。',
  },
  Netcup: {
    bestRegion: '纽伦堡 / 维也纳（欧洲大流量落地）',
    steps: [
      '注册账号需填写真实姓名地址并通过账单/邮箱验证（偶尔需人工核验）。',
      '选择 VPS Lite / Root Server，按月或年付合约确认最低绑定周期。',
      '在 Customer Control Panel 安装 Ubuntu 22.04，放行防火墙 443。',
      '适合做欧洲节点或大流量下载/中转后端，接入本后台统一调度。',
    ],
    pitfall: '部分套餐带 12 个月合约期且需提前 31 天发起解约，下单前看清 Contract Period。',
  },
  IONOS: {
    bestRegion: '美国 / 德国 / 英国（低价入门控制面/备线）',
    steps: [
      '核对 $1-$2/月 活动价对应的首月/年付期限及续费原价。',
      '下单时选 Ubuntu 22.04，关闭不需要的付费备份/附加域名插件。',
      '进入云面板安全组放行 TCP 443，测试 SSH 连接后接入本后台。',
      '续费涨价前提前在后台评估是否迁移。',
    ],
    pitfall: '新户注册有时会电话人工核实，提前关闭无用的付费附加项避免账单翻倍。',
  },
  GreenCloud: {
    bestRegion: '日本东京 / 新加坡 / 香港（Budget KVM 特价机）',
    steps: [
      '优先盯 Budget KVM Sale 页面的日本/新加坡库存，看清是否标有 SoftBank/IIJ。',
      '下单选 Ubuntu 22.04，注意部分特价款为年付不可退款（Non-refundable）。',
      '开通后确认公网 IP 可达，再通过本页一键装机上线。',
      '亚太机房晚高峰性能通常优于美西普通线路。',
    ],
    pitfall: '部分极低价套餐限制 CPU 长期占满或禁止代理公开滥用，务必配合本后台审计规则拦截 BT/SMTP。',
  },
  'Hetzner Cloud': {
    bestRegion: '新加坡 (SIN) / 德国芬兰 (FSN1/HEL1)',
    steps: [
      '使用真实资料注册账号（Hetzner 风控较严，切忌开代理注册，可能需上传证件/预充值）。',
      '创建项目 → 添加 Ubuntu 22.04 服务器，首选 CX22/CAX11（欧洲 20TB 流量极划算）。',
      '在 Cloud Firewall 放行入站 TCP 443 / 按需 UDP，建议只留密钥登录 SSH。',
      '回本页一键添为节点；按小时计费，IP 异常可直接删机重建。',
    ],
    pitfall: '欧洲机房直连延迟约 160-220ms，适合做 AI/流媒体/大流量落地；严禁 BT 否则极易收 DMCA 封号。',
  },
  OVHcloud: {
    bestRegion: '新加坡 / 悉尼 / 欧美机房',
    steps: [
      '注册并通过身份验证，在 VPS 配置器选基础款（关注月流量与自带 DDoS 防护）。',
      '系统选 Ubuntu 22.04，开通后确认默认防火墙已放行 443。',
      '适合抗打/高稳控制面或海外地区骨干节点。',
      '复制公网 IP 回到本页完成节点接入。',
    ],
    pitfall: '部分亚太区（新加坡/悉尼）月流量上限较严格，超额会限速，记得在本后台设置 95% 自动降权。',
  },
  'BuyVM (FranTech)': {
    bestRegion: '拉斯维加斯 (LV) / 纽约 / 卢森堡（不限流量）',
    steps: [
      '通过真实 IP 下单（切勿挂代理，极易被 MaxMind 判定欺诈拒单）。',
      '挑选有货的 Slice 套餐，安装 Ubuntu 22.04 并确认 Stallion 面板状态正常。',
      '卢森堡机房抗版权投诉强，拉斯维加斯对美西友好。',
      '开通后回本页一键装机上线。',
    ],
    pitfall: '热门低价款经常缺货，可用本后台 WHMCS 自动轮询蹲守补货；换 IP 需付费或工单。',
  },
  Contabo: {
    bestRegion: '新加坡 / 日本东京 / 欧美（大内存大流量）',
    steps: [
      '核对配置与所在地区是否有 Location Fee（新加坡/日本通常有小额地区附加费）。',
      '系统选 Ubuntu 22.04，留意首月 Setup Fee 一次性开户费。',
      '开通时间可能从几分钟到数小时不等，收到邮件后再接入本后台。',
      '大内存非常合适同时跑控制面 + 监控 + 备节点。',
    ],
    pitfall: 'CPU 性能与 IO 在晚高峰有波动，建议主要做大流量落地或备份机，不建议当顶级游戏专线。',
  },
  'AWS Lightsail': {
    bestRegion: '东京 (Tokyo) / 新加坡 (Singapore) / 首尔 (Seoul)',
    steps: [
      '进入 Lightsail 创建实例：平台选 Linux/Unix → OS Only → Ubuntu 22.04 LTS。',
      '选择 $5-$10/月 档位（含 1–2TB 双向流量包），东京/新加坡延迟优秀。',
      '在实例 Networking 绑定免费 Static IP，并放行防火墙 TCP 443（及按需 UDP）。',
      '复制静态 IP 回本页一键添加节点；若 IP 异常可免费解绑重换静态 IP。',
    ],
    pitfall: 'Lightsail 亚太区部分套餐出站流量配额减半，下单时看清页面标注的 Monthly Transfer 额度。',
  },
  'Aliyun Intl': {
    bestRegion: '香港 / 新加坡 / 日本东京（轻量应用服务器）',
    steps: [
      '使用国际站账号开通轻量应用服务器（SWAS），镜像选 Ubuntu 22.04。',
      '优先看 30Mbps/200Mbps 峰值带宽与月流量包规格，香港/新加坡直连极快。',
      '在防火墙放行 TCP 443（及按需 UDP），建议仅作合规/低风险控制或中转。',
      '配合本后台严控审计规则，禁止 BT/SMTP 等高风险流量。',
    ],
    pitfall: '大厂国际站对高频跨境隧道同样有监控，请勿将主力账户下所有业务绑在同一台机器上。',
  },
  'Tencent Cloud Intl': {
    bestRegion: '香港 / 新加坡 / 东京（Lighthouse 锐驰/轻量）',
    steps: [
      '选择海外地域轻量应用服务器，系统选 Ubuntu 22.04 LTS。',
      '在控制台「防火墙」放行需要的端口，删除不需要的默认规则（如 3389）。',
      '极适合跑控制面、数据库、管理后台（回国低延迟、稳态高）。',
      '业务流量节点建议物理隔离到独立 VPS 厂商。',
    ],
    pitfall: '实名大厂机器不建议直接做大规模对外转发落地，优先用来托管控制面与后台。',
  },
  DMIT: {
    bestRegion: '洛杉矶 LAX.Pro (CN2 GIA) / 东京 / 香港',
    steps: [
      '认准产品线后缀：Pro 为 CN2 GIA 精品优化线路，EB 为 CMIN2/9929 性价比优化。',
      '选择 Ubuntu 22.04，确认当前有货并核对季付/年付账单周期。',
      '开通后测试晚高峰丢包与延迟，非常适合做核心 VIP 主力线路。',
      '接入本后台后设为「办公专线 / 精品节点」，并限制单用户最大带宽。',
    ],
    pitfall: '价格高于普通 VPS，务必在本后台开启「95% 流量自动降权」防超额断网；换 IP 参考约 $5/次。',
  },
  BandwagonHOST: {
    bestRegion: '美西 DC6 / DC9 (CN2 GIA-E) / 日本软银 / 荷兰联通',
    steps: [
      '优先选择 CN2 GIA-E 套餐（支持在 KiwiVM 后台一键迁移多个顶级机房）。',
      '付款前可搜索官网/促销可用优惠码降低年付成本，系统选 Ubuntu 22.04。',
      '在 KiwiVM 面板查看公网 IP 与 SSH 端口（搬瓦工默认 SSH 端口通常非 22）。',
      '填入本页一键添为节点，遇到波动可在 KiwiVM 切换 DC6/DC9/软银机房。',
    ],
    pitfall: '搬瓦工默认 SSH 端口是随机高位端口；自助付费换 IP 约 $8.79/次，日常务必开启防封审计规则。',
  },
  Vultr: {
    bestRegion: '东京 / 新加坡 / 大阪 / 洛杉矶',
    steps: [
      '点击进入后先到 Billing 充值小额余额（支持信用卡/PayPal/Crypto），方便弹性按小时扣费。',
      'Deploy → Cloud Compute → Regular Performance（$5-$6/月），系统选 Ubuntu 22.04 LTS。',
      '选好机房并开启 SSH 密钥，创建完成后放行防火墙 443 端口。',
      '若新开 IP 不通可直接 Destroy 销毁重开（按分钟计费，几乎零成本换 IP）。',
    ],
    pitfall: 'Vultr 部分热门机房 IP 段污染率较高，开通后先测连通性，不通就立刻删机重建换一段 IP。',
  },
  'LowEndBox 促销源': {
    bestRegion: '按具体促销帖选择（美西 / 日本 / 新加坡 / 欧洲）',
    steps: [
      '在 RSS 最新情报中筛选老牌商家（运营 ≥ 3 年、支持 PayPal 付款更稳）。',
      '下单前先查商家 Looking Glass 测速 IP，测试晚高峰延迟与丢包。',
      '优先按月或低额年付试水，不要一次性大额压单小厂商。',
      '开通后将新机信息通过「添加货源 / 一键添为节点」录入本后台。',
    ],
    pitfall: '超低价促销小厂商存在跑路或超售风险，仅适合做低成本备用节点，核心数据不要放上去。',
  },
};

export function getVpsSetupGuide(offer: VpsOffer): VpsSetupGuide {
  if (PROVIDER_GUIDES[offer.provider]) {
    return PROVIDER_GUIDES[offer.provider];
  }
  return {
    bestRegion: offer.region || '优先香港 / 新加坡 / 日本东京 / 美西',
    steps: [
      '关闭不必要代理并准备真实邮箱与支持外币的支付方式（PayPal / Visa / Mastercard）。',
      `按「${offer.plan_title}」核对月流量（${offer.monthly_traffic_cap_bytes ? '注意超额策略' : '核实带宽限制'}）与续费价格，系统统一选 Ubuntu 22.04 LTS。`,
      '开通后立刻配置 SSH 密钥登录，并在云商防火墙放行 TCP 443（及按需 UDP）。',
      '复制公网 IP 回到本页点击「一键添为节点」，复制装机命令执行即可上线。',
    ],
    pitfall: `换 IP 成本参考：${offer.ip_change_cost_note || '按厂商政策'}。新机上线后务必启用本后台防封审计规则（禁 BT / SMTP 25）。`,
  };
}
