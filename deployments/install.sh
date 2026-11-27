#!/usr/bin/env bash
# Installs or updates the bot + Mini App on an Ubuntu server. Run it as root from the unpacked
# package (make package):
#
#   tar xzf taskbot-linux-amd64.tar.gz && cd taskbot && sudo ./install.sh
#
# First run: asks for the bot token and MongoDB URI, and sets up HTTPS without a domain by using
# <server-ip>.sslip.io with a certificate the program obtains itself. Later runs update the program
# and keep /opt/taskbot/.env and the certificates.
#
# Optional: DOMAIN=app.example.com sudo ./install.sh   (use your own domain instead of sslip.io)
set -euo pipefail

APP_DIR=/opt/taskbot
SERVICE=taskbot
HERE=$(cd "$(dirname "$0")" && pwd)

[ "$(id -u)" -eq 0 ] || { echo "Run as root: sudo ./install.sh" >&2; exit 1; }
for f in taskbot configs locales web/dist/index.html taskbot.service; do
  [ -e "$HERE/$f" ] || { echo "Missing $f next to install.sh; unpack the whole package." >&2; exit 1; }
done

# ---- user and files
id -u taskbot >/dev/null 2>&1 || useradd --system --home "$APP_DIR" --shell /usr/sbin/nologin taskbot
mkdir -p "$APP_DIR/web" "$APP_DIR/certs"
install -m 755 "$HERE/taskbot" "$APP_DIR/taskbot.new"
mv "$APP_DIR/taskbot.new" "$APP_DIR/taskbot"
rm -rf "$APP_DIR/configs" "$APP_DIR/locales" "$APP_DIR/web/dist"
cp -r "$HERE/configs" "$HERE/locales" "$APP_DIR/"
cp -r "$HERE/web/dist" "$APP_DIR/web/dist"

# ---- environment (created once, never overwritten)
ENV_FILE=$APP_DIR/.env
if [ ! -f "$ENV_FILE" ]; then
  echo "First install: a few settings are needed."
  read -r -s -p "Telegram bot token (from @BotFather): " TOKEN; echo
  read -r -s -p "MongoDB URI: " MONGO; echo
  read -r -p "MongoDB database name [taskbot]: " DB; DB=${DB:-taskbot}
  [ -n "$TOKEN" ] && [ -n "$MONGO" ] || { echo "Token and MongoDB URI are required." >&2; exit 1; }
  umask 077
  printf 'TELEGRAM_BOT_TOKEN=%s\nMONGO_URI=%s\nMONGO_DB=%s\nLOG_LEVEL=info\nHEALTH_ADDR=127.0.0.1:8080\n' \
    "$TOKEN" "$MONGO" "$DB" >"$ENV_FILE"
fi

if ! grep -qE '^(WEBAPP_DOMAIN|WEBAPP_ADDR)=.+' "$ENV_FILE"; then
  if [ -z "${DOMAIN:-}" ]; then
    IP=$(curl -4 -fsS -m 10 https://api.ipify.org || curl -4 -fsS -m 10 https://ifconfig.me || true)
    [[ "$IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Could not detect the public IPv4; run again with DOMAIN=..." >&2; exit 1; }
    DOMAIN="${IP//./-}.sslip.io"
  fi
  echo "WEBAPP_DOMAIN=$DOMAIN" >>"$ENV_FILE"
fi
chown -R taskbot:taskbot "$APP_DIR"
chmod 600 "$ENV_FILE"
DOMAIN=$(grep -E '^WEBAPP_DOMAIN=' "$ENV_FILE" | cut -d= -f2- || true)

# ---- firewall (only if ufw is active)
if command -v ufw >/dev/null && ufw status | grep -q "Status: active"; then
  ufw allow 80/tcp >/dev/null && ufw allow 443/tcp >/dev/null && echo "ufw: opened 80 and 443"
fi

# ---- service
install -m 644 "$HERE/taskbot.service" /etc/systemd/system/$SERVICE.service
systemctl daemon-reload
systemctl enable $SERVICE >/dev/null
systemctl restart $SERVICE

echo "Waiting for the bot to start..."
for _ in $(seq 1 30); do
  if curl -fsS -m 3 http://127.0.0.1:8080/healthz >/dev/null 2>&1; then break; fi
  sleep 2
done
systemctl --no-pager --lines=0 status $SERVICE | head -3 || true
journalctl -u $SERVICE --no-pager -n 15 -o cat || true

if [ -n "$DOMAIN" ]; then
  echo
  echo "Mini App: https://$DOMAIN"
  echo "The first HTTPS request can take ~10 seconds while the certificate is issued."
  curl -fsS -m 60 -o /dev/null "https://$DOMAIN/api/healthz" && echo "HTTPS check: OK" || echo "HTTPS check failed: see journalctl -u $SERVICE -n 50"
fi
echo "Logs: journalctl -u $SERVICE -f"
