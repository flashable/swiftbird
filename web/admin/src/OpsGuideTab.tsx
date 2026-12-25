import React, { useState } from 'react';
import {
  ArrowRight,
  BookOpen,
  Compass,
  GitBranch,
  HelpCircle,
  ShieldCheck,
} from 'lucide-react';

type GuideSection = 'glossary' | 'daily' | 'switch' | 'select' | 'safety';

interface Props {
  onNavigate: (tab: 'dashboard' | 'nodes' | 'vps_pool' | 'users' | 'codes' | 'agents' | 'marketing' | 'tickets' | 'releases') => void;
}

const SECTIONS: { key: GuideSection; label: string; icon: React.ReactNode }[] = [
  { key: 'glossary', label: '1. 名词大白话（含 UDP）', icon: <HelpCircle size={13} /> },
  { key: 'daily', label: '2. 新手日常怎么运营', icon: <BookOpen size={13} /> },
  { key: 'switch', label: '3. 怎么切链路 / 应急回滚', icon: <GitBranch size={13} /> },
  { key: 'select', label: '4. 怎么优选 VPS 省钱', icon: <Compass size={13} /> },
  { key: 'safety', label: '5. 防封与合规底线', icon: <ShieldCheck size={13} /> },
];

export function OpsGuideTab({ onNavigate }: Props) {
  const [sec, setSec] = useState<GuideSection>('glossary');

  return (
    <>
      <div className="card card-fixed">
        <div className="card-header" style={{ marginBottom: 10 }}>
          <div>
            <div style={{ fontWeight: 600, fontSize: 15 }}>飞羽运营台 · 新手小白速查手册</div>
            <div style={{ fontSize: 12, color: 'var(--muted)', marginTop: 3 }}>
              不讲复杂技术黑话，按「看得懂名词 → 会日常巡检 → 会切链路排障 → 会挑便宜好用的机子」顺序整理。
            </div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button className="btn btn-sm" onClick={() => onNavigate('vps_pool')}>
              去 VPS 货源池 <ArrowRight size={12} />
            </button>
            <button className="btn btn-sm" onClick={() => onNavigate('nodes')}>
              去节点与防封 <ArrowRight size={12} />
            </button>
          </div>
        </div>
        <div className="chip-bar" style={{ marginBottom: 0 }}>
          {SECTIONS.map((s) => (
            <button
              key={s.key}
              className={`chip ${sec === s.key ? 'active' : ''}`}
              style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}
              onClick={() => setSec(s.key)}
            >
              {s.icon} {s.label}
            </button>
          ))}
        </div>
      </div>

      <div className="card table-card">
        <div className="list-scroll" style={{ padding: '4px 6px 12px', lineHeight: 1.75, fontSize: 13.5 }}>
          {sec === 'glossary' && (
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(320px, 1fr))', gap: 12 }}>
              <div className="card" style={{ background: 'var(--bg)' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
                  <strong style={{ color: 'var(--accent)' }}>UDP / UDP Full Cone 是干什么的？</strong>
                  <span className="badge badge-ok">仅后台看</span>
                </div>
                <p style={{ margin: 0, color: 'var(--muted)' }}>
                  平时刷网页、看视频走的是 <strong>TCP</strong>（像寄挂号信，丢一页必须重寄，稳但稍慢）；
                  <strong>打联机游戏、语音/视频通话、远程桌面</strong> 走的是 <strong>UDP</strong>（像打电话，追求实时不卡顿）。<br />
                  <strong>Full Cone（全锥形 NAT）</strong> 表示这台机允许外部顺畅回连——给 Switch/PS5/Steam 联机开着它，不容易出现「匹配不到人」或「语音没声音」。
                  <br /><strong>结论：</strong>只给网页/视频用的普通节点不用管，关着就行；准备放进「游戏专线」的节点再开。App 端不需要把这个词展示给普通用户。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>控制面 vs 节点（大脑 vs 干活机）</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  <strong>控制面</strong>是“大脑”（管账号、订单、官网、后台、安装包），不走用户的加速流量；
                  <strong>节点</strong>是“干活机”（真正转发用户流量）。两者分开放在不同服务器上，哪怕某台节点坏了，用户照样能登录、看官网、自动切到别的节点。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>线路类型（CN2 GIA / BGP / 普通国际）</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  可以把网络当成公路：<strong>普通国际</strong>像普通国道，便宜但晚高峰容易堵车；
                  <strong>优质 BGP</strong> 像多车道省道，大厂常用、比较均衡；
                  <strong>CN2 GIA / AS9929 / CMIN2 / 合规专线</strong> 像收费高速，晚高峰依然稳、延迟低，但单价更贵。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>92% 流量熔断（防爆账单）</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  每台 VPS 都有月流量上限（如 200GB、1TB）。系统自动盯紧用量：达到 <strong>92%</strong> 时自动隔离至维护并停止分配，
                  防止超出云商流量包被扣天价超额费。次月账单刷新后点一次「清零流量」即可恢复上线。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>智能分流 vs 全局模式（客户端）</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  <strong>智能分流（默认）</strong>：本地常用软件和网站直接走用户自己家宽带，不占用你的服务器流量；
                  <strong>全局模式</strong>：所有请求统一走加速节点。引导用户日常保持「智能分流」，既快又能帮你省 60% 以上流量费。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>换 IP 成本 &amp; WHMCS 库存轮询</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  <strong>换 IP 成本</strong>：IP 遇异常或限流时，服务商换一个新 IP 要多少钱（按小时计费的大厂通常是免费删机重开，年付小厂一般收 $2–$8/次）。<br />
                  <strong>WHMCS 轮询</strong>：很多高性价比 VPS 平时缺货，后台会自动定时检查商家页面是否出现「Order Now / Out of Stock」，有货就亮绿灯提醒你。
                </p>
              </div>
            </div>
          )}

          {sec === 'daily' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ fontSize: 14.5 }}>第一步：首次上线前（只做一次）</strong>
                <ol style={{ margin: '8px 0 0', paddingLeft: 20, color: 'var(--muted)' }}>
                  <li>准备 1 台稳定 VPS 部署控制面 + 官网 + 后台，修改 <code>deploy/.env</code> 里的所有默认密码与密钥。</li>
                  <li>进 <strong>「套餐与兑换码」</strong> 定好月卡/季卡/年卡价格、设备数和月流量；可批量生成一批测试兑换码。</li>
                  <li>进 <strong>「节点与防封」</strong> 确认 4 条默认防封规则全部处于「拦截中」。</li>
                  <li>从 <strong>「VPS 货源池」</strong> 至少开通 2 台不同云商的节点机，点「一键添为节点」填入 IP，复制装机命令执行上线。</li>
                  <li>进 <strong>「版本发布」</strong> 上传或填入各端正式安装包直链（官网每个平台只展示唯一最新包）。</li>
                </ol>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(300px, 1fr))', gap: 12 }}>
                <div className="card" style={{ background: 'var(--bg)' }}>
                  <strong style={{ color: 'var(--ok)' }}>每天花 3 分钟做什么？</strong>
                  <ul style={{ margin: '8px 0 0', paddingLeft: 18, color: 'var(--muted)' }}>
                    <li>打开 <strong>「概览」</strong>：看「在线节点/总节点」有没有掉线；看「当期净毛利」是否为正；看节点流量条有没有超过 80%（变黄/变红就准备加机）。</li>
                    <li>打开 <strong>「客服工单」</strong>：回复用户连不上或续费问题。</li>
                    <li>打开 <strong>「代理与提现」</strong>：处理待审核的提现打款单。</li>
                  </ul>
                </div>

                <div className="card" style={{ background: 'var(--bg)' }}>
                  <strong style={{ color: 'var(--accent)' }}>每周花 10 分钟做什么？</strong>
                  <ul style={{ margin: '8px 0 0', paddingLeft: 18, color: 'var(--muted)' }}>
                    <li>点右上角 <strong>「巡检节点」</strong>，把延迟持续偏高的机器标记出来。</li>
                    <li>进 <strong>「VPS 货源池」</strong> 刷一次轮询，看看有没有便宜年付补货或即将到期的服务器需要续费/替换。</li>
                    <li>检查 <strong>「用户与订阅」</strong> 是否有异常流量消耗（单人跑满整台机），必要时调整设备上限或封禁滥用账号。</li>
                  </ul>
                </div>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong>怎么卖货、发活动与招代理？</strong>
                <ul style={{ margin: '8px 0 0', paddingLeft: 18, color: 'var(--muted)' }}>
                  <li><strong>直充购买</strong>：把官网链接发给用户，新设备打开客户端自动送 3 GB 体验流量，满意后在收银台付款。</li>
                  <li><strong>发优惠码</strong>：在 <strong>「优惠券与公告」</strong> 建折扣码（系统自带 <code>WELCOME10</code> 9 折示范，不与邀请/代理返佣叠加），并可发一条公告同步到官网顶部。</li>
                  <li><strong>卡密/兑换码</strong>：在 <strong>「套餐与兑换码」</strong> 批量生成兑换码，发给渠道或老客，用户在 App 里输入即可激活。</li>
                  <li><strong>招推广代理</strong>：在 <strong>「用户与订阅」</strong> 找到推广人点「升为代理」（默认 20% 分成，可改），对方登录代理后台拿专属推广链接。</li>
                </ul>
              </div>
            </div>
          )}

          {sec === 'switch' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--warn)' }}>场景 1：某台节点突然很卡 / 掉线 / 准备维护</strong>
                <ol style={{ margin: '6px 0 0', paddingLeft: 20, color: 'var(--muted)' }}>
                  <li>进入 <strong>「节点与防封」</strong>，找到这台节点，点击操作列的 <strong>「切维护」</strong>（<strong>不要直接删除</strong>，保留配置方便恢复）。</li>
                  <li>切维护后，客户端拉取节点列表会自动隐藏它，新连接与重连会直接分配到其他健康节点。</li>
                  <li>等服务器重启/修好后，点右上角 <strong>「巡检节点」</strong> 确认延迟恢复，再点 <strong>「上线」</strong> 即可。</li>
                </ol>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>场景 2：旧节点到期或 IP 异常，怎么无缝换一台新机？</strong>
                <ol style={{ margin: '6px 0 0', paddingLeft: 20, color: 'var(--muted)' }}>
                  <li>先去 <strong>「VPS 货源池」</strong> 开一台同地区新 VPS，点该行 <strong>「一键添为节点」</strong>，填入新 IP 和名称，复制装机命令到新机执行。</li>
                  <li>回到 <strong>「节点与防封」</strong> 点「巡检节点」，确认新节点状态正常（绿标 online 且有延迟数值）。</li>
                  <li>把旧节点点 <strong>「切维护」</strong> 观察半天，确认没有问题后再点红色删除图标移除旧节点并去云商后台退订。</li>
                </ol>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--ok)' }}>场景 3：节点流量快满被自动降权 / 摘除</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  说明这台机当月已达到 95% / 100% 流量上限。<strong>如果是月中</strong>，请新加一台节点分流；
                  <strong>如果是次月云商已重置流量包</strong>，直接点该节点的 <strong>「清零流量」</strong>，系统会自动把状态恢复为 online。
                </p>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>场景 4：客户端发了新版本发现有 Bug，如何秒级回滚？</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  进入 <strong>「版本发布」</strong>，找到上一个稳定版本（状态显示为「历史归档」），点击 <strong>「设为官网最新」</strong>。
                  系统会自动把有 Bug 的版本降为历史归档，官网下载页会立刻切回旧版（已禁用缓存，刷新即生效）。
                </p>
              </div>
            </div>
          )}

          {sec === 'select' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ fontSize: 14.5 }}>挑 VPS 的 4 条黄金法则（别只看月费便宜！）</strong>
                <ol style={{ margin: '8px 0 0', paddingLeft: 20, color: 'var(--muted)' }}>
                  <li><strong>看「单 TB 成本」</strong>：同样 ¥35/月，有的只给 1TB（¥35/TB），有的给 20TB（¥1.6/TB）。货源池已经帮你自动算好单 TB 成本。</li>
                  <li><strong>看「线路类型」</strong>：在货源池用右上角下拉框按线路筛选——低延迟优先选 CN2 GIA / AS9929 / 优质 BGP，大流量备份和吞吐选 普通国际 大流量包。</li>
                  <li><strong>看「换 IP 成本」</strong>：新手优先选支持「免费删机重建 / 免费换静态 IP」的大厂按量/轻量机；年付超低价机要看清换 IP 是 $2–$8/次还是不支持。</li>
                  <li><strong>看「多云分散度」</strong>：不要把所有机器买在同一家云商。至少分散在 <strong>3 家以上</strong>，并在「概览」页随时核对多云分布。</li>
                </ol>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: 12 }}>
                <div className="card" style={{ background: 'var(--bg)' }}>
                  <span className="badge badge-ok">起步阶段（0 成本试水）</span>
                  <div style={{ marginTop: 8, color: 'var(--muted)' }}>
                    筛 <strong>「免费层 (¥0)」</strong> 与 <strong>「创业扶持 / 试用金」</strong>：
                    <br />· 控制面优先放稳定大厂免费层或 AWS Lightsail（前 3 月免费）
                    <br />· 注意 AWS 注册选 <strong>Free Plan</strong> 防超额扣费
                  </div>
                </div>
                <div className="card" style={{ background: 'var(--bg)' }}>
                  <span className="badge badge-info">日常主力（低延迟）</span>
                  <div style={{ marginTop: 8, color: 'var(--muted)' }}>
                    筛 <strong>「亚太直连 / 精品」</strong>：
                    <br />· 选香港/新加坡/日本（AWS Lightsail、阿里云/腾讯云国际、DMIT、搬瓦工）
                    <br />· 需要联机游戏的节点放进 <strong>「游戏专线」</strong> 并开启 UDP
                  </div>
                </div>
                <div className="card" style={{ background: 'var(--bg)' }}>
                  <span className="badge badge-warn">省钱大流量（拉高毛利）</span>
                  <div style={{ marginTop: 8, color: 'var(--muted)' }}>
                    筛 <strong>「年付超低价」/「大流量」</strong>：
                    <br />· RackNerd（约 ¥8/月）、CloudCone（约 ¥10/月）、Hetzner（20TB）、Contabo（32TB）
                    <br />· 负责承载高流量任务，避免消耗昂贵的亚太流量包
                  </div>
                </div>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong>安装包托管怎么最省钱？</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  前期直接点 <strong>「版本发布 → 上传文件」</strong> 存在你自己的控制面 VPS 上（$0 额外成本）；
                  如果以后下载量变大（例如每月下载超 500GB），再把安装包放进 <strong>Cloudflare R2</strong>（10GB 免费、永久免出站费）或 <strong>GitHub Releases</strong>，把直链填进「版本发布」即可，不需要改一行后端代码。详见仓库文档 <code>docs/HOSTING_AND_RELEASE_GUIDE.md</code>。
                </p>
              </div>
            </div>
          )}

          {sec === 'safety' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--danger)' }}>1. 绝不能关闭的 4 条防封规则（节点与防封）</strong>
                <ul style={{ margin: '8px 0 0', paddingLeft: 18, color: 'var(--muted)' }}>
                  <li><strong>禁止 BT/P2P</strong>：哪怕只有 1 个用户用你的节点下盗版电影，海外机房收到版权投诉（DMCA）就会直接封停整台服务器。</li>
                  <li><strong>禁止 SMTP 25 / 465 端口</strong>：防止有人利用节点群发垃圾邮件触发机房封号。</li>
                  <li><strong>禁止访问 169.254.169.254/32</strong>：防止恶意用户通过节点读取云服务器的内部元数据密钥。</li>
                </ul>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--warn)' }}>2. 账号与服务器安全铁律</strong>
                <ul style={{ margin: '8px 0 0', paddingLeft: 18, color: 'var(--muted)' }}>
                  <li>上线前必须修改 <code>deploy/.env</code> 中的 <code>JWT_SECRET</code>（≥32位）、<code>NODE_AGENT_SHARED_SECRET</code>、数据库密码与管理员默认密码（<code>Admin@123456</code> 仅限本地测试）。</li>
                  <li>管理后台域名不要裸奔公网：配合 Nginx IP 白名单、Basic Auth、SSH 隧道或 Zero Trust Access 加一层门禁。</li>
                  <li>控制单台节点并发人数，重要付费用户与免费试用用户分节点组隔离，避免互相拖慢或影响 IP 信誉。</li>
                </ul>
              </div>

              <div className="card" style={{ background: 'var(--bg)' }}>
                <strong style={{ color: 'var(--accent)' }}>3. 法律与合规边界</strong>
                <p style={{ margin: '6px 0 0', color: 'var(--muted)' }}>
                  请严格遵守运营主体所在国家/地区的法律法规、电信业务许可要求及各云厂商服务条款（ToS）。
                  本系统定位为中立的跨平台网络管理与加速底座，仅建议用于<strong>持牌合规专线、企业私有内网远程办公（SD-WAN）或合法海外市场发行</strong>；在中国大陆未经电信主管部门批准，不得面向公众提供跨境代理/翻墙服务。
                </p>
              </div>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
