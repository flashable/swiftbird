# iOS TestFlight 打包与发布指南

代码侧的 iOS 隧道工程已完成准备：
- 统一 Bundle ID：主应用 `com.hfdq.swiftbird`，隧道扩展 `com.hfdq.swiftbird.PacketTunnelExtension`，App Group `group.com.hfdq.swiftbird`（`IPHONEOS_DEPLOYMENT_TARGET = 15.0`）。
- 已配置 `Runner/Runner.entitlements`、`PacketTunnelExtension/PacketTunnelExtension.entitlements`、`PacketTunnelExtension/Info.plist`。
- `AppDelegate.swift` 已注册 `VpnChannelPlugin`（含 `getAppInfo`、`getDeviceModel`、`getVpnStatus`、`startVpn`、`stopVpn`、`openExternalUrl`、`purchaseAppleProduct`）。
- `PacketTunnelProvider.swift` 已基于 `SagerNet/sing-box v1.14.11` `experimental/libbox` 实现完整 `NEPacketTunnelProvider`、`LibboxCommandServerHandlerProtocol`、`LibboxPlatformInterfaceProtocol`（含 `NWPathMonitor` 与 `32 MiB` OOM 内存上限保护）。
- `core/libbox-bridge/scripts/build-apple.sh` 自动编译真实 `Libbox.xcframework`；`apps/client-flutter/ios/scripts/setup_extension_target.rb` 幂等挂载 `VpnChannelPlugin.swift`、`PacketTunnelExtension` Target 与 `Libbox.xcframework`。
- 工作流 [release-ios-testflight.yml](../.github/workflows/release-ios-testflight.yml) 支持 **`verify_unsigned=true`** 无凭据编译验证，以及签名 `.ipa` 构建并上传 TestFlight。

---

## 一、Apple Developer 与 App Store Connect 配置

1. 在 [Apple Developer Identifiers](https://developer.apple.com/account/resources/identifiers/list) 确认或新建：
   - **App Group**：`group.com.hfdq.swiftbird`
   - **App ID（主应用）**：`com.hfdq.swiftbird` — 开启 **Network Extensions（Packet Tunnel）** 与 **App Groups**（关联 `group.com.hfdq.swiftbird`）
   - **App ID（隧道扩展）**：`com.hfdq.swiftbird.PacketTunnelExtension` — 开启 **Network Extensions（Packet Tunnel）** 与 **App Groups**（关联 `group.com.hfdq.swiftbird`）
2. 在 App Store Connect 创建 App（Bundle ID 选 `com.hfdq.swiftbird`），在「用户与访问 → 密钥」中生成 **App Store Connect API Key（`.p8`）**，记录 `Key ID` 与 `Issuer ID`。
3. 导出 **Apple Distribution 证书（`.p12`）** 以及上述两个 Bundle ID 对应的 **App Store Provisioning Profile（`.mobileprovision`）**。
4. 将以下 Secrets 配入 GitHub 仓库 `Settings → Secrets and variables → Actions`（切勿把私钥或密码发到聊天里）：

| Secret 名称 | 说明 |
| :--- | :--- |
| `APPLE_TEAM_ID` | Apple Developer Team ID（10 位） |
| `IOS_P12_BASE64` | `.p12` 证书文件 Base64 |
| `IOS_P12_PASSWORD` | `.p12` 导出密码 |
| `IOS_PROVISION_PROFILE_BASE64` | 主应用 `.mobileprovision` Base64 |
| `IOS_PROVISION_PROFILE_NAME` | 主应用描述文件名称（Name 字段） |
| `IOS_EXT_PROVISION_PROFILE_BASE64` | `PacketTunnelExtension` `.mobileprovision` Base64 |
| `IOS_EXT_PROVISION_PROFILE_NAME` | 隧道扩展描述文件名称（Name 字段） |
| `APP_STORE_CONNECT_API_KEY_ID` | App Store Connect API Key ID |
| `APP_STORE_CONNECT_ISSUER_ID` | App Store Connect Issuer ID |
| `APP_STORE_CONNECT_API_KEY_BASE64` | `.p8` 私钥 Base64 |

> PowerShell 生成 Base64 示例（仅在本地运行）：
> `[Convert]::ToBase64String([IO.File]::ReadAllBytes("C:\path\to\file.p12")) | Set-Clipboard`

---

## 二、触发打包并上传 TestFlight

1. 在 GitHub Actions 选择 **Release iOS TestFlight (IPA)**：
   - 仅验证编译与链接：勾选 `verify_unsigned = true`。
   - 正式打包上传 TestFlight：保持 `verify_unsigned = false`、`skip_upload = false`。
2. 上传成功后，在 **App Store Connect → TestFlight** 完成出口合规声明（加密合规）与 Beta 测试信息填写，提交外部测试审核后生成公开 TestFlight 邀请链接。
3. 真机验证重点：首次连接权限弹窗、VPN 状态切换、`PacketTunnelExtension` 峰值内存低于 50 MB、公告链接点击跳转。

---

## 三、用户端 TestFlight 安装流程

1. 在 iPhone / iPad 的 App Store 下载官方 **TestFlight** 应用。
2. 打开官方公布的 TestFlight 邀请链接，点击「接受 → 安装」。
3. 启动「飞羽加速 SwiftBird」，首次点击连接时允许添加 VPN 配置（验证锁屏密码 / Face ID）。
4. 后续有新构建时，直接在 TestFlight 内点击更新即可（每个构建有效期 90 天）。
