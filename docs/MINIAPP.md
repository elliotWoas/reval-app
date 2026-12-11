# Telegram Mini App

This guide covers the Mini App added to the task bot: what it does, how it is built, how to run it
step by step on your own machine, and how to put it on a server.

## Quick local start

### Bot and Mini App together

Install Go 1.27.4 or newer and Node.js with npm, then check that `go version` works in your terminal.
Set `TELEGRAM_BOT_TOKEN` and `MONGO_URI` in `.env` and run this from the repository root.

```bash
make run-all
```

This builds the Mini App and starts the Telegram bot and web server in one process. The default local
address is `http://127.0.0.1:8081`.

To start the bot, Mini App and a temporary HTTPS tunnel together, run `make run-telegram` and keep it
open. If `make run-all` is already running, attach a tunnel with `scripts/dev-tunnel.sh` in a second
terminal. Wait for `bot menu button updated`, then reopen the bot chat. The menu keeps its last URL when
the tunnel stops. For a stable public HTTPS address, configure `WEBAPP_URL` for your deployment.
See [Run it locally](#5-run-it-locally) for browser sign-in during development.

### Install and run the frontend separately with sample data

Run these commands from the repository root. Stop `make run-all` first if it is using port `8081`.

```bash
make web-install       # install frontend dependencies once
make dev-api AS=owner  # terminal 1
make web-dev           # terminal 2
```

Open `http://localhost:5173`. The sample API runs in memory and needs no Telegram token or MongoDB.

- [1. What it is](#1-what-it-is)
- [2. How it works](#2-how-it-works)
- [3. What changed in the repository](#3-what-changed-in-the-repository)
- [4. Requirements](#4-requirements)
- [5. Run it locally](#5-run-it-locally)
- [6. Build](#6-build)
- [7. Run it on a server (Ubuntu)](#7-run-it-on-a-server-ubuntu)
- [8. Configuration](#8-configuration)
- [9. API](#9-api)
- [10. Tests](#10-tests)
- [11. Troubleshooting](#11-troubleshooting)
- [12. Limitations](#12-limitations)

---

## 1. What it is

The bot handles the daily routine: morning plan requests, check-ins, the evening report, reminders and
summaries. The Mini App is the visual side of the same data. It opens from the bot's menu button
("داشبورد") inside Telegram.

| Screen | What a user can do |
| --- | --- |
| **Today** | See the team's timeline, manage today's plan and send the evening report. The star beside the avatar shows your total points in the selected team and opens **My points**. |
| **Board** | The team's work: tasks the owner defines (title, description, definition-of-done checklist, priority, size, deadlines, points), in four columns: to do, in progress, review, done. The owner assigns a task or leaves it open; any member can pick an open task. Filters: all, mine, open. |
| **Team week** (under Board) | View recurring goals, add your own tasks, submit deliveries for approval, and view weekly rankings and past weeks. |
| **History** | A month calendar (Solar Hijri in Persian, Gregorian in English) with a status dot per day. Tap a day to see its plan, outcomes and note. |
| **Reports** | Weekly completion rate, punctuality, on-time streak, leave days, tasks per day, reasons tasks were not done, tasks carried over for several days. Every figure says how it is calculated. |
| **Team** | Owners: every member's day, reminders, notes on tasks, leave approval, the team week, the invite key. Members: only an anonymous team total. |
| **Me** (avatar, top corner) | Total points for the selected team, split between the Board and Team week, plus Board points for the current and previous two-week periods. Also includes display name, leave requests, theme, language and team schedule. |

### The board and the daily routine

The board is the team's list of work; the daily plan is what each person does today. They are connected:

- **Morning:** if a member has board tasks, the bot's morning message has a button "📋 کارهای بُرد من (n)" that
  adds them to today's plan in one tap. In the Mini App, Today shows "n board tasks for you" with a picker.
- A board task that enters today's plan moves from **to do** to **in progress** automatically.
- Daily tasks keep their link to the board task; unfinished ones carried to the next day keep it too.
- Moving a task to review or done stays a deliberate step on the board (a day's work is not the whole task).
- **Notifications** (bot messages with a button that opens the board): a member hears when a task is assigned
  to them, taken away, or reopened; the owner hears when someone picks, gives back, sends for review or
  finishes a task.

Rules, enforced on the server (`internal/usecase/backlog`):

| Action | Who |
| --- | --- |
| Create, edit, assign, remove a task | Owner |
| Pick an open task | Any active member (if two pick at once, exactly one gets it) |
| Move a task, tick its checklist | Its assignee or the owner |
| Give a task back to the open pool | Its assignee |

### Team week

The team owner sets up **Week template** with a group, target, owner, reviewer, due day, acceptance
criteria and points for each goal. The app copies the template when the current week's board is
first opened. Weeks start on Saturday in the team's timezone. Template changes apply to boards that
have yet to be created, and past weeks are read-only.

Members create tasks under a goal and submit the result for review. Approval by the assigned reviewer
or team owner counts one delivery toward the goal. Members need someone else to approve their own
work. An on-time submission earns full points, and a late submission earns one point less, with a
minimum of zero. Rankings are grouped by work area and ordered by progress on each member's goals.
Delivery counts, on-time submissions and points are credited to the person who submitted the work.

### Deadlines and points

Each task can have two windows and a points value, all optional:

| Setting | Meaning |
| --- | --- |
| Time to pick up (1, 2, 3 days, 1 week) | An open task must be taken by then. If nobody takes it, the owner is told once. |
| Time to finish (1, 3 days, 1 or 2 weeks) | Counted from the day someone takes the task: the due date is set at pick-up (or at assignment). If it passes before the task is done, the member and the owner are told once. |
| Points (1 to 10) | The most the task is worth. |

For a task with points, the member completes the checklist and sends the task to Review. The owner uses
**Approve work and award points** to move it to Done and record the score in one step. Work submitted by
the due date earns the full value. Late work earns one point less. Work without a deadline earns the full value.

Each member can compare their totals in **Me**. Two-week periods start on a Saturday in the team's
timezone, and awards count in the period containing the task's completion date. Archiving keeps an
award in the totals. Reopening clears the award until the work is approved again.

Deadline alerts come from a background check every 10 minutes on the leader instance
(`backlog.SweepDeadlines`). Dates are the team's local days, and a deadline is missed once its last day
has passed.

Work in progress always has an owner: a task without an assignee can only be in **to do**. A member can hold at
most 30 unfinished tasks. Finished tasks stay on the board for two weeks; removed tasks are archived, not
deleted, and their history in daily plans stays.

The Mini App only shows what the bot already stores. It has no features the bot cannot back up with
real data (no free-form deadlines, priorities or invented scores). Team settings, creating teams and
approving join requests stay in the bot.

---

## 2. How it works

```
 Telegram client                     your server (one Go process)
 ┌───────────────┐   HTTPS   ┌──────────────┐   HTTP   ┌──────────────────────────────────────┐
 │ Mini App page │ ────────> │ reverse proxy│ ───────> │ :8081  /api/v1/*  JSON API            │
 │ (WebView)     │           │ Caddy / nginx│          │        /*         web/dist (frontend) │
 └───────────────┘           └──────────────┘          │                                      │
                                                        │ long polling  ──> api.telegram.org   │
                                                        │ scheduler, outbox, leader lock       │
                                                        └──────────────┬───────────────────────┘
                                                                       │
                                                                    MongoDB
```

- **One process.** The existing binary (`cmd/bot`) now also starts a small HTTP server when
  `WEBAPP_ADDR` is set. It serves the JSON API and the built frontend. Long polling, the scheduler and
  the outbox are untouched. Without `WEBAPP_ADDR` the bot behaves exactly as before.
- **No new data.** The API calls the same use cases the bot uses (`dailycycle`, `checkin`, `leave`,
  `membership`, `reporting`). There are no new collections or fields. A small read-only use case,
  `overview`, provides history, the team pulse and leave lists.
- **HTTPS is required by Telegram** for Mini Apps. That is about how the page is loaded. It has
  nothing to do with how the bot receives updates: the bot keeps pulling updates with long polling and
  no webhook is set.

### Login and security

1. Telegram opens the Mini App with signed login data (`initData`) in the page address.
2. The frontend sends it unchanged with every request: `Authorization: tma <initData>`.
3. The server checks the HMAC-SHA256 signature with the bot token
   ([Telegram's algorithm](https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app))
   and rejects data older than `webapp.auth_max_age` (24 hours by default). The user id comes only
   from verified data; `initDataUnsafe` is never trusted. No sessions are stored.
4. Every team endpoint loads the caller's membership (`membership.Context`). Owner endpoints, under
   `/admin/`, also require ownership (`membership.OwnerContext`).
5. Plan and leave ids are always built from the caller's own membership, so changing an id in a
   request cannot reach someone else's data. Tests cover cross-team attempts.
6. Each user can make 120 API requests per minute.
7. The bot token never reaches the frontend.

### Frontend

React 19, Vite, TypeScript, Tailwind CSS 4 and components written in shadcn/ui conventions
(`web/components.json`). Data fetching uses TanStack Query; routing uses React Router.

```
web/src/
  api/          types.ts (mirrors the Go DTOs), client.ts (fetch + auth header), hooks.ts (queries, mutations)
  app/          app.tsx (providers, router, login gate), shell.tsx (tab bar), theme, team, navigation
  components/   ui/ (button, sheet, inputs, …) and app components (day rail, charts, task status)
  features/     today/, history/, reports/, team/, profile/
  i18n/         fa.ts, en.ts (same keys; a test enforces it)
  lib/          telegram.ts (the only file that touches the Telegram SDK), dates.ts (Jalali via Intl)
```

- `lib/telegram.ts` is the only place that talks to Telegram (login data, Back button, Main Button,
  haptics, theme). Everything else works in a normal browser too.
- Persian is the default language with right-to-left layout; English is the second. Adding a language
  means adding one dictionary file.
- The font (Vazirmatn) and the Telegram SDK are bundled, not loaded from Google or telegram.org, so
  the app also works where those hosts are blocked.
- If the app crashes, it shows the error text on screen instead of a blank page.

---

## 3. What changed in the repository

New:

| Path | Purpose |
| --- | --- |
| `internal/transport/httpapi/` | HTTP API, `initData` verification, rate limit, static file serving with gzip |
| `internal/usecase/overview/` | Read-only views: history, team pulse, leave lists |
| `internal/domain/item/`, `internal/usecase/backlog/` | Team board: items, columns, rules, notifications |
| `web/src/features/board/` | Board screen, task sheet and form, the Today card |
| `cmd/devserver/` | Development-only API with in-memory sample data |
| `web/` | The Mini App frontend |
| `test/api/` | API tests on the fully wired bot |
| `scripts/dev-tunnel.sh` | Local Telegram testing through a free HTTPS tunnel |
| `deployments/install.sh`, `deployments/taskbot.service` | One-command server install (`make package`) and the systemd unit |
| `deployments/Caddyfile` | Optional HTTPS reverse proxy for your own domain |
| `docs/MINIAPP.md` | This guide |

Changed, kept small:

| Path | Change |
| --- | --- |
| `internal/app/app.go`, `internal/app/webapp.go` | Starts the Mini App server (`WEBAPP_ADDR`, or built-in HTTPS with `WEBAPP_DOMAIN`); sets the menu button |
| `internal/config/config.go`, `configs/defaults.yaml` | New `webapp` section |
| `internal/usecase/reporting` | `Compute` split into a read-only `Preview` plus saving, so viewing a week does not write to the database |
| `internal/usecase/membership` | `ActiveTeam` read |
| `internal/transport/telegram/tgapi` | `SetMenuWebApp` helper |
| `Makefile`, `.env.example`, `deployments/Dockerfile`, `deployments/docker-compose.yml` | Frontend build, new variables |

Database: one new collection, `backlog_items`, for the board (created with its index at startup), and an
optional `itemId` field on daily plan tasks. Existing documents are unchanged and the bot works the same for
teams that never use the board.

---

## 4. Requirements

| For | Needs |
| --- | --- |
| Running the bot | Go 1.27.4 or newer, a MongoDB database, a bot token from @BotFather |
| Building the frontend | Node.js 20+ with npm |
| Opening the app inside Telegram | A public **HTTPS** address (a domain on a server, or a tunnel for testing) |

Use a **separate test bot** for local testing. Telegram allows only one running copy per token: two
copies fight over updates (the second one waits for the leader lock, and Telegram may answer
`429 Too Many Requests`).

---

## 5. Run it locally

There are three ways, from the quickest to the most realistic.

### A. Frontend with sample data (no Telegram, no MongoDB)

Best for working on the interface.

1. Start the sample API. It replays two weeks of team activity through the real use cases into an
   in-memory store:
   ```bash
   make dev-api            # acts as the team owner
   make dev-api AS=member  # or as a regular member
   ```
2. In a second terminal, install the frontend once and start Vite:
   ```bash
   make web-install
   make web-dev
   ```
3. Open http://localhost:5173. Vite proxies `/api` to the sample API on port 8081.

Nothing is saved; every restart starts fresh. Every request is trusted as the chosen user, so never
expose this server.

To try the production build instead of Vite:
```bash
make web-build
go run ./cmd/devserver -static web/dist     # then open http://127.0.0.1:8081
```

### B. Real bot and database, app in a normal browser

Useful to check real data without Telegram's WebView.

1. Copy `.env.example` to `.env` and set `TELEGRAM_BOT_TOKEN` (a test bot) and `MONGO_URI`.
2. Add to `.env`:
   ```
   WEBAPP_ADDR=127.0.0.1:8081
   WEBAPP_DEV_USER_ID=<your Telegram user id>
   ```
   Outside Telegram there is no login data, so `WEBAPP_DEV_USER_ID` makes the server treat requests
   without it as you. It is for development only; the server refuses to start if it is set together
   with `WEBAPP_URL`.
3. Build the frontend and start the bot:
   ```bash
   make web-build
   go run ./cmd/bot
   ```
4. In Telegram, send `/start` to the bot and create a team (or join one with an invite key).
5. Open http://127.0.0.1:8081.

### C. Real bot inside Telegram (phone or Telegram Desktop)

The real test. Telegram needs an HTTPS address it can reach, so a free tunnel forwards a public
address to your laptop.

1. Prepare `.env` as in B, but **without** `WEBAPP_DEV_USER_ID`, and leave `WEBAPP_URL` empty (the
   tunnel script sets the menu button instead, because the tunnel address changes).
2. Build the frontend and start the bot:
   ```bash
   make web-build
   WEBAPP_ADDR=127.0.0.1:8081 go run ./cmd/bot
   ```
   Wait for `bot started` and `mini app server` in the log.
3. In a second terminal, open the tunnel:
   ```bash
   scripts/dev-tunnel.sh
   ```
   It prints the public address and points the bot's menu button at it. localhost.run changes the
   address from time to time; the script notices within about 10 seconds and updates the button.
4. In Telegram, close the bot chat, open it again, and tap **داشبورد** next to the message field.
   The first load can take a few seconds on the free tunnel.
5. If you have no team yet, the app says so. Send `/start` in the bot, create a team, then reopen
   the app.

Notes for networks where Telegram is filtered:

- If `go run ./cmd/bot` stops with `telegram init: … context deadline exceeded`, the machine cannot
  reach `api.telegram.org`. Route the bot through a local HTTP proxy:
  ```bash
  HTTPS_PROXY=http://127.0.0.1:2080 NO_PROXY=127.0.0.1,localhost WEBAPP_ADDR=127.0.0.1:8081 go run ./cmd/bot
  TELEGRAM_PROXY=http://127.0.0.1:2080 scripts/dev-tunnel.sh
  ```
  (Replace the port with your proxy's.) MongoDB connections do not use this proxy.
- On the phone, use a system-wide VPN. Telegram's built-in proxy only covers chats; the Mini App
  page is loaded by the phone's normal network. Without a VPN the tunnel address may be blocked and
  the app stays blank.
- Use localhost.run (what the script uses). Tunnels that show a "visit this site?" warning page
  (pinggy, serveo free plans) reload the page and drop Telegram's login data, so the app says it must
  be opened inside Telegram. Cloudflare quick tunnels may be blocked entirely.

To see what the app requests, start the bot with `LOG_LEVEL=debug`. Every request is logged with
its status, and rejected logins are logged with the reason (`init data missing`,
`init data signature mismatch`, `init data expired`, `init data malformed`).

---

## 6. Build

```bash
make build-all
```

This runs `npm run build` in `web/` (output in `web/dist`) and `go build` (output in `bin/taskbot`).

For a server, build a static Linux binary (works on any Ubuntu without extra libraries):

```bash
make web-build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/taskbot ./cmd/bot
```

The Go server reads `web/dist` from disk (`WEBAPP_STATIC_DIR`), so a frontend change only needs
`make web-build` and copying `web/dist`; the binary does not change.

---

## 7. Run it on a server (Ubuntu)

The target: one Ubuntu server running one process (bot, scheduler, outbox, Mini App) with HTTPS.
There are two ways to get HTTPS:

| | No domain, no nginx (recommended to start) | Your own domain behind Caddy |
| --- | --- | --- |
| Address | `https://5-6-7-8.sslip.io` (from the server IP) | `https://app.example.com` |
| HTTPS | The program gets and renews a Let's Encrypt certificate itself | Caddy does it |
| Extra software | None | Caddy |
| Setting | `WEBAPP_DOMAIN` | `WEBAPP_ADDR` + `WEBAPP_URL` |

[sslip.io](https://sslip.io) is a free DNS service: `5-6-7-8.sslip.io` always points at `5.6.7.8`, so
there is nothing to register. The certificate is a normal Let's Encrypt certificate.

### 7.1 Before you start

- An Ubuntu 22.04 or 24.04 server **outside Iran** (it must reach `api.telegram.org` and
  Let's Encrypt), with a public IPv4 address.
- Ports **80 and 443** open in the provider's firewall or security group.
- A MongoDB database (MongoDB Atlas, or MongoDB on the server) reachable from the server.
- The bot token. **Stop every other copy of this bot** (for example on your laptop) first: Telegram
  allows one running copy per token.

### 7.2 Quick path: package and install script (no domain)

On your machine, in the repository:

```bash
make package
scp dist/taskbot-linux-amd64.tar.gz root@SERVER_IP:/root/
```

On the server:

```bash
cd /root
tar xzf taskbot-linux-amd64.tar.gz
cd taskbot
sudo ./install.sh
```

The script:

1. Creates a `taskbot` system user and installs everything in `/opt/taskbot`.
2. On the first run, asks for the bot token, the MongoDB URI and the database name (typed input is
   hidden) and writes `/opt/taskbot/.env` with permissions 600.
3. Detects the server's public IP and sets `WEBAPP_DOMAIN=<ip-with-dashes>.sslip.io`
   (use `DOMAIN=app.example.com sudo ./install.sh` for your own domain instead).
4. Opens ports 80 and 443 in `ufw` if `ufw` is active.
5. Installs and starts the systemd service, shows the last log lines, and checks HTTPS.

At the end it prints the Mini App address. On startup the bot points its menu button there, so the
app opens from **داشبورد** in Telegram right away. The first HTTPS request can take about 10 seconds
while the certificate is issued; it is stored in `/opt/taskbot/certs` and renewed automatically.

For an existing installation, see [Updating](#77-updating).
The settings and certificates are kept; the service restarts gracefully.

The server needs no Go, Node or nginx.

### 7.3 Manual setup (what the script does)

If you prefer to do it by hand:

```bash
# on your machine
make package
scp dist/taskbot-linux-amd64.tar.gz root@SERVER_IP:/root/

# on the server
tar xzf taskbot-linux-amd64.tar.gz
sudo useradd --system --home /opt/taskbot --shell /usr/sbin/nologin taskbot
sudo mkdir -p /opt/taskbot/certs
sudo cp -r taskbot/taskbot taskbot/configs taskbot/locales taskbot/web /opt/taskbot/
sudo nano /opt/taskbot/.env
```

`/opt/taskbot/.env`:

```
TELEGRAM_BOT_TOKEN=123456:ABC...
MONGO_URI=mongodb+srv://user:password@cluster.example.mongodb.net/?retryWrites=true&w=majority
MONGO_DB=taskbot
LOG_LEVEL=info
HEALTH_ADDR=127.0.0.1:8080
WEBAPP_DOMAIN=5-6-7-8.sslip.io
```

Replace `5-6-7-8` with the server IP written with dashes (`curl -4 ifconfig.me` shows it). Never set
`WEBAPP_DEV_USER_ID` on a server. Then:

```bash
sudo chown -R taskbot:taskbot /opt/taskbot
sudo chmod 600 /opt/taskbot/.env
sudo cp taskbot/taskbot.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now taskbot
sudo journalctl -u taskbot -f
```

The log should show `mongo ready`, `telegram ready`, `leader lock acquired`,
`mini app server (https, automatic certificate)` and `bot started`. The unit grants only the right to
listen on ports below 1024 (`CAP_NET_BIND_SERVICE`), so the program does not run as root.

### 7.4 With your own domain and Caddy instead

Use this if you already run a web server on 80/443 or prefer a reverse proxy.

1. Create a DNS `A` record for `app.example.com` pointing at the server.
2. In `/opt/taskbot/.env` use, instead of `WEBAPP_DOMAIN`:
   ```
   WEBAPP_ADDR=127.0.0.1:8081
   WEBAPP_URL=https://app.example.com
   ```
3. Install Caddy:
   ```bash
   sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
   curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
   curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
   sudo apt update && sudo apt install -y caddy
   ```
4. Put this in `/etc/caddy/Caddyfile` (same as `deployments/Caddyfile`) and run `sudo systemctl reload caddy`:
   ```
   app.example.com {
   	encode zstd gzip
   	reverse_proxy 127.0.0.1:8081
   }
   ```
5. Restart the bot: `sudo systemctl restart taskbot`.

### 7.5 Connect the bot

On startup the bot sets its menu button to the Mini App address, so nothing else is required.
Optionally, in @BotFather:

- `/mybots` → your bot → Bot Settings → Menu Button, to change the label.
- `/newapp`, to register a named Mini App and get a `t.me/<bot>/<app>` link to share.

### 7.6 Check that it works

On the server:

```bash
curl -s http://127.0.0.1:8080/healthz              # {"leader":true,"mongo":"ok",...}
curl -s https://5-6-7-8.sslip.io/api/healthz       # {"status":"ok"}
curl -s https://5-6-7-8.sslip.io/api/v1/me         # {"error":{"code":"unauthorized"}}  (correct outside Telegram)
```

In Telegram: open the bot, tap **داشبورد**, and the app should open on the Today screen. Users in
Iran need a system-wide VPN to open it, as for any site outside Iran.

### 7.7 Updating

For the packaged Ubuntu installation, deployment needs an SSH login with permission to upload the
archive, plus an operator who can run the packaged installer with `sudo`. The installer updates
`/opt/taskbot` and `taskbot.service`. Use the existing SSH key or agent for authentication. The bot
token and database URI are already read from `/opt/taskbot/.env` on the server.

Build the package locally so it includes both the Go binary and the Mini App assets. The package
targets Linux `amd64`. Confirm the server architecture with `uname -m` before using it.

```bash
make package
scp dist/taskbot-linux-amd64.tar.gz DEPLOY_USER@SERVER:~/
ssh DEPLOY_USER@SERVER
```

On the server, keep a rollback copy of the deployed files and unit, then unpack and install the new release.

```bash
backup="/var/backups/taskbot-$(date +%Y%m%d-%H%M%S).tar.gz"
sudo tar -czf "$backup" -C / opt/taskbot/taskbot opt/taskbot/configs \
  opt/taskbot/locales opt/taskbot/web/dist etc/systemd/system/taskbot.service
release=$(mktemp -d)
tar -xzf "$HOME/taskbot-linux-amd64.tar.gz" -C "$release"
sudo "$release/taskbot/install.sh"
sudo systemctl is-active taskbot
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS https://APP_HOST/api/healthz
```

Use the configured addresses if they differ. Check `leader: true` and `mongo: "ok"` in the local
health response, then open the dashboard in Telegram. The installer replaces the packaged configs,
locales and frontend and retains the existing `.env` and certificate directory. If this server uses
Docker or a custom deployment, use that deployment's update path.

A restart is graceful: in-flight updates finish and the outgoing message queue is flushed. Frontend
files have content hashes in their names, so users get the new version the next time they open the
app.

### 7.8 Docker instead of systemd

`deployments/Dockerfile` builds the frontend and the binary into one image, and
`deployments/docker-compose.yml` runs it (optionally with a local MongoDB). The Mini App is published
on `127.0.0.1:8081`; put Caddy in front of it the same way.

```bash
cd deployments
docker compose up -d --build
```

### 7.9 Hosting the frontend separately (later)

The frontend does not depend on being served by Go. To host it elsewhere:

1. Build it with the API's address: `VITE_API_BASE=https://api.example.com npm run build`.
2. Set `WEBAPP_CORS_ORIGINS=https://app.example.com` on the Go side.
3. Point `WEBAPP_URL` at the frontend's address.

---

## 8. Configuration

Environment variables (they override `configs/defaults.yaml`):

| Variable | Default | Purpose |
| --- | --- | --- |
| `WEBAPP_DOMAIN` | empty | Built-in HTTPS for this name, e.g. `5-6-7-8.sslip.io`; the program gets its own certificate |
| `WEBAPP_HTTPS_ADDR` | `:443` | Where built-in HTTPS listens |
| `WEBAPP_HTTP_ADDR` | `:80` | Answers Let's Encrypt's challenge and redirects to HTTPS; empty to skip |
| `WEBAPP_CERT_DIR` | `certs` | Where certificates are stored (relative to the working directory) |
| `WEBAPP_ACME_EMAIL` | empty | Optional e-mail for certificate notices |
| `WEBAPP_ADDR` | empty | Plain HTTP listen address for a reverse proxy, e.g. `127.0.0.1:8081` |
| `WEBAPP_URL` | `https://` + domain | Public HTTPS address. The bot's menu button opens it on startup |
| `WEBAPP_MENU_TEXT` | `داشبورد` | Label of that menu button |
| `WEBAPP_STATIC_DIR` | `web/dist` | Built frontend directory |
| `WEBAPP_CORS_ORIGINS` | empty | Allowed origins for a separately hosted frontend, comma separated |
| `WEBAPP_DEV_USER_ID` | empty | Development only: treat requests without login data as this user |
| `LOG_LEVEL` | `info` | `debug` also logs every Mini App request and the reason for rejected logins |
| `HTTPS_PROXY` | empty | Standard Go proxy variable; the bot uses it to reach `api.telegram.org` |
| `VITE_API_BASE` | empty | Build time: API origin when the frontend is not served by Go |

In `configs/defaults.yaml`, `webapp.auth_max_age` (default `24h`) sets how old Telegram login data may
be. After that the app asks the user to reopen it.

---

## 9. API

All endpoints are under `/api/v1`, use JSON, and need `Authorization: tma <initData>`.
Errors look like `{"error":{"code":"window_closed"}}`. The codes are the bot's own domain errors plus
`unauthorized`, `auth_expired`, `rate_limited`, `bad_request`, `bad_range`, `too_large` and `internal`.
TypeScript types for every response are in `web/src/api/types.ts`.

| Method and path | What it does (use case) |
| --- | --- |
| `GET /me` | User, teams, limits (`membership.MyTeams`) |
| `GET /teams/{team}/today` | Own day: plan, time window, carry-over candidates (`dailycycle.State`, `CarryTasks`) |
| `POST /teams/{team}/plan/tasks` | Add or replace tasks; one per line, `!` marks important (`dailycycle.SubmitTasks`) |
| `POST /teams/{team}/plan/carry` | Add the previous day's unfinished tasks |
| `POST /teams/{team}/plans/{date}/tasks/{id}/progress` | Progress percent (`checkin.SetProgress`) |
| `POST /teams/{team}/plans/{date}/tasks/{id}/status` | Done, partly done, or not done with a reason (`dailycycle.SetFinal`) |
| `POST /teams/{team}/plans/{date}/report` | Evening report (`dailycycle.SubmitReport`) |
| `POST /teams/{team}/plans/{date}/stuck` | "I'm stuck"; alerts the owner (`checkin.Stuck`) |
| `GET /teams/{team}/history?from=&to=` | Own days, up to 93 at once (`overview.History`) |
| `GET /teams/{team}/week?date=` | Own weekly figures, read-only (`reporting.Preview`) |
| `GET /teams/{team}/pulse` | Anonymous team total for today (`overview.TeamPulse`) |
| `GET /teams/{team}/leaves` | Own upcoming leave and days that can be booked |
| `POST /teams/{team}/leaves` | Book leave (`leave.Request`) |
| `POST /teams/{team}/leaves/{date}/cancel` | Cancel own leave (`leave.Cancel`) |
| `PUT /teams/{team}/profile` | Display name (`membership.SetDisplayName`) |
| `GET /teams/{team}/admin/today` | Owner: every member's day (`dailycycle.TodayView`) |
| `GET /teams/{team}/admin/week?date=` | Owner: team and member weekly figures, in joining order |
| `GET /teams/{team}/admin/members` | Owner: members |
| `GET /teams/{team}/admin/leaves` | Owner: upcoming leave of the team |
| `POST /teams/{team}/admin/leaves/{member}/{date}/decide` | Owner: approve or decline leave (`leave.Decide`) |
| `POST /teams/{team}/admin/members/{member}/remind` | Owner: remind a member (`dailycycle.ManualRemind`) |
| `POST /teams/{team}/admin/plans/{member}/{date}/tasks/{id}/note` | Owner: note on a task (`dailycycle.OwnerNote`) |

Board:

| Method and path | What it does (use case) |
| --- | --- |
| `GET /teams/{team}/board` | Open tasks and those finished in the last two weeks, members, whether the caller manages the board |
| `GET /teams/{team}/points` | The caller's combined total, `boardTotal` and `weekBoardTotal`, plus Board points for the current and previous two-week periods and the dates of the current period |
| `POST /teams/{team}/items` | Owner: create (`backlog.Create`) |
| `PUT /teams/{team}/items/{id}` | Owner: edit fields and assignee (`backlog.Update`, `Assign`) |
| `POST /teams/{team}/items/{id}/assign` | Owner: assign, or `""` to open it (`backlog.Assign`) |
| `POST /teams/{team}/items/{id}/pick` | Take an open task (`backlog.Pick`, atomic) |
| `POST /teams/{team}/items/{id}/release` | Give it back (`backlog.Release`) |
| `POST /teams/{team}/items/{id}/move` | `{"status": "todo" \| "doing" \| "review" \| "done"}` (`backlog.Move`) |
| `POST /teams/{team}/items/{id}/check` | `{"index": 0, "done": true}` checklist line (`backlog.Check`) |
| `POST /teams/{team}/items/{id}/award` | Owner approval with `{"auto": true}` (`backlog.Approve`). Existing clients can send `{"points": 7}` for done work, from 0 to the task's value (`backlog.Award`). |
| `POST /teams/{team}/items/{id}/archive` | Owner: remove from the board (`backlog.Archive`) |
| `POST /teams/{team}/plan/items` | `{"itemIds": [...]}` add own tasks to today's plan (`backlog.PlanTasks` + `dailycycle.SubmitTasks`) |

Every regular board write answers with the whole board.

| Team week route | What it does |
| --- | --- |
| `GET /teams/{team}/week-board?date=YYYY-MM-DD` | Reads the week containing that date. Omit the date for the current week. |
| `GET /teams/{team}/week-board/template` | Reads the recurring template (owner). |
| `PUT /teams/{team}/week-board/template` | Saves `revision` and `goals` (owner). |
| `POST /teams/{team}/week-board/{date}/work` | Creates, submits, approves or returns a task for the current week. Approval and return use the board `revision`. |

`GET /api/healthz` (no login) answers `{"status":"ok"}`.

---

## 10. Tests

```bash
go test ./...          # everything, including the API tests
make web-typecheck     # TypeScript
make web-test          # frontend unit tests (Vitest; needs Node.js, not Bun)
```

- `test/api` runs the API on the fully wired bot (in-memory store, fake clock, fake Telegram):
  login checks (missing, forged, expired), permissions including cross-team attempts, a full member
  day (plan, progress, outcomes, owner note, "I'm stuck", evening report, carry-over, history, week),
  leave approval, owner tools, static files and gzip.
- `internal/transport/httpapi` has unit tests for login data validation and the rate limit.
- `web/src/lib/dates.test.ts` checks Jalali months and the Saturday-based team week;
  `web/src/i18n/i18n.test.ts` checks that every language has the same keys and placeholders.

---

## 11. Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| The bot exits with `telegram init: … context deadline exceeded` | The machine cannot reach `api.telegram.org`. Use a proxy (`HTTPS_PROXY`), see section 5C. |
| `Too Many Requests: retry after N` at startup | Another copy of the bot is using the same token, or it was restarted many times quickly. Stop the other copy, wait a minute, start once. |
| Log repeats `another instance holds the leader lock; waiting` | Another copy is running, or the previous one was killed without a clean shutdown. It takes over within about 30 seconds once the other copy is gone. |
| The app shows **"باید از داخل تلگرام باز شود"** inside Telegram | Telegram's login data did not arrive. Usually a tunnel warning page dropped it (use localhost.run or a real domain). With `LOG_LEVEL=debug` the log says `api auth rejected … reason: init data missing`. |
| The app shows **"نشست منقضی شده"** (session expired) | The app was open longer than `auth_max_age`. Close and reopen it. |
| White screen on the phone and no request in the log | The phone cannot reach the address. Turn on a system-wide VPN, or check DNS and Caddy. |
| White screen and requests in the log | Look for the error text on the screen; the app prints crashes instead of a blank page. |
| "no tunnel" | localhost.run changed the address. `scripts/dev-tunnel.sh` updates the menu button within about 10 seconds; close and reopen the chat. |
| Very slow first load on a tunnel | Free tunnels limit bandwidth. On a real server with Caddy this does not happen. |
| "You're not in a team yet" | Expected for a new user. Send `/start` in the bot and create or join a team. |
| HTTPS check fails right after install | Ports 80/443 must be open in the provider's firewall too, and nothing else may use them (`sudo ss -ltnp | grep -E ':(80|443) '`). The log says why the certificate failed. |
| Menu button missing | `WEBAPP_URL` was not set (or the tunnel script is not running). Set it in @BotFather as a fallback. |

---

## 12. Limitations

- Team settings (schedule, approval options, off days), creating teams and approving join requests are
  only in the bot.
- Notification preferences are fixed by the team schedule; the app shows them but does not change them.
- Attachments sent with evening reports in the bot are counted but not displayed.
- The free tunnels in section 5C are for testing only; use a domain and Caddy for real use.
