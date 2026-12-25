# SwiftBird (飞羽加速) — 五端商业化加速 / VPN 全栈系统

基于 `sing-box` 统一多协议内核的全栈商业化网络加速系统，完整覆盖 **Windows / macOS / Android / iOS / HarmonyOS NEXT** 五端客户端、Go 控制面、Go 节点 Agent、六大商业支付网关、分级返佣代理引擎、React 运营后台、渠道代理后台及 Next.js 官网收银台。

## 仓库目录结构

```text
ai-vpn-system/
├── docs/                          # 架构规格蓝图 (ARCHITECTURE_BLUEPRINT.md)
├── core/libbox-bridge/            # sing-box 内存直注核心桥接 & 五端原生构建脚本
├── services/
│   ├── control-plane/             # Go 1.26 控制面 API（认证/订阅/加密下发/六大支付/返佣提现/工单/监控）
│   └── node-agent/                # Go 1.26 节点守护 Agent（直驱 sing-box、心跳/流量/实时踢出/审计）
├── apps/
│   ├── client-flutter/            # Windows / macOS / Android / iOS 四端统一 Flutter 客户端与原生 VPN 扩展
│   └── client-harmony/            # 鸿蒙 NEXT 纯血 ArkTS + VpnExtensionAbility + C++ N-API 客户端
├── web/                           # pnpm workspace
│   ├── packages/                  # @swiftbird/shared-types & @swiftbird/api-sdk
│   ├── admin/                     # Vite + React 运营管理后台 (:5173)
│   ├── agent/                     # Vite + React 渠道代理与返佣后台 (:5174)
│   └── portal/                    # Next.js 15 官网 / 五端下载中心 / 独立 Web 收银台 (:3000)
├── deploy/                        # Docker Compose / Nginx / Prometheus / 节点一键安装脚本
├── scripts/                       # 全栈 E2E 自测 & Google Play 16KB 页对齐合规审计脚本
└── .github/workflows/             # 五端全栈 CI/CD 矩阵流水线
```

## 快速启动与全栈自测

### 1. 一键运行全栈端到端自测（Go + Web 三端实测 + Flutter + Google Play 16KB 审计）
```powershell
powershell -ExecutionPolicy Bypass -File scripts\e2e-full-product.ps1
```

### 2. 开发模式本地运行
- **控制面 API (`:8080`)**：`cd services/control-plane; go run ./cmd/server`
  - 种子管理员：`admin@swiftbird.local` / `Admin@123456`
  - 种子渠道代理：`agent@swiftbird.local` / `Agent@123456`（渠道码 `AGENT001`）
  - 种子优惠券：`WELCOME20`（8 折）；种子卡密：`SB-DEMO-PRO30-0001`
- **节点 Agent**：`cd services/node-agent; go run ./cmd/agent`
- **Windows 本地守护核心 (`:17899`)**：`cd core/libbox-bridge; go run ./cmd/swiftbird-core`
- **Web 三端**：`cd web; pnpm dev:admin`（`:5173`）/ `pnpm dev:agent`（`:5174`）/ `pnpm dev:portal`（`:3000`）
- **Flutter 客户端**：`cd apps/client-flutter; flutter run -d windows`（需安装 Visual Studio C++ 桌面开发工具链）
- **鸿蒙 NEXT 客户端**：使用 DevEco Studio 打开 `apps/client-harmony`

## 架构规格文档
详见 [docs/ARCHITECTURE_BLUEPRINT.md](docs/ARCHITECTURE_BLUEPRINT.md)。
