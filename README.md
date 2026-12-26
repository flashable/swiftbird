<div align="center">

<img src="design/brand/logo-a-fold-wing.svg" alt="SwiftBird 飞羽加速" width="76" />

# SwiftBird（飞羽加速）

**基于 `sing-box` 统一多协议内核的全栈商业化网络加速 / VPN 系统**

覆盖 **Windows / macOS / Android / iOS / HarmonyOS NEXT** 客户端、Go 控制面、Go 节点守护 Agent、Next.js 官网与下载中心、React 运营管理后台与渠道代理后台。

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Release](https://img.shields.io/badge/Release-v1.0.3-00B8D9.svg)](https://github.com/flashable/swiftbird/releases/tag/v1.0.3)
[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8.svg)](https://go.dev/)
[![Flutter](https://img.shields.io/badge/Flutter-3.x-02569B.svg)](https://flutter.dev/)
[![Web](https://img.shields.io/badge/Web-React%20%2B%20Next.js%2015-111827.svg)](web/)

[下载 v1.0.3](https://github.com/flashable/swiftbird/releases/tag/v1.0.3) · [架构蓝图](docs/ARCHITECTURE_BLUEPRINT.md) · [运营手册](docs/ADMIN_OPS_MANUAL.md) · [托管与分发指南](docs/HOSTING_AND_RELEASE_GUIDE.md)

</div>

> **合规与使用边界声明**：本项目仅面向**持牌合规专线、企业私有内网远程组网（SD-WAN）或合法海外市场发行**等合规工程场景。部署与运营前，请确保遵守所在国家/地区法律法规、电信业务资质要求及各云厂商服务条款（ToS）。

---

## 界面预览

### 官网与多端下载中心（`web/portal`）
![SwiftBird 官网与下载中心](docs/screenshots/portal-home.png)

### 运营管理后台 — 概览看板（`web/admin`）
![SwiftBird 运营管理后台概览](docs/screenshots/admin-dashboard.png)

### 运营管理后台 — 节点集群与防封 / VPS 货源池
| 节点与防封 | VPS 货源池 |
| :---: | :---: |
| ![节点与防封](docs/screenshots/admin-nodes.png) | ![VPS 货源池](docs/screenshots/admin-vps-pool.png) |

### 渠道代理后台与管理登录
| 渠道代理后台（`web/agent`） | 管理后台登录（支持邮箱验证码找回） |
| :---: | :---: |
| ![渠道代理后台](docs/screenshots/agent-portal.png) | ![管理后台登录](docs/screenshots/admin-login.png) |

*(以上管理与代理后台截图均使用本地种子演示数据生成，不含真实生产环境信息。)*

---

## 核心特性

### 1. 统一内核与安全下发
- **`sing-box` 统一多协议内核**：客户端与节点端同源，支持 VLESS-Reality、Hysteria2、VLESS-WS-CDN 多协议容灾。
- **零明文配置落盘**：节点配置经 `Ed25519` 签名 + `X25519` ECDH + `AES-256-GCM` 端到端加密后内存直注内核，进程退出即销毁，不提供易泄露的静态明文订阅 URL。
- **短效凭证与实时踢出**：连接令牌短效轮换，超设备并发上限、流量耗尽或账号重置密码时秒级切断旧会话。

### 2. 跨端客户端体验（v1.0.3）
- **Flutter 四端共用 UI**：Windows / macOS / Android / iOS 统一紧凑卡片风格，支持深浅主题切换、一键连接、智能分流 / 全局模式切换、断网防泄漏与系统托盘/菜单栏驻留。
- **实时网速显示**：PC 端（Windows / macOS 内置 `swiftbird-core` `/stats` 读取 `sing-box` 实时流量）与 Android 端主界面及节点列表均每秒动态刷新 `↓ / ↑` 速率。
- **节点状态刷新与直连测速**：节点列表提供「刷新状态」按钮与下拉刷新，并发执行客户端直连 TCP 握手测速（超时 `1500ms`），直观呈现 `在线 / 预警 / 超时` 状态与延迟色标，并缓存上次刷新时间与结果。
- **桌面免反复 UAC 守护核心**：`swiftbird-core` 通过本机回环 IPC 托管 `sing-box`，日常连接与断开免弹窗；支持系统代理与可选 TUN 虚拟网卡模式。

### 3. 完整商业化与运维闭环
- **账号与计费**：游客设备免注册试用 + 邮箱绑定/找回密码（SMTP 验证码），支持时长、并发设备上限、月度流量配额与兑换码卡密。
- **支付与分销**：插件化支付网关（Apple IAP / Google Play Billing / Stripe / 支付宝 / 微信 / USDT / 卡密 / 沙箱），配套二级代理归因、T+N 返佣冻结、退款冲正与提现审批。
- **节点与风控**：内置默认 4 条防封审计规则（禁 BT/P2P、禁 SMTP 25/465、禁云元数据网段），支持月度流量阈值自动熔断（`auto_throttle_pct`）防止云商超额账单。
- **AI 运维中心与 VPS 货源池**：自动巡检节点可达性与流量水位、监控多云 VPS 库存与单 TB 成本，支持一键生成节点装机命令或发起一次性 SSH 装机任务（凭据不落库）。
- **版本发布与回滚**：管理后台支持多平台安装包发布、SHA256 校验展示与历史归档一键回滚，兼容自建 `/downloads/`、Cloudflare R2 与 GitHub Releases。

---

## 系统架构

```mermaid
flowchart TB
    subgraph Clients["客户端层"]
        Win["Windows (Flutter + swiftbird-core)"]
        Mac["macOS (Flutter + swiftbird-core)"]
        And["Android (Flutter + VpnService)"]
        iOS["iOS (Flutter + NEPacketTunnelProvider)"]
        HM["HarmonyOS NEXT (ArkTS 工程骨架)"]
    end

    subgraph WebMatrix["Web 产品矩阵 (pnpm Monorepo)"]
        Portal["官网 / 下载中心 / 收银台 (Next.js 15)"]
        Admin["运营管理后台 (Vite + React)"]
        Agent["渠道代理后台 (Vite + React)"]
    end

    subgraph ControlPlane["Go 控制面 (services/control-plane)"]
        API["认证 / 订阅 / 加密下发 / 支付 / 分销 / AI 运维 / 发布"]
    end

    subgraph Storage["数据与状态层"]
        DB[("PostgreSQL 16 / SQLite")]
        RD[("Redis 7 / 内存状态")]
    end

    subgraph Edge["节点集群 (services/node-agent)"]
        NA["节点 Agent + sing-box (Reality / Hysteria2 / WS-CDN)"]
    end

    Clients --> API
    WebMatrix --> API
    API --> DB
    API --> RD
    API <-->|"心跳 / 凭证同步 / 流量上报 / 审计规则"| NA
    Clients -.->|"加密加速隧道"| NA
```

---

## 多平台下载（v1.0.3）

统一发布在 [GitHub Release v1.0.3](https://github.com/flashable/swiftbird/releases/tag/v1.0.3)（含 `.sha256` 校验文件）：

| 平台 / 架构 | 安装包 | 说明 |
| :--- | :--- | :--- |
| **Windows x64** | `SwiftBird-1.0.3-Windows-x64-Setup.exe` | Windows 10/11（64 位），内置 `swiftbird-core` 与 `sing-box` |
| **Android arm64-v8a** | `SwiftBird-1.0.3-arm64.apk` | 官网直装 APK（含实时网速与节点测速） |
| **macOS Apple Silicon** | `SwiftBird-1.0.3-macOS-arm64.dmg` | M 系列芯片瘦身版（首次打开若遇拦截请右键「打开」） |
| **macOS Intel** | `SwiftBird-1.0.3-macOS-x64.dmg` | Intel x86_64 芯片瘦身版 |

> **平台状态说明**：
> - **iOS**：Flutter 端支持节点列表「刷新状态」与 TCP 测速；实时吞吐速率需在原生 `NEPacketTunnelProvider` 补齐 `getVpnStats` 通道。
> - **HarmonyOS NEXT**：`apps/client-harmony` 当前为 Phase 4 工程骨架，需搭配 DevEco Studio / OHOS NDK、华为签名证书与受限 VPN 权限进一步完善后打包 `.hap`。旧版兼容 APK 的 HarmonyOS 3/4 可直接安装 Android APK。

---

## 仓库目录结构

```text
ai-vpn-system/
├── apps/
│   ├── client-flutter/        # Windows / macOS / Android / iOS 四端统一 Flutter 工程
│   └── client-harmony/        # HarmonyOS NEXT 原生 ArkTS + C++ N-API 工程骨架
├── core/
│   └── libbox-bridge/         # 桌面守护核心 swiftbird-core（IPC / 内存解密 / /stats）与跨端构建脚本
├── services/
│   ├── control-plane/         # Go 控制面服务（API / 调度 / 支付 / 分销 / 邮件 / AI 运维 / 发布）
│   └── node-agent/            # Go 节点端守护进程（驱动 sing-box、上报流量、踢出会话与审计）
├── web/                       # pnpm workspace
│   ├── packages/
│   │   ├── shared-types/      # 前后端共享 TypeScript 类型
│   │   └── api-sdk/           # 统一 API 客户端封装
│   ├── admin/                 # 运营管理后台（Vite + React）
│   ├── agent/                 # 渠道代理后台（Vite + React）
│   └── portal/                # 官网、下载中心与收银台（Next.js 15）
├── deploy/                    # Docker Compose、Nginx、Prometheus、node-install.sh 与 Inno Setup 脚本
├── design/brand/              # 品牌 Logo SVG 资产
├── docs/                      # 架构蓝图、运维手册、托管指南与界面截图
├── scripts/                   # 全栈 E2E 自测、Cloudflare 发布与 Android 16KB 审计脚本
└── .github/workflows/         # 全栈 CI 矩阵与 macOS 双架构 DMG 自动构建工作流
```

---

## 快速开始

### 1. 本地零 Docker 开发运行

**启动控制面（默认监听 `:8088`，自动初始化 SQLite 与演示数据）：**
```bash
cd services/control-plane
go run ./cmd/server
```

本地开发默认种子账号（**生产环境务必通过 `.env` 替换并立即修改密码**）：
- 管理员：`admin@swiftbird.local` / `Admin@123456`（可在后台侧栏修改为真实邮箱并启用找回密码）
- 渠道代理：`agent@swiftbird.local` / `Agent@123456`（渠道码 `AGENT001`）
- 示例优惠码：`WELCOME10`（9 折）；示例卡密：`SB-DEMO-PRO30-0001`

**启动 Web 三端：**
```bash
cd web
pnpm install
pnpm dev:admin    # 运营管理后台 :5173
pnpm dev:agent    # 渠道代理后台 :5174
pnpm dev:portal   # 官网与下载中心 :3000
```

**启动桌面守护核心与 Flutter 客户端：**
```bash
# Windows / macOS 本地守护核心（:17899）
cd core/libbox-bridge
go run ./cmd/swiftbird-core

# Flutter 客户端
cd apps/client-flutter
flutter run -d windows
```

### 2. 生产部署

1. 复制 [deploy/.env.example](deploy/.env.example) 为 `deploy/.env`，替换全部默认密码、`JWT_SECRET` 与 `NODE_AGENT_SHARED_SECRET`。
2. 启动生产栈（PostgreSQL + Redis + 控制面）：
   ```bash
   cd deploy
   docker compose -f docker-compose.prod.yml up -d --build
   ```
3. 边缘节点安装（需在目标 VPS 放置编译好的 `swiftbird-node-agent` 与 `sing-box`）：
   ```bash
   CONTROL_PLANE_URL="https://api.your-domain.com" \
   NODE_UID="node-us-01" \
   NODE_AGENT_SHARED_SECRET="<从管理后台装机命令复制>" \
   REALITY_PRIVATE_KEY="$(sing-box generate reality-keypair | awk '/PrivateKey/{print $2}')" \
   bash deploy/node-install.sh
   ```
   完整托管、R2 / GitHub Releases 分发及后台安全门禁配置见 [docs/HOSTING_AND_RELEASE_GUIDE.md](docs/HOSTING_AND_RELEASE_GUIDE.md)。

### 3. 全栈测试与构建

```powershell
# 一键全栈自测（Windows）
powershell -ExecutionPolicy Bypass -File scripts\e2e-full-product.ps1

# Go 控制面单元测试
cd services/control-plane && go test ./...

# Web 三端构建
cd web && pnpm build:all

# Windows 桌面守护核心与 Flutter 检查
cd core/libbox-bridge && powershell -File scripts\build-win.ps1
cd apps/client-flutter && flutter analyze
```

### 4. CI/CD 工作流
- [`.github/workflows/ci-full-matrix.yml`](.github/workflows/ci-full-matrix.yml)：推送 `main` 或发起 PR 时自动跑 Go 测试、Web 三端构建、Flutter 分析与 Windows 桌面构建检查。
- [`.github/workflows/release-macos-dmg.yml`](.github/workflows/release-macos-dmg.yml)：推送 `v*.*.*` 标签（或手动触发）自动构建 Apple Silicon (`arm64`) 与 Intel (`x64`) 瘦身 DMG 并上传至对应 GitHub Release。

---

## 文档索引

- [架构规格蓝图](docs/ARCHITECTURE_BLUEPRINT.md) — 五端架构、数据库模型、加密下发协议与分期路线图
- [运营新手手册](docs/ADMIN_OPS_MANUAL.md) — 线路选择、流量熔断、日常巡检与应急切换流程
- [高性价比托管与分发指南](docs/HOSTING_AND_RELEASE_GUIDE.md) — 控制面托管、安装包零出站费分发（R2 / GitHub Releases）与后台门禁

---

## 安全提醒

- 严禁将 `.env`、数据库文件、私钥、商户密钥或生产服务器真实凭据提交至代码仓库。
- 生产环境务必启用管理后台访问门禁（IP 白名单 / Basic Auth / SSH 隧道 / Zero Trust），并及时替换默认管理员邮箱与密码。

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
