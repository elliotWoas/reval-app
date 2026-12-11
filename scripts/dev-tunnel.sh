#!/usr/bin/env bash
# Local Telegram testing of the Mini App without a server or domain.
#
# Opens a free HTTPS tunnel (localhost.run, over plain SSH) to the local Mini App server and keeps
# the bot's menu button pointed at the tunnel address. localhost.run changes the address from time
# to time; this script notices and updates the menu button within ~10 seconds.
#
# Usage (from the repository root, with the bot running and WEBAPP_ADDR=127.0.0.1:8081):
#   scripts/dev-tunnel.sh                 # tunnel to 127.0.0.1:8081
#   PORT=9000 scripts/dev-tunnel.sh       # another local port
#   TELEGRAM_PROXY=http://127.0.0.1:2080 scripts/dev-tunnel.sh   # reach api.telegram.org via a proxy
#
# Development only: anyone with the tunnel address can reach your local server (the API still
# requires valid Telegram login data). Stop with Ctrl+C.
set -euo pipefail

PORT=${PORT:-8081}
ENV_FILE=${ENV_FILE:-.env}
MENU_TEXT=${MENU_TEXT:-داشبورد}
BOT_PID=""
SSH_PID=""
LOG=""

cleanup() {
  if [ -n "$SSH_PID" ]; then kill "$SSH_PID" 2>/dev/null || true; fi
  if [ -n "$BOT_PID" ]; then
    kill "$BOT_PID" 2>/dev/null || true
    wait "$BOT_PID" 2>/dev/null || true
  fi
  if [ -n "$LOG" ]; then rm -f "$LOG"; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

TOKEN=${TELEGRAM_BOT_TOKEN:-$(sed -nE 's/^[[:space:]]*(export[[:space:]]+)?TELEGRAM_BOT_TOKEN[[:space:]]*=[[:space:]]*(.*)$/\2/p' "$ENV_FILE" | head -1 | tr -d "\"'")}
if [ -z "$TOKEN" ]; then
  echo "TELEGRAM_BOT_TOKEN is not set in $ENV_FILE" >&2
  exit 1
fi
local_url="http://127.0.0.1:$PORT"
ready() {
  curl -fsS --noproxy '*' --max-time 2 "$local_url/api/healthz" >/dev/null 2>&1
}

if [ "${1:-}" = --run ]; then
  if ready; then
    echo "A Mini App is already running on port $PORT. Run scripts/dev-tunnel.sh to attach a tunnel." >&2
    exit 1
  fi
  WEBAPP_ADDR="127.0.0.1:$PORT" bin/taskbot -env "$ENV_FILE" &
  BOT_PID=$!
  deadline=$((SECONDS + 60))
  until ready; do
    if ! kill -0 "$BOT_PID" 2>/dev/null || [ "$SECONDS" -ge "$deadline" ]; then
      echo "The Mini App did not start on port $PORT." >&2
      exit 1
    fi
    sleep 1
  done
elif ! ready; then
  echo "Nothing answers on 127.0.0.1:$PORT. Start the bot with WEBAPP_ADDR=127.0.0.1:$PORT first." >&2
  exit 1
fi

if [ "$(curl -sS --noproxy '*' --max-time 3 -o /dev/null -w '%{http_code}' "$local_url/api/v1/me")" != 401 ]; then
  echo "The Mini App must require Telegram login before opening a public tunnel. Check WEBAPP_DEV_USER_ID." >&2
  exit 1
fi

proxy=()
[ -n "${TELEGRAM_PROXY:-}" ] && proxy=(-x "$TELEGRAM_PROXY")

LOG=$(mktemp -t miniapp-tunnel.XXXXXX)
ssh -T -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o ConnectTimeout=15 -o ServerAliveInterval=20 -o ExitOnForwardFailure=yes \
  -R "80:127.0.0.1:$PORT" nokey@localhost.run >"$LOG" 2>&1 &
SSH_PID=$!

echo "Opening tunnel to 127.0.0.1:$PORT ..."
last=""
while kill -0 "$SSH_PID" 2>/dev/null; do
  if [ -n "$BOT_PID" ] && ! kill -0 "$BOT_PID" 2>/dev/null; then
    echo "The bot stopped." >&2
    exit 1
  fi
  url=$(grep -aoE 'https://[a-z0-9]+\.app\.lhr\.life' "$LOG" | tail -1 || true)
  if [ -n "$url" ] && [ "$url" != "$last" ] &&
      curl -fsS --max-time 8 "$url/api/healthz" 2>/dev/null | grep -q '"status":"ok"'; then
    body=$(printf '{"menu_button":{"type":"web_app","text":"%s","web_app":{"url":"%s/"}}}' "$MENU_TEXT" "$url")
    if printf 'url = "https://api.telegram.org/bot%s/setChatMenuButton"\n' "$TOKEN" |
        curl -fsS --config - -m 20 "${proxy[@]}" -H 'Content-Type: application/json' -d "$body" | grep -q '"ok":true'; then
      echo "$(date +%T)  Mini App: $url  (bot menu button updated)"
      last=$url
    else
      echo "$(date +%T)  tunnel is $url, but updating the menu button failed; retrying" >&2
    fi
  fi
  sleep 10
done
echo "Tunnel closed." >&2
exit 1
