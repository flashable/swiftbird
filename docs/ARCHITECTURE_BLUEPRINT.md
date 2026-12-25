# 五端商业化加速/VPN 系统全栈架构与开发规格蓝图

> [!NOTE]
> 本文档基于需求访谈对齐的 12 项核心决策编写，作为 `ai-vpn-system` 仓库的总体技术基线与分期实施依据。审阅定稿后按 **Phase 1 → Phase 4** 逐期编码与实测交付。

---

## 1. 核心架构决策总览

| 决策维度 | 最终定案 | 关键工程影响 |
| :--- | :--- | :--- |
| **产品形态** | 完整商业化加速/VPN 体系 | 覆盖五端客户端 + 控制面 API + 节点 Agent + 管理后台 + 代理后台 + 官网/收银台 |
| **网络内核** | `sing-box` 统一多协议内核 | 客户端与节点端同源，支持 VLESS-Reality / Hysteria2 / Trojan / WireGuard |
| **五端客户端栈** | Flutter 四端（Win/Mac/Android/iOS）+ 鸿蒙 NEXT 原生 ArkTS | 四端共享 UI 与业务逻辑，鸿蒙独立 ArkTS 规避社区引擎风险；五端共用 `libbox` 原生桥接 |
| **桌面端形态** | 类飞鸟紧凑竖屏卡片（约 380×640，深浅双色主题，托盘驻留） | 默认一键加速 + 场景选线 + 智能分流/全局切换；高级区折叠 TUN/Kill Switch/应用分流/诊断 |
| **服务端架构** | 全自研 Go（Gin/Echo + GORM + PostgreSQL + Redis）+ Go 节点 Agent | 与 `sing-box` 同语言栈，直接复用结构校验与原生库集成，单二进制部署 |
| **Web 前端矩阵** | 全套 React + TypeScript（Next.js 官网/收银台 + Vite/React 双后台） | `pnpm` Monorepo 共享类型与 API SDK |
| **账号与计费** | 游客设备免注册试用 + 邮箱绑定升级；时长 + 并发设备数 + 月度流量配额 | 需设备指纹绑定、Redis 在线并发锁与多端设备踢出机制 |
| **支付与分销** | 全链路内置支付（Apple IAP / Google Billing / 第三方 Web / 卡密）+ 返佣提现与渠道代理后台 | 需统一幂等订单账本、IAP 退款冲正与返佣冻结期风控 |
| **安全与抗失联** | 节点配置端到端加密内存直注（不落地明文）+ 短效凭证 + 多协议自动容灾 + API 多域兜底 | 彻底防订阅抓取与白嫖，弱网与极端网络自动切协议/入口 |
| **分发与上架** | 混合策略：Win/Mac 官网直装（签名/公证+自更新）、Android 官网+Play、iOS 外区 App Store、鸿蒙 AGC | 严守 Google Play API≥36 与 16KB 页对齐、iOS 50MB 内存红线、macOS 公证 |
| **本机环境现状** | Windows 宿主机已就绪 Go 1.26 / Flutter / Node / pnpm / Docker / Rust | Phase 1 可在本机直接打通控制面 + 节点 Agent + Windows 端 + Web 后台全链路实测 |

---

## 2. 系统总体架构与拓扑

