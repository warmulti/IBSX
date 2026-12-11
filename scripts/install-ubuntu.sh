#!/usr/bin/env bash
set -euo pipefail

# IBS-Next Automated Installer for Ubuntu 20.04 / 22.04 / 24.04 VPS
echo "=================================================="
echo "  IBS-Next AAA / RADIUS Installer (Ubuntu Linux)  "
echo "=================================================="

if [ "$(id -u)" -ne 0 ]; then
  echo "[ERROR] Please run this script as root (sudo bash scripts/install-ubuntu.sh)"
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
DEPLOY_DIR="${REPO_DIR}/deploy"
ENV_FILE="${DEPLOY_DIR}/.env"

export DEBIAN_FRONTEND=noninteractive

# 1. Install prerequisites & Docker if not installed
if ! command -v docker >/dev/null 2>&1; then
  echo "[1/4] Installing Docker Engine & Docker Compose plugin..."
  apt-get update -y
  apt-get install -y ca-certificates curl gnupg lsb-release openssl
  if curl -fsSL --max-time 8 https://download.docker.com/linux/ubuntu/gpg | gpg --dearmor -o /etc/apt/keyrings/docker.gpg 2>/dev/null; then
    install -m 0755 -d /etc/apt/keyrings
    chmod a+r /etc/apt/keyrings/docker.gpg
    echo \
      "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu \
      $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | tee /etc/apt/sources.list.d/docker.list >/dev/null
    apt-get update -y
    apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  else
    echo "[INFO] download.docker.com blocked; installing Docker from official Ubuntu repository (docker.io + docker-compose-v2)..."
    rm -f /etc/apt/keyrings/docker.gpg /etc/apt/sources.list.d/docker.list
    apt-get install -y docker.io docker-compose-v2 docker-buildx
  fi
  systemctl enable --now docker
else
  echo "[1/4] Docker is already installed: $(docker --version)"
  if ! docker compose version >/dev/null 2>&1; then
    apt-get update -y
    apt-get install -y docker-compose-v2 || apt-get install -y docker-compose-plugin
  fi
fi

# Auto-configure Docker registry mirrors if Docker Hub returns 403 (geo-restricted regions)
HUB_CODE="$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 https://registry-1.docker.io/v2/ || echo 000)"
if [ "${HUB_CODE}" = "403" ] || [ "${HUB_CODE}" = "000" ]; then
  echo "[INFO] Docker Hub returned HTTP ${HUB_CODE}; configuring registry mirrors in /etc/docker/daemon.json..."
  mkdir -p /etc/docker
  cat > /etc/docker/daemon.json <<'EOF'
{
  "registry-mirrors": [
    "https://docker.arvancloud.ir",
    "https://docker.iranserver.com"
  ]
}
EOF
  systemctl restart docker
fi

# 2. Generate secure .env if missing
SERVER_IP="$(curl -4 -s --max-time 4 https://api.ipify.org || hostname -I | awk '{print $1}')"
if [ ! -f "${ENV_FILE}" ]; then
  echo "[2/4] Generating secure credentials in ${ENV_FILE}..."
  PG_PASS="$(openssl rand -hex 16)"
  JWT_SEC="$(openssl rand -hex 32)"
  ADMIN_PASS="${IBS_ADMIN_PASS:-Admin@$(openssl rand -hex 4)}"

  cat > "${ENV_FILE}" <<EOF
POSTGRES_USER=ibsnext
POSTGRES_PASSWORD=${PG_PASS}
POSTGRES_DB=ibsnext
JWT_SECRET=${JWT_SEC}
DEFAULT_ADMIN_USER=admin
DEFAULT_ADMIN_PASS=${ADMIN_PASS}
CORS_ORIGINS=*
API_PORT=8080
WEB_PORT=3000
NEXT_PUBLIC_API_URL=
EOF
  chmod 600 "${ENV_FILE}"
else
  echo "[2/4] Existing ${ENV_FILE} found, keeping current credentials."
fi

# 3. Configure UFW firewall if active
if command -v ufw >/dev/null 2>&1 && ufw status | grep -q "Status: active"; then
  echo "[3/4] Opening IBS-Next ports in UFW firewall..."
  ufw allow 3000/tcp comment 'IBS-Next Web Panel' || true
  ufw allow 8080/tcp comment 'IBS-Next REST API' || true
  ufw allow 1812/udp comment 'IBS-Next RADIUS Auth' || true
  ufw allow 1813/udp comment 'IBS-Next RADIUS Acct' || true
else
  echo "[3/4] UFW not active, skipping firewall changes."
fi

# 4. Build and launch stack
echo "[4/4] Building and starting IBS-Next containers (PostgreSQL + Redis + Backend + Frontend)..."
cd "${DEPLOY_DIR}"
docker compose --env-file "${ENV_FILE}" up -d --build

# Read credentials for summary
source "${ENV_FILE}"

echo ""
echo "=================================================="
echo "  IBS-Next Installed & Running Successfully!      "
echo "=================================================="
echo "  Admin Panel : http://${SERVER_IP}:${WEB_PORT:-3000}"
echo "  REST API    : http://${SERVER_IP}:${API_PORT:-8080}"
echo "  RADIUS Auth : ${SERVER_IP}:1812/udp"
echo "  RADIUS Acct : ${SERVER_IP}:1813/udp"
echo "  Admin User  : ${DEFAULT_ADMIN_USER:-admin}"
echo "  Admin Pass  : ${DEFAULT_ADMIN_PASS}"
echo "=================================================="
echo "  MikroTik Quick Setup:"
echo "    /radius add service=ppp,hotspot address=${SERVER_IP} secret=<YOUR_SECRET>"
echo "    /radius incoming set accept=yes port=3799"
echo "    /ppp aaa set use-radius=yes accounting=yes interim-update=1m"
echo "=================================================="
