# 飞羽加速（SwiftBird）高性价比托管与安装包分发部署指南

> [!IMPORTANT]
> **合规与使用边界声明**：本文档仅面向**持牌合规专线、企业私有内网组网（SD-WAN）或合法海外发行**等合规工程场景，用于降低官网、管理后台与客户端安装包的托管与分发成本。部署与运营前，请确保已遵守所在国家/地区法律法规、电信业务资质要求及各云厂商服务条款（ToS）。

---

## 一、核心原则：不绑定单一云商

本系统已将 **控制面 API / 数据库** 与 **静态前端 / 安装包存储** 解耦，**并不强制依赖 Cloudflare**。你可以按当前用户规模和预算，自由组合以下 4 个独立环节：

1. **官网与管理后台托管**（`web/portal`、`web/admin`、`web/agent`）
2. **客户端安装包分发**（`.exe` / `.dmg` / `.apk` / `.hap`）
3. **DNS 解析与 HTTPS 证书**
4. **管理后台访问门禁**（防公网裸奔）

---

## 二、主流高性价比方案横向对比（价格核验于 2026-12，以各官网最新报价为准）

### 1. 安装包存储与下载分发（最影响带宽账单）

| 方案 | 免费额度 | 存储单价 | 出站流量费用 | 适用阶段与优缺点 |
| :--- | :--- | :--- | :--- | :--- |
| **自建 VPS 内置 `/downloads/`**（系统已内置） | 复用控制面 VPS 磁盘 | \$0 额外费用 | 计入 VPS 月流量包 | **冷启动最省心**：零外部账号依赖；下载量暴涨时会消耗控制面 VPS 流量包。 |
| **GitHub Releases** | 公开仓库免费（单文件 ≤ 2GB） | \$0 | \$0 | **公开分发零成本**：极适合开源或公开客户端备链；部分地区直连下载速度波动较大。 |
| **Cloudflare R2** | 10 GB 存储 / 100 万写 / 1000 万读 | \$0.015/GB/月（2027-01 起按量新客调整为 \$0.0185） | **\$0（永久免出站费）** | **高频下载性价比之王**：安装包被刷下载也不会产生天价流量账单；需绑卡开通。 |
| **Backblaze B2** | 10 GB 存储 | \$6.95/TB/月（约 \$0.00695/GB） | **免费赠送 3 倍存储量**，超出 \$0.01/GB（走合作 CDN 免回源） | **大体积历史归档首选**：存储最便宜，适合保留多版本安装包或数据库冷备份。 |
| **BunnyCDN Storage** | 无（月最低消费 \$1） | 约 \$0.02/GB/月 | \$0.005–\$0.06/GB（按区域） | **全球边缘速度极稳**：适合对欧美/亚太直连下载速度要求极高的中大型发行。 |

> **小算盘**：以单包 25 MB 的 Android APK 为例，每月被下载 10,000 次 = **250 GB** 出站流量：
> - 若放 AWS S3 按约 \$0.09/GB 算 ≈ **\$22.5/月**；
> - 若放 **Cloudflare R2**（存储 < 1 GB，完全在免费层内）= **\$0/月**；
> - 若放 **现有 2TB 月流量包 VPS** = **\$0 额外费用**（占总流量包 12.5%）。

### 2. 前端托管（官网 / 管理后台 / 代理后台）

| 方案 | 额外费用 | HTTPS | 说明 |
| :--- | :--- | :--- | :--- |
| **现有控制面 VPS + Nginx / Caddy** | **\$0** | 自动免费（Let's Encrypt） | 复用 [deploy/nginx.conf](../deploy/nginx.conf)，运维最简单、无第三方依赖。 |
| **Cloudflare Pages** | 免费（不限带宽） | 自动免费 | 适合纯静态 SPA（`web/admin` / `web/agent`），Git 推送自动部署。 |
| **Vercel** | 个人 Hobby 免费 | 自动免费 | 对 Next.js（`web/portal`）最友好；商业用途需留意 Pro 授权条款（\$20/席位/月）。 |

### 3. 管理后台安全门禁

| 方案 | 额外费用 | 适用场景 |
| :--- | :--- | :--- |
| **Nginx IP 白名单 + Basic Auth** | **\$0** | 零外部依赖，适合固定办公网络 IP。 |
| **SSH 隧道 / 私有组网（如 Tailscale）** | **\$0**（个人/小团队免费） | 管理后台仅监听 `127.0.0.1`，公网完全不可见，安全性最高。 |
| **Cloudflare Zero Trust Access** | **\$0**（≤ 50 席位免费） | 适合运营人员 IP 经常变动（出差/移动网络），通过邮箱一次性验证码放行。 |