```mermaid
flowchart TB
    subgraph Clients["五端客户端层"]
        Win["Windows 客户端 (Flutter + WinTUN Service)"]
        Mac["macOS 客户端 (Flutter + NetworkExtension)"]
        And["Android 客户端 (Flutter + VpnService)"]
        iOS["iOS 客户端 (Flutter + NEPacketTunnelProvider)"]
        HM["鸿蒙 NEXT 客户端 (ArkTS + VpnExtensionAbility)"]
    end

    subgraph WebMatrix["Web 产品矩阵 (React + TS)"]
        Portal["官网 / 下载站 / Web收银台 (Next.js)"]
        Admin["运营管理后台 (Vite + React)"]
        AgentWeb["渠道代理后台 (Vite + React)"]
    end

    subgraph Edge["API 接入与容灾层"]
        Failover["多域名入口 / CDN / DoH 加密清单兜底"]
    end

    subgraph ControlPlane["Go 控制面服务 (Control Plane)"]
        AuthAPI["认证与设备管理 (游客/邮箱/并发踢出)"]
        SubAPI["套餐与加密配置下发 (ECDH + 短效凭证)"]
        PayAPI["统一支付网关 (IAP/Billing/Stripe/支微/USDT/卡密)"]
        AffAPI["分销返佣引擎 (冻结/结算/提现/代理归因)"]
        NodeMgr["节点调度中心 (健康分/负载/gRPC推送)"]
    end

    subgraph Storage["数据与状态层"]
        PG[("PostgreSQL (业务/账本/节点/代理)")]
        RD[("Redis (在线设备锁/短效凭证/限流/流量聚合)")]
    end

    subgraph NodeCluster["全球节点集群"]
        NA1["节点 Agent (Go) + sing-box (Reality/Hysteria2/WS)"]
        NA2["中转/备用入口节点 (CDN-WS / 专线入口)"]
    end

    Clients --> Failover --> ControlPlane
    WebMatrix --> ControlPlane
    ControlPlane --> PG
    ControlPlane --> RD
    NodeMgr <-->|"mTLS gRPC 心跳/流量/实时踢出"| NA1
    NodeMgr <-->|"mTLS gRPC"| NA2
    Clients -.->|"加密隧道流量"| NA1
    Clients -.->|"故障自动切备"| NA2
```

---

## 3. Monorepo 仓库结构规划

统一托管于 `d:\work\ai\project\ai-vpn-system`，采用清晰的分层目录结构，支持 Go Workspace、pnpm Workspace、Flutter 与鸿蒙工程独立构建与 CI 缓存隔离：

```text
ai-vpn-system/
├── docs/                          # 架构文档、API OpenAPI 契约、上架合规清单
├── core/
│   └── libbox-bridge/             # Go sing-box 裁剪内核 + 五端编译脚本
│       ├── bridge/                # 统一 C-ABI / gomobile / 内存直注配置封装
│       └── scripts/               # build-win.ps1, build-android-16k.sh, build-apple.sh, build-ohos.sh
├── services/
│   ├── control-plane/             # Go 控制面后端（API + 调度 + 支付 + 分销 + 定时任务）
│   │   ├── cmd/server/
│   │   ├── internal/
│   │   │   ├── config/            # 配置加载与密钥隔离
│   │   │   ├── model/             # GORM 模型与迁移脚本
│   │   │   ├── api/               # Client API / Admin API / Agent API / Webhook API
│   │   │   ├── service/           # 认证、订阅、加密下发、支付、返佣、节点调度
│   │   │   ├── payment/           # 插件化支付适配器 (apple_iap, google_play, stripe, alipay, wechat, usdt, sandbox)
│   │   │   └── crypto/            # X25519 + AES-256-GCM 载荷加密与签名
│   │   └── migrations/            # SQL 版本化迁移文件
│   └── node-agent/                # Go 节点端守护进程（直驱 sing-box、上报流量、执行实时踢出与审计）
├── apps/
│   ├── client-flutter/            # Windows / macOS / Android / iOS 四端统一 Flutter 工程
│   │   ├── lib/                   # UI（类飞鸟竖屏卡片）、状态管理、智能测速、API 容灾客户端
│   │   ├── windows/               # WinTUN + Windows System Service（Named Pipe IPC，免反复 UAC）
│   │   ├── macos/                 # NetworkExtension System Extension + Sparkle 自更新
│   │   ├── android/               # VpnService + API≥36 + 16KB 页对齐配置 + Google Billing
│   │   └── ios/                   # NEPacketTunnelProvider (50MB 限制优化) + App Group + StoreKit 2
│   └── client-harmony/            # 鸿蒙 NEXT 纯血工程 (ArkTS + VpnExtensionAbility + C++ N-API)
├── web/                           # pnpm workspace
│   ├── packages/
│   │   ├── shared-types/          # 与后端对齐的 TS 类型、枚举与错误码
│   │   └── api-sdk/               # 统一请求封装、Token 刷新与签名拦截
│   ├── portal/                    # Next.js 官网、五端下载页、Web 收银台、推广落地页
│   ├── admin/                     # Vite + React 运营管理后台（用户/节点/订单/财务/提现/版本发布）
│   └── agent/                     # Vite + React 渠道代理后台（推广码/转化漏斗/佣金账本/提现）
└── deploy/
    ├── docker-compose.dev.yml     # 本地 PostgreSQL + Redis + 控制面一键联调
    ├── docker-compose.prod.yml    # 生产部署栈 + Nginx/Caddy
    ├── node-install.sh            # 节点一键安装与 mTLS 注册脚本
    └── ci/                        # GitHub Actions 五端构建与合规校验流水线
```

