#!/usr/bin/env bash
set -euo pipefail

# SwiftBird Edge Node One-Click Installer (Ubuntu/Debian/Rocky Linux x86_64/arm64)
# Usage:
#   CONTROL_PLANE_URL=https://api.example.com \
#   NODE_UID=node-sg-ai-01 \
#   NODE_AGENT_SHARED_SECRET=... \
#   REALITY_PRIVATE_KEY=... \
#   bash deploy/node-install.sh

: "${CONTROL_PLANE_URL:?set CONTROL_PLANE_URL}"
: "${NODE_UID:?set NODE_UID}"
: "${NODE_AGENT_SHARED_SECRET:?set NODE_AGENT_SHARED_SECRET}"
: "${REALITY_PRIVATE_KEY:?set REALITY_PRIVATE_KEY}"

INSTALL_DIR="/opt/swiftbird"
mkdir -p "$INSTALL_DIR"

echo "[1/3] Writing protected environment config (/etc/swiftbird-node.env)..."
cat >/etc/swiftbird-node.env <<EOF
CONTROL_PLANE_URL=${CONTROL_PLANE_URL}
NODE_UID=${NODE_UID}
NODE_AGENT_SHARED_SECRET=${NODE_AGENT_SHARED_SECRET}
REALITY_PRIVATE_KEY=${REALITY_PRIVATE_KEY}
TLS_CERT_PATH=${TLS_CERT_PATH:-}
TLS_KEY_PATH=${TLS_KEY_PATH:-}
SING_BOX_BIN=/usr/local/bin/sing-box
NODE_AGENT_DRY_RUN=false
EOF
chmod 600 /etc/swiftbird-node.env

echo "[2/3] Installing systemd service (swiftbird-node-agent.service)..."
cat >/etc/systemd/system/swiftbird-node-agent.service <<'EOF'
[Unit]
Description=SwiftBird Edge Node Agent (sing-box orchestrator)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/swiftbird-node.env
ExecStart=/opt/swiftbird/swiftbird-node-agent
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

echo "[3/3] Enabling systemd unit..."
systemctl daemon-reload
systemctl enable swiftbird-node-agent.service
echo "Done. Place compiled swiftbird-node-agent at $INSTALL_DIR/swiftbird-node-agent and sing-box at /usr/local/bin/sing-box, then run: systemctl start swiftbird-node-agent"
