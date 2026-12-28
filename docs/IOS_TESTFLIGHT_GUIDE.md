# iOS TestFlight 打包与发布准备指南

当前仓库已包含 iOS Flutter 工程框架、`VpnChannelPlugin.swift`（含 `openExternalUrl` 与 StoreKit 2 接口）和 `PacketTunnelExtension` 源码，并新增了手动触发工作流 [release-ios-testflight.yml](../.github/workflows/release-ios-testflight.yml)。

> [!IMPORTANT]
> **当前阻塞项（发布 TestFlight 前必须完成）**
> 1. `apps/client-flutter/ios/PacketTunnelExtension/PacketTunnelProvider.swift` 中的 `Libbox.xcframework` 调用仍为占位注释，须先编译并链接真实的 `Libbox.xcframework`（受限于 iOS `NetworkExtension` 50 MB 内存上限，建议 `GOMEMLIMIT=30MiB`、`GOGC=20`），否则打包上传后的 App 无法真实转发流量。
> 2. 发布 TestFlight 必须拥有 **Apple Developer Program 正式账号（\$99/年）** 及对应签名证书与描述文件。

---

## 一、Apple Developer 与 App Store Connect 配置

1. 在 [Apple Developer Certificates, Identifiers & Profiles](https://developer.apple.com/account/resources) 注册两个 Bundle ID，并均开启 **Network Extensions（Packet Tunnel）** 能力：
   - 主应用：`com.hfdq.swiftbird`
   - 隧道扩展：`com.hfdq.swiftbird.PacketTunnelExtension`
2. 在 App Store Connect 创建 App（选择 `com.hfdq.swiftbird`），在「用户与访问 → 密钥」中生成 **App Store Connect API Key（.p8）**，记录 `Key ID`、`Issuer ID`。
3. 导出 **Apple Distribution 证书（`.p12`）** 以及上述两个 Bundle ID 对应的 **App Store Provisioning Profile（`.mobileprovision`）**。
4. 将以下 Secrets 配入 GitHub 仓库 `Settings → Secrets and variables → Actions`：

| Secret 名称 | 说明 |
| :--- | :--- |
| `APPLE_TEAM_ID` | Apple Developer Team ID（10 位） |
| `IOS_P12_BASE64` | `.p12` 证书文件 Base64 |
| `IOS_P12_PASSWORD` | `.p12` 导出密码 |
| `IOS_PROVISION_PROFILE_BASE64` | 主应用 `.mobileprovision` Base64 |
| `IOS_PROVISION_PROFILE_NAME` | 主应用描述文件名称 |
| `IOS_EXT_PROVISION_PROFILE_BASE64` | `PacketTunnelExtension` `.mobileprovision` Base64 |
| `IOS_EXT_PROVISION_PROFILE_NAME` | 隧道扩展描述文件名称 |
| `APP_STORE_CONNECT_API_KEY_ID` | App Store Connect API Key ID |
| `APP_STORE_CONNECT_ISSUER_ID` | App Store Connect Issuer ID |
| `APP_STORE_CONNECT_API_KEY_BASE64` | `.p8` 私钥 Base64 |

---

## 二、集成 Libbox 并触发打包上传

1. 在 macOS 上使用 `gomobile` 编译精简版 `Libbox.xcframework` 并加入 `PacketTunnelExtension` Target。
2. 取消 `PacketTunnelProvider.swift` 中 `LibboxSetupMemoryLimit`、`LibboxStartService`、`LibboxStopService` 的注释并在真机完成连通性与内存压测。
3. 在 GitHub Actions 手动运行 **Release iOS TestFlight (IPA)**（可先勾选 `skip_upload=true` 验证签名出包，通过后再取消勾选正式上传至 TestFlight）。
4. 在 App Store Connect → TestFlight 完成出口合规问卷（VPN 类需声明加密合规）与 Beta 测试信息填写，提交外部测试审核后生成公开 TestFlight 邀请链接。

---

## 三、用户端 TestFlight 安装流程（审核通过后对外展示）

1. 在 iPhone / iPad 的 App Store 下载官方 **TestFlight** 应用。
2. 点击官方公布的 TestFlight 邀请链接，选择「接受」并点击「安装」。
3. 打开「飞羽加速 SwiftBird」，首次点击连接时在系统弹窗中允许添加 VPN 配置（需输入锁屏密码或 Face ID / Touch ID）。
4. 若提示版本更新，直接在 TestFlight 内点击更新即可（每个 TestFlight 构建有效期为 90 天）。