---

## 4. 核心数据模型设计（PostgreSQL + Redis）

### 4.1 关系型数据库核心表（PostgreSQL）

```mermaid
erDiagram
    users ||--o{ user_devices : "owns"
    users ||--o| subscriptions : "has"
    users ||--o{ orders : "places"
    users ||--o| agent_profiles : "upgrades_to"
    plans ||--o{ orders : "billed_as"
    orders ||--o{ payment_transactions : "settled_by"
    orders ||--o{ commission_ledgers : "generates"
    agent_profiles ||--o{ commission_ledgers : "earns"
    agent_profiles ||--o{ withdrawal_requests : "requests"
    node_groups ||--o{ nodes : "contains"

    users {
        bigint id PK
        string email UK "可空，游客绑定后填入"
        string guest_device_id UK "免注册设备标识"
        string password_hash
        bigint referrer_id FK "直接邀请人/代理"
        string role "user | agent | admin"
        string status "active | banned"
        timestamp created_at
    }

    user_devices {
        bigint id PK
        bigint user_id FK
        string device_uid UK
        string platform "windows | macos | android | ios | harmony"
        string device_name
        string public_key "客户端 X25519 公钥"
        timestamp last_active_at
        boolean revoked
    }

    subscriptions {
        bigint id PK
        bigint user_id UK
        bigint plan_id FK
        int max_devices "同时在线设备上限"
        bigint traffic_quota_bytes "周期流量配额"
        bigint traffic_used_bytes "已用流量"
        timestamp expire_at
        timestamp traffic_reset_at
        string status "trial | active | expired | suspended"
    }

    plans {
        bigint id PK
        string code UK
        string name
        int duration_days
        int max_devices
        bigint monthly_traffic_bytes
        int price_cents
        string currency
        string apple_product_id
        string google_sku_id
        boolean enabled
    }

    orders {
        bigint id PK
        string order_no UK
        bigint user_id FK
        bigint plan_id FK
        bigint coupon_id FK
        string channel "apple_iap | google_play | stripe | alipay | wechat | usdt | redeem | sandbox"
        int amount_cents
        int discount_cents
        string status "pending | paid | provisioned | refunded | disputed"
        timestamp paid_at
    }

    commission_ledgers {
        bigint id PK
        bigint beneficiary_id FK
        bigint source_user_id FK
        bigint order_id FK
        int level "1=直推, 2=二级代理"
        int rate_bps "万分比佣金率"
        int amount_cents
        string status "frozen | available | withdrawn | clawed_back"
        timestamp unfreeze_at "T+N 防退款冻结截止"
    }

    nodes {
        bigint id PK
        bigint group_id FK
        string name
        string country_code
        string scene_tags "ai,streaming,general"
        string host
        jsonb protocol_endpoints "Reality / Hysteria2 / CDN-WS 端点配置"
        float traffic_multiplier "倍率如 1.0 / 0.5"
        int health_score "0-100 动态健康分"
        string status "online | degraded | offline | maintenance"
    }
```

