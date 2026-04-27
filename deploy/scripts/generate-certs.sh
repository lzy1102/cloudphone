#!/bin/sh
# 自动生成 HTTPS 自签名证书
# 用法: sh generate-certs.sh [SERVER_IP]
# 支持: 宿主机直接运行 / Docker alpine 容器内运行
# 如果不传 SERVER_IP，自动检测本机 IP

set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
NGINX_DIR="${SCRIPT_DIR}/../nginx"

# 容器内运行时，输出到 /certs 目录
if [ -d "/certs" ]; then
    NGINX_DIR="/certs"
fi

CRT_FILE="${NGINX_DIR}/server.crt"
KEY_FILE="${NGINX_DIR}/server.key"

# 检查 openssl 是否可用，不可用则安装
if ! command -v openssl >/dev/null 2>&1; then
    echo "[INFO] openssl 未安装，尝试安装..."
    if command -v apk >/dev/null 2>&1; then
        apk add --no-cache openssl 2>/dev/null
    elif command -v apt-get >/dev/null 2>&1; then
        apt-get update -qq && apt-get install -y -qq openssl 2>/dev/null
    elif command -v yum >/dev/null 2>&1; then
        yum install -y openssl 2>/dev/null
    else
        echo "[ERROR] 无法安装 openssl，请手动安装后重试"
        exit 1
    fi
fi

if [ -f "$CRT_FILE" ] && [ -f "$KEY_FILE" ]; then
    EXISTING_IP=$(openssl x509 -in "$CRT_FILE" -noout -text 2>/dev/null | grep -o 'IP Address:[^,]*' | head -1 | sed 's/IP Address://' || true)
    if [ -n "$EXISTING_IP" ] && [ "$EXISTING_IP" = "${1:-}" ]; then
        echo "[INFO] 证书已存在且 IP 匹配 ($EXISTING_IP)，跳过生成"
        exit 0
    fi
    echo "[INFO] 证书已存在，将重新生成..."
fi

SERVER_IP="${1:-${SERVER_IP:-}}"
if [ -z "$SERVER_IP" ]; then
    SERVER_IP=$(hostname -I 2>/dev/null | awk '{print $1}' || true)
    if [ -z "$SERVER_IP" ]; then
        SERVER_IP=$(ip route get 1 2>/dev/null | awk '{print $7; exit}' || true)
    fi
    if [ -z "$SERVER_IP" ]; then
        SERVER_IP="127.0.0.1"
    fi
    echo "[INFO] 自动检测本机 IP: $SERVER_IP"
else
    echo "[INFO] 使用指定 IP: $SERVER_IP"
fi

mkdir -p "$NGINX_DIR"

echo "[INFO] 生成自签名证书 (IP: $SERVER_IP, 有效期 10 年)..."

openssl req -x509 -nodes -days 3650 \
    -newkey rsa:2048 \
    -keyout "$KEY_FILE" \
    -out "$CRT_FILE" \
    -subj "/CN=$SERVER_IP/O=CloudPhone/C=CN" \
    -addext "subjectAltName=IP:$SERVER_IP,IP:127.0.0.1,DNS:localhost" \
    2>/dev/null

chmod 644 "$CRT_FILE"
chmod 600 "$KEY_FILE"

echo "[OK] 证书生成完成:"
echo "  证书: $CRT_FILE"
echo "  私钥: $KEY_FILE"
echo "  IP:   $SERVER_IP"
echo ""
echo "浏览器访问 https://$SERVER_IP 时会提示不安全，点击'高级'→'继续访问'即可"
