# SwiftBird 节点链路稳定与 ~40ms 延迟优化指南

本文档汇总 SwiftBird（飞羽加速）从「单跳直连」演进到「亚太入口中转 + 多协议抗丢包」的工程方案、Hysteria2 证书选型与 12 节点内核调优上线步骤。

---

## 1. 物理延迟下限与目标定位

软件和协议调优无法突破光纤往返时延（RTT）：

| 区域 / 线路 | 国内直连理论 RTT | 说明 |
| :--- | :--- | :--- |
| 香港 / 台湾 / 深广周边 | `25–50 ms` | 可稳定维持在 `40 ms` 左右 |
| 日本 / 新加坡优化线 | `45–80 ms` | 晚高峰依赖精品线路（CN2 GIA / AS9929 / CMIN2） |
| 美西（`us-west1` / `us-west2`） | `115–140 ms` | 含 GCP Premium Tier，直连物理下限无法压至 `40 ms` |

**目标策略**：保持用户首跳延迟在 `40 ms` 左右同时使用美西落地，应采用 **亚太优质入口中转 + 海外落地** 拓扑。

---

## 2. 亚太入口中转 + 海外落地拓扑

```text
国内客户端 ──(30–50ms, 精品线/CN2 GIA/AS9929)──► 亚太入口机（港/台/日）
                                                       │
                                       (海外骨干网/专线, 100–130ms)
                                                       ▼
                                           美西落地机（us-west1/2 P1）
                                                       │
                                                       ▼
                                            AI / 流媒体 / 目标站点
```

### 入口机 `sing-box` 转发示例
在入口节点上为需要落地的流量配置 `relay-us` outbound，其余直出流量走 `direct`：

```json
{
  "outbounds": [
    {
      "type": "vless",
      "tag": "relay-us",
      "server": "136.67.49.192",
      "server_port": 443,
      "uuid": "<DEDICATED_RELAY_UUID>",
      "flow": "xtls-rprx-vision",
      "tls": {
        "enabled": true,
        "server_name": "www.microsoft.com",
        "utls": { "enabled": true, "fingerprint": "chrome" },
        "reality": {
          "enabled": true,
          "public_key": "<US_NODE_REALITY_PUBKEY>",
          "short_id": "<US_NODE_SHORT_ID>"
        }
      }
    },
    { "type": "direct", "tag": "direct" },
    { "type": "block", "tag": "block" }
  ]
}
```

### 成本控制
- GCP Premium Tier 面向中国大陆（不含香港）出站约 `$0.23/GiB`；长期主力入口建议选用固定流量包精品线（CN2 GIA / AS9929 / CMIN2），GCP 保留为弹性容灾与落地节点。
- 控制面已启用**两段式流量熔断**（`auto_throttle_pct` 默认 `92%` 降级 `degraded` 且 `health_score` 封顶 `40`；`100%` 硬隔离至 `maintenance`），可有效防止账单超支。

---

## 3. Hysteria2（UDP 1443）证书方案与启用步骤

GCP VPC `swiftbird-allow-edge` 已放行全部 12 台节点的 `tcp:443, udp:1443`；`services/node-agent` 已支持 TLS 门控的 Hysteria2 入站（未配置证书时自动跳过，零影响现有 VLESS Reality）。

### 证书方案对比

| 方案 | 优点 | 缺点 | 推荐场景 |
| :--- | :--- | :--- | :--- |
| **A. Let's Encrypt 域名证书（推荐）** | 客户端零 `insecure` 配置，标准 TLS 校验，抗中间人 | 需给每个节点绑定子域名（如 `us-or-p1.example.com`）并自动续签 | 正式生产环境 |
| **B. 自签证书（`openssl`）** | 无需域名，快速灰度测试 | 客户端需配置 `insecure: true` 或证书指纹固定（pinning） | 临时内测 / 灰度验证 |

### 单节点启用步骤（方案 A 示例）
1. 将子域名 `A` 记录解析至节点公网 IP（关闭 CDN 代理，仅 DNS）。
2. 在节点安装 `certbot` 或 `acme.sh` 签发证书至 `/etc/swiftbird/tls/fullchain.pem` 与 `/etc/swiftbird/tls/privkey.pem`（权限 `600`）。
3. 上传新编译的 `tmp/swiftbird-node-agent-linux-amd64` 至 `/opt/swiftbird/swiftbird-node-agent`。
4. 在 `/etc/swiftbird-node.env` 中追加：
   ```env
   TLS_CERT_PATH=/etc/swiftbird/tls/fullchain.pem
   TLS_KEY_PATH=/etc/swiftbird/tls/privkey.pem
   ```
5. 重启服务：`sudo systemctl restart swiftbird-node-agent`。
6. 在控制面该节点的 `endpoints_json` 追加 `hysteria2` 入口（客户端会通过 `urltest` 自动在 VLESS Reality 与 Hysteria2 之间择优切换）：
   ```json
   {
     "priority": 2,
     "protocol": "hysteria2",
     "port": 1443,
     "sni": "us-or-p1.example.com",
     "obfs_password": "<RANDOM_STRONG_OBFS_PASSWORD>"
   }
   ```

> **提示**：如采用方案 B 自签证书，需先在 `services/control-plane/internal/service/connect_service.go` 的 Hysteria2 outbound 模板中补充 `insecure` 或证书指纹支持，再在节点开启。

---

## 4. 12 台 GCP 节点内核调优（BBR + UDP 缓冲）下发步骤

仓库已提供幂等调优脚本 [`deploy/node-tune.sh`](../deploy/node-tune.sh)，包含：
- `fq` + `bbr` 拥塞控制
- `16 MB` UDP/TCP 收发缓冲区（`rmem_max` / `wmem_max`）
- `tcp_mtu_probing=1`、`tcp_fastopen=3`、`tcp_keepalive_time=60`、`nofile=1048576`

在每台 VM（通过 GCP Console 浏览器 SSH 或 `gcloud compute ssh`）执行：

```bash
curl -fsSL https://raw.githubusercontent.com/flashable/swiftbird/main/deploy/node-tune.sh | sudo bash
```

或者通过 `gcloud` 批量执行（需已配置 `gcloud` 登录与目标项目 `project-38a124f1-8952-475d-b12`）：

```bash
gcloud compute instances list --project=project-38a124f1-8952-475d-b12 \
  --format="value(name,zone)" | while read -r name zone; do
  echo "=== Tuning $name ($zone) ==="
  gcloud compute ssh "$name" --zone="$zone" --project=project-38a124f1-8952-475d-b12 \
    --command="curl -fsSL https://raw.githubusercontent.com/flashable/swiftbird/main/deploy/node-tune.sh | sudo bash"
done
```

### 回滚方法
```bash
sudo rm -f /etc/sysctl.d/99-swiftbird-tune.conf /etc/security/limits.d/99-swiftbird.conf
sudo sysctl --system
```

---

## 5. 防火墙与密钥安全待办
- 当前 GCP 默认 VPC 已删除无用的 `default-allow-rdp`（`3389`），保留了 `default-allow-ssh`（`22`）以免影响浏览器 SSH。如全部改用 IAP SSH，可将 `default-allow-ssh` 来源收紧至 `35.235.240.0/20`。
- `#11`（`node-us-or-gcp-p1`）与 `#12`（`node-us-la-gcp-p1`）当前共用同一组 `reality_pub_key`，后续可在维护窗口分别为两台节点轮换独立密钥对。