### 4.2 补充核心表与 Redis 热数据
- **补充业务表**：
  - `redemption_codes`（批次号、卡密哈希、对应套餐、过期时间、核销人）
  - `coupons`（满减/折扣、适用套餐、单人限用与总发放上限）
  - `withdrawal_requests`（提现金额、收款通道与账号快照、审核人、打款凭证与状态机）
  - `announcements` / `tickets` / `audit_rules`（公告弹窗、客服工单、节点出站审计屏蔽规则）
  - `app_releases`（平台、版本号、`version_code`、强制升级标志、安装包 URL、SHA-256 校验和与签名）
- **Redis 实时键设计**：
  - `online:user:{uid}`（Hash：`device_uid -> {node_id, session_id, ip, last_seen}`，用于并发设备数强制校验与列表展示）
  - `ticket:ephemeral:{jti}`（String，TTL 15 分钟，节点端快速校验短效接入令牌有效性）
  - `traffic:delta:{uid}`（Hash/Stream，接收 Node Agent 每 10~30 秒批量上报的增量上下行字节数，异步汇总落库 PostgreSQL，降低 DB 写压力）
  - `node:health:{node_id}`（实时 CPU/带宽/在线人数/丢包率，供智能选线加权排序）

---

## 5. 安全下发、节点风控与抗失联协议

```mermaid
sequenceDiagram
    participant App as 五端客户端 (含 libbox)
    participant Edge as API 容灾网关 (主/备域)
    participant CP as Go 控制面
    participant RD as Redis 状态层
    participant NA as 节点 Agent (sing-box)

    App->>Edge: 1. 启动探活 (主域 -> 备域 -> DoH/远端签名清单)
    App->>CP: 2. 请求连接 (JWT + device_uid + 临时 X25519 公钥)
    CP->>RD: 3. 校验订阅有效 + 并发设备数 <= max_devices
    alt 超出设备上限
        CP-->>App: 返回 409 + 在线设备列表 (支持用户一键踢出旧设备)
    else 校验通过
        CP->>RD: 写入短效接入凭证 (TTL 15min) 并占位在线会话
        CP-->>App: 4. 返回 ECDH+AES-256-GCM 加密的节点配置与签名
        App->>App: 5. 内存中验签解密 -> 直接注入 libbox 实例 (零明文落盘)
        App->>NA: 6. 建立主协议隧道 (Priority1: Reality -> Priority2: Hysteria2 -> Priority3: CDN-WS)
        NA->>CP: 7. mTLS gRPC 周期上报流量与活跃凭证
        CP-->>NA: 8. 实时下发黑名单/踢出指令与审计规则热更新
    end
```

### 关键安全设计细节
1. **杜绝明文订阅泄漏**：全系统不提供静态 Clash/V2Ray 明文订阅 URL；节点连接信息仅以密文形式在建立连接前按需下发，内存直接构造 `libbox` 配置并启动，进程退出即销毁。
2. **短效动态凭证轮换**：下发给 `sing-box` 的用户 UUID/密码均为控制面签发的短效动态凭证，客户端连接保持期间由后台静默续期，账号过期、流量耗尽或被主动踢出时，控制面通过 gRPC 推送指令给节点 Agent 在秒级切断对应连接。
3. **三层协议自动容灾**：每个逻辑节点可绑定多套协议端点（优先 **VLESS + Vision + Reality** 低开销抗探测；弱网/高丢包自动切换 **Hysteria2**；极端环境降级至 **CDN WebSocket + TLS**），客户端内置健康探针，连续 2 次握手失败自动无感切换备选协议或同地区备选节点。
4. **API 抗失联保活**：客户端内置 2~3 个主备 API 域名，支持从签名保护的公共静态源（如对象存储/边缘 Worker）拉取加密的最新可用入口列表，并通过 Ed25519 验签防篡改。