---

## 三、3 套分阶段最优性价比组合

```mermaid
flowchart LR
  subgraph S1["阶段 1：0 额外成本起步"]
    VPS1["1 台控制面 VPS<br/>API + 官网 + 后台 + /downloads/"]
  end
  subgraph S2["阶段 2：高下载量省钱版（推荐）"]
    VPS2["控制面 VPS<br/>API + PostgreSQL + Redis"]
    R2["Cloudflare R2 / GitHub Releases<br/>安装包（0 出站费）"]
  end
  subgraph S3["阶段 3：稳健多云分发"]
    API3["控制面 VPS + 私有门禁"]
    CDN3["Pages/CDN（官网与后台）"]
    OBJ3["R2 主链 + B2/Bunny 备链"]
  end
```

### 阶段 1：\$0 额外成本极简起步（推荐先跑通）
直接用你现有的 **1 台控制面 VPS**，完全不需要注册 Cloudflare 或对象存储：
1. 复制 [deploy/.env.example](../deploy/.env.example) 为 `deploy/.env`，替换所有默认密码与 `JWT_SECRET` / `NODE_AGENT_SHARED_SECRET`。
2. 启动控制面、PostgreSQL 与 Redis（已内置 `release_packages:/app/data/releases` 持久化卷）：
   ```bash
   cd deploy && docker compose -f docker-compose.prod.yml up -d --build
   ```
3. 使用 **Caddy**（自动申请并续期 Let's Encrypt HTTPS，无需手动跑 certbot）或复用 [deploy/nginx.conf](../deploy/nginx.conf)：
   ```caddyfile
   api.your-domain.com {
       reverse_proxy 127.0.0.1:8080
   }
   www.your-domain.com {
       reverse_proxy 127.0.0.1:3000
   }
   admin.your-domain.com {
       basic_auth {
           ops $2a$14$REPLACE_WITH_CADDY_HASH_PASSWORD
       }
       root * /var/www/swiftbird/admin
       try_files {path} /index.html
       file_server
   }
   ```
4. 在管理后台 **「版本发布」** 直接上传安装包，官网自动生效（单平台仅展示唯一最新包）。

### 阶段 2：下载量增长后砍掉出站流量费（无需改后端代码）
当月安装包下载流量接近控制面 VPS 流量包的 50% 时，任选其一：
- **选项 A（Cloudflare R2，\$0 出站）**：
  1. 在 Cloudflare 创建 R2 存储桶 `swiftbird-releases`，开启自定义公开域名（如 `dl.your-domain.com`）。
  2. 本地或 CI 用 `wrangler` 上传：
     ```bash
     npx wrangler r2 object put swiftbird-releases/SwiftBird-1.1.0-arm64.apk \
       --file apps/client-flutter/build/app/outputs/flutter-apk/app-release.apk \
       --content-type application/vnd.android.package-archive
     ```
  3. 计算 SHA256 后，在管理后台 **「版本发布」→「发布新版本」** 直接填入 `https://dl.your-domain.com/SwiftBird-1.1.0-arm64.apk` 并勾选「立即发布并同步至官网」。
- **选项 B（GitHub Releases，\$0 无需绑卡）**：
  - 在 GitHub 仓库创建 Release tag，上传构建产物后，把直链填入管理后台「版本发布」即可。
- **选项 C（Backblaze B2 + 合作 CDN / BunnyCDN）**：
  - 将安装包上传至 B2 存储桶并绑定 BunnyCDN Pull Zone 或 Cloudflare 免费回源，同样免去源站回源流量费。

### 阶段 3：可选安全加固与回滚
- **管理后台 Nginx IP 白名单**（若不用 Caddy / Zero Trust）：
  ```nginx
  location / {
      allow 203.0.113.10; # 替换为你的办公出口 IP
      deny all;
      try_files $uri $uri/ /index.html;
  }
  ```
- **一键回滚安装包**：若新版本发现异常，在管理后台 **「版本发布」** 找到上一条「历史归档」记录，点击 **「设为官网最新」**，后端会自动归档问题版本并通过 `Cache-Control: no-store` 立即同步官网。
- **上线自检清单**：
  - [ ] `GET https://api.your-domain.com/healthz` 返回 `status: ok`
  - [ ] `HEAD` 请求各平台安装包直链返回 `200 OK` 且 `Content-Length` 与实际文件一致
  - [ ] `admin.your-domain.com` 已启用 IP 白名单、Basic Auth、SSH 隧道或 Zero Trust 门禁
  - [ ] 控制面容器已挂载 `release_packages` 与 `pg_prod_data` 持久化卷
