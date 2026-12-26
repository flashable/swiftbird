#!/usr/bin/env bash
set -euo pipefail

# SwiftBird Edge Node Kernel Tuning (Ubuntu 22.04 / Debian 12+)
# Applies idempotent BBR congestion control, UDP buffer enlargement (for Hysteria2/QUIC),
# TCP keepalive/fastopen tuning, and file descriptor limits.
#
# Usage:
#   sudo bash deploy/node-tune.sh
# Rollback:
#   sudo rm -f /etc/sysctl.d/99-swiftbird-tune.conf /etc/security/limits.d/99-swiftbird.conf
#   sudo sysctl --system

if [[ "${EUID}" -ne 0 ]]; then
  echo "Please run as root (e.g. sudo bash $0)" >&2
  exit 1
fi

SYSCTL_FILE="/etc/sysctl.d/99-swiftbird-tune.conf"
LIMITS_FILE="/etc/security/limits.d/99-swiftbird.conf"

echo "[1/4] Checking BBR kernel module availability..."
modprobe tcp_bbr 2>/dev/null || true

echo "[2/4] Writing $SYSCTL_FILE ..."
cat >"$SYSCTL_FILE" <<'EOF'
# SwiftBird edge node tuning
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr

# Larger socket buffers for QUIC / Hysteria2 / high-BDP paths
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.core.rmem_default = 1048576
net.core.wmem_default = 1048576
net.ipv4.tcp_rmem = 4096 131072 16777216
net.ipv4.tcp_wmem = 4096 131072 16777216
net.ipv4.udp_rmem_min = 16384
net.ipv4.udp_wmem_min = 16384

# Connection stability, NAT/idle keepalive & backlog
net.core.somaxconn = 8192
net.core.netdev_max_backlog = 16384
net.ipv4.tcp_fastopen = 3
net.ipv4.tcp_mtu_probing = 1
net.ipv4.tcp_keepalive_time = 60
net.ipv4.tcp_keepalive_intvl = 15
net.ipv4.tcp_keepalive_probes = 4
net.ipv4.tcp_fin_timeout = 15
net.ipv4.ip_local_port_range = 10240 65535
EOF

echo "[3/4] Writing $LIMITS_FILE ..."
cat >"$LIMITS_FILE" <<'EOF'
* soft nofile 1048576
* hard nofile 1048576
root soft nofile 1048576
root hard nofile 1048576
EOF

echo "[4/4] Applying sysctl parameters and verifying..."
sysctl --system >/dev/null
sysctl net.core.default_qdisc net.ipv4.tcp_congestion_control net.core.rmem_max net.core.wmem_max net.ipv4.tcp_mtu_probing net.ipv4.tcp_fastopen net.ipv4.tcp_keepalive_time

if systemctl is-active --quiet swiftbird-node-agent 2>/dev/null; then
  echo "swiftbird-node-agent is active (no restart required for sysctl changes)."
fi
echo "Done."