---

## 6. 五端客户端架构与原生 VPN 桥接规格

### 6.1 五端技术实现矩阵

| 平台 | UI 与宿主层 | 系统 VPN / 代理接口 | `sing-box` 集成方式 | 关键红线与自更新/分发 |
| :--- | :--- | :--- | :--- | :--- |
| **Windows** | Flutter Desktop（380×640 竖屏卡片 + 托盘） | **独立 Windows Service (SYSTEM 权限)** + WinTUN 虚拟网卡；另支持系统代理模式 | Go 编译 `libbox.dll` 或独立托管核心进程，UI 通过 **Named Pipe** 通信（日常开关免 UAC 弹窗） | 官网直装（NSIS/Inno Setup + EV/OV 代码签名）+ 内置增量热更新 |
| **macOS** | Flutter Desktop（380×640 竖屏卡片 + 菜单栏） | `NEPacketTunnelProvider`（**System Extension**）+ 系统代理可选 | `libbox.xcframework` 静态链入 System Extension，主 App 通过 XPC/App Group 通信 | 官网 DMG 分发（Developer ID 签名 + **Apple Notarization 公证**）+ Sparkle 自动更新 |
| **Android** | Flutter Mobile | `android.net.VpnService` + `tunFd` 传递 | `gomobile` / NDK 编译 `libbox.aar`（`arm64-v8a` / `armeabi-v7a` / `x86_64`） | 官网 APK + Google Play 双渠道；**强制满足 API ≥ 36 与 16KB 页对齐** |
| **iOS** | Flutter Mobile | `NEPacketTunnelProvider`（Network Extension） | `libbox.xcframework`（Go build tags 裁剪 + `GOMEMLIMIT=30MiB`）+ App Group IPC | 海外 App Store 上架；**严格控制扩展进程内存 < 50MB**；接入 StoreKit 2 |
| **鸿蒙 NEXT** | **纯血 ArkTS**（API 12+/14+） | `@kit.NetworkKit` `VpnExtensionAbility` 获取 `tunFd` | OHOS NDK (`clang` + `musl`) 编译 `libbox.so` + C++ **N-API** 桥接层 | 华为应用市场（AGC）上架；**需提前向华为申请受限 VPN 权限资质** |

### 6.2 平台硬性合规与工程防坑清单
1. **Google Play 强制红线（每次构建必跑自动化校验）**：
   - `compileSdkVersion` 与 `targetSdkVersion` 固定 `≥ 36`。
   - 包内所有 64 位原生库（含 `libbox.so`、Flutter `libflutter.so` 及第三方 `.so`）必须满足 ELF `PT_LOAD p_align >= 0x4000`（16 KB），编译 Go/CGO 时显式附加链接参数 `-Wl,-z,max-page-size=16384`。
   - `AndroidManifest.xml` 强制 `android:extractNativeLibs="false"`，APK 经 `zipalign -P 16 -f 4` 对齐；`.aab` 通过官方 `bundletool` 启用 `PAGE_ALIGNMENT_16K` 并在交付前执行 `bundletool validate` 与 `zipalign -c -P 16 4` 校验。
2. **iOS 50MB 内存红线专项优化**：
   - 编译 `libbox` 时剔除服务端与冷门协议模块（仅保留客户端所需的 VLESS/Reality、Hysteria2、Trojan、WireGuard、DNS、TUN、Rule-Set）。
   - 分流规则禁止加载完整明文 `geoip.db`/`geosite.db`，统一在控制面预编译为精简二进制 `.srs` 规则集下发。
   - 在 `NEPacketTunnelProvider` 启动前注入 `debug.SetGCPercent(20)` 与 `debug.SetMemoryLimit(30 << 20)`，真机高并发压测确认峰值常驻内存 < 35MB。
3. **类飞鸟桌面端 UX 设计规范**：
   - **主卡片（380×640）**：顶部品牌标识 + 账号/会员状态胶囊；中部大尺寸状态连接圆环（未连接/测速选线中/已加速 + 实时上传下载速率与已连时长）；下方一行「当前线路卡片」（默认「智能最优」，点击滑出按国家与场景分组：AI 专线 / 流媒体 / 通用低延迟）；底部「智能分流 / 全局模式」双态切换与续费入口。
   - **折叠高级抽屉**：默认收起，内含代理模式（TUN 虚拟网卡 / 系统代理）、开机自启、断网防泄漏（Kill Switch）、按应用/进程分流白名单、在线设备管理与一键踢出、一键连接诊断报告。

---

## 7. 支付结算、分销返佣与代理闭环设计

### 7.1 统一支付网关架构（防丢单、防重放、防退款套利）
- **后端插件化适配器 `PaymentProvider` 接口**：统一定义 `CreateOrder`、`VerifyCallback`、`QueryOrder`、`HandleRefund` 四个方法。
  - **Apple IAP**：客户端使用 StoreKit 2 购买并提交 `transactionId` / JWS，服务端调用 App Store Server API v2 核验，同时监听 **App Store Server Notifications v2** 处理自动续订、过期与退款。
  - **Google Play Billing**：客户端通过 BillingClient 完成购买，服务端使用 Google Play Developer API (`subscriptionsv2.get`) 核验并消费 RTDN Pub/Sub 推送。
  - **Web 第三方支付**：Stripe / 支付宝 / 微信支付 / USDT-TRC20 统一走独立 Web 收银台或收银台跳转；全部 Webhook 强制验签 + 基于 `order_no` 的数据库行锁/唯一约束实现幂等发权益。
  - **卡密与沙箱通道**：首期即完整可用，支持管理后台批量生成/导出卡密及开发测试沙箱一键模拟支付、退款全流程。

### 7.2 分销返佣与渠道代理风控机制
1. **归因链路**：支持推广链接（Web Cookie/URL 参数）、邀请码注册绑定、渠道专属安装包（编译期/安装参数注入 `channel_code`）。
2. **返佣冻结与冲正**：任意订单支付成功后，自动按代理等级与层级（一级/二级）生成 `commission_ledgers` 流水，初始状态为 `frozen`（默认冻结 7~15 天，覆盖苹果/谷歌常见退款窗口）；若期间触发退款/拒付回调，自动收回对应用户订阅时长并将关联佣金标记为 `clawed_back`；冻结期满无异常则由定时任务转为 `available`。
3. **提现审批流**：代理在「渠道代理后台」查看每日新增注册、付费转化率、冻结中/可提现余额，提交提现申请；财务在「管理后台」核对流水并执行审批打款。

---

## 8. 分阶段落地路线图（Phase 1 → Phase 4）

> [!IMPORTANT]
> 遵循“先跑通单端垂直闭环，再横向扩展商业全量与全平台原生”的节奏，每个阶段结束均执行真实编译、接口联调与端到端实测验收。

```mermaid
flowchart LR
    P1["Phase 1: 核心闭环 MVP\n(控制面 + 节点Agent + Win端 + 管理后台基础)"]
    P2["Phase 2: 商业化全链路\n(全渠道支付 + 分销返佣 + 代理后台 + Next.js官网)"]
    P3["Phase 3: 移动与Mac端\n(Android API36/16KB + macOS公证 + iOS 50MB)"]
    P4["Phase 4: 鸿蒙NEXT与生产加固\n(ArkTS/N-API + API容灾 + 全链路压测与CI)"]

    P1 --> P2 --> P3 --> P4
```

### Phase 1：垂直核心闭环 MVP（本机 Windows 可直接全链路联调实测）
- **基础设施**：初始化 Monorepo、`deploy/docker-compose.dev.yml`（PostgreSQL 16 + Redis 7）、SQL 迁移与基础种子数据。
- **Go 控制面**：游客设备登录 + 邮箱注册绑定、套餐查询、卡密核销与沙箱支付、节点管理、**ECDH 动态加密配置下发**、Redis 并发设备数限制与踢出接口。
- **Go 节点 Agent**：集成 `sing-box` 启动多协议入站（Reality / Hysteria2）、mTLS 心跳、用户动态热加载、流量上报与实时踢出。
- **核心桥接 + Windows 客户端**：编译 Windows `libbox` 核心 + Windows Service（Named Pipe IPC）+ Flutter 380×640 类飞鸟竖屏 UI（一键加速、智能选线、智能分流/全局切换、设备管理与高级抽屉）。
- **管理后台 MVP**：React + Vite 后台登录、用户与订阅管理、节点上下线配置、套餐与卡密批量生成、实时在线设备监控。
- **Phase 1 实测验收**：本地 Docker 启动控制面与节点，Windows 客户端免注册试用 → 沙箱/卡密开通会员 → 加密下发连接真实 `sing-box` 节点 → 测速/分流切换/多端超限踢出全链路打通。

### Phase 2：商业化全链路（全支付网关 + 分销代理 + Web 产品矩阵）
- 实现统一支付网关与完整适配层（Apple IAP v2 验签与通知、Google Play RTDN、Stripe、支付宝、微信、USDT 接口与沙箱模拟测试集）。
- 实现分销返佣引擎（归因、T+N 冻结定时解冻、退款冲正、提现审批）。
- 落地 `web/agent`（渠道代理后台）与 `web/portal`（Next.js 官网、五端下载页、Web 收银台、推广落地页）。
- 补齐运营模块：公告弹窗、优惠券、邀请送时长、工单系统、五端版本发布管理。

### Phase 3：Android / macOS / iOS 三端原生打通
- **Android 端**：集成 `VpnService` + `libbox.aar`（严格执行 API ≥ 36、16KB 页对齐与 `bundletool` 校验）+ Google Play Billing。
- **macOS 端**：完善 `NetworkExtension` System Extension、菜单栏图标、Sparkle 自更新配置与 Apple 公证脚本（通过 GitHub Actions macOS Runner 或本地 Mac 构建验证）。
- **iOS 端**：完成 `NEPacketTunnelProvider`（含内存裁剪与 `GOMEMLIMIT` 压测脚本）、App Group 状态同步与 StoreKit 2 购买恢复流程。

### Phase 4：鸿蒙 NEXT + 抗失联加固 + 生产发布体系
- **鸿蒙 NEXT 端**：独立 ArkTS 工程（完全对齐类飞鸟视觉规范）+ `VpnExtensionAbility` + OHOS NDK `libbox.so` C++ N-API 桥接层。
- **安全与容灾加固**：API 多域名容灾清单（Ed25519 验签）、三层协议自动降级切换压测、日志脱敏与防抓包加固、节点一键安装部署脚本与 Prometheus/Grafana 监控看板。

---

## 9. 编码启动前需最后确认的 3 个轻决策（可选）

> [!TIP]
> 以下 3 项如暂未确定，Phase 1 将先使用可集中配置的默认值，随时可一键替换，不阻塞开工。

1. **产品品牌名称与视觉主色**：默认可先用可配置占位名（如 **SwiftBird / 飞羽加速**）与「深空黑/极简白 + 电光青蓝」主题色，你是否有已定好的品牌名与主色调？
2. **Phase 1 联调节点环境**：Phase 1 联调时，我们既可以用本机 Docker 容器模拟 `sing-box` 节点完成 100% 本地真实隧道闭环测试，也可对接你已有的测试 Linux VPS。默认先用本地 Docker 真实节点容器确保零门槛一键复现。
3. **三方商户与商店账号进度**：Apple Developer（含 NetworkExtension 权限）、Google Play Console、华为 AGC（含受限 VPN 权限）及支付商户号均属于外部人工凭据，建议与 Phase 1/2 开发并行提前提交审核（尤其是华为 AGC VPN 资质与苹果外区开发者账号）。
