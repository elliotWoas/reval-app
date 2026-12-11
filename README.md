# Telegram Task Manager Bot

A bot for a team's daily routine: morning plans, midday check-ins, evening reports, and daily and weekly summaries for the team owner and group.

The full plan is in [telegram-task-bot-roadmap.md](telegram-task-bot-roadmap.md). This repository implements all five stages.

## Run from the terminal

Requirements: Go 1.27 or later, a MongoDB database (such as MongoDB Atlas), and a bot token from @BotFather.

1. Copy `.env.example` to `.env` and set `TELEGRAM_BOT_TOKEN` and `MONGO_URI`.
2. Run the bot:

```powershell
go run ./cmd/bot
```

Or build an executable and keep it running:

```powershell
go build -o bin/taskbot.exe ./cmd/bot
.\bin\taskbot.exe
```

Ctrl+C shuts the bot down gracefully: in-flight work finishes and the sending queue drains.
Health endpoint: `http://127.0.0.1:8080/healthz`.

Docker is optional; see `deployments/Dockerfile` and `deployments/docker-compose.yml`.

## Configuration

- `configs/defaults.yaml`: default times and workdays, keyboard options, limits, and sending rates. Each team stores its own settings in the database after creation.
- `locales/fa.yaml`: all Persian messages and button labels. No Persian user-facing text is embedded in the application code.
- Environment variables: see `.env.example`. The bot token and database URI are read only from the environment.

## Tests

```powershell
go test ./...
```

- `test/sim`: end-to-end simulations with a fake clock and fake Telegram client, covering a full day, a full week with leave and weekly reports, owner tools, multiple teams, blocked users, group removal and supergroup migration, restart without duplicate messages, and a load test with 300 teams.
- `test/integration`: tests against a real MongoDB instance. Set `MONGO_TEST_URI` to run them; they create and remove a temporary database. Without it, they are skipped.
- `go test -race ./...` requires cgo (a C compiler).

## Architecture

```
cmd/bot                 Entry point; loads .env and configuration
internal/domain         Entities and rules (team, member, plan, task, leave, statistics)
internal/usecase        Feature logic and interfaces (ports)
internal/repository     MongoDB (primary) and in-memory (tests)
internal/transport      Telegram API, dispatcher, router, middleware, handlers, views, notifications, FSM
internal/scheduler      Minute ticks, once-only event runs (job_runs), missed-event recovery
internal/outbox         Durable sending queue, rate limits, retries, deduplication
internal/app            Wiring, leader lock, health, error alerts, graceful shutdown
internal/transport/httpapi  Mini App HTTP API, Telegram init data verification, static frontend
internal/usecase/overview   Read-only views for the Mini App (history, team pulse, leave lists)
cmd/devserver           Development-only API with in-memory sample data
web/                    Mini App frontend (React, Vite, TypeScript, Tailwind CSS, shadcn/ui conventions)
```

Dependency rule: transport ← usecase ← domain. Time is always read through `clock.Clock`.

## Telegram Mini App

The Mini App opens from the bot's dashboard button. It includes today's plan, the task board,
recurring team goals and their weekly rankings, reports, leave, and profile. The star on the Today
screen opens the member's points summary for the selected team. The bot and Mini App run in the same
Go process and share the database.

Run the bot, Mini App and a temporary HTTPS tunnel together with `make run-telegram`. For an existing
Ubuntu installation, see the [redeploy guide](docs/MINIAPP.md#77-updating) for SSH access, packaging and health checks.

Quick start without Telegram or MongoDB (sample data):

```bash
make dev-api        # terminal 1: sample API on 127.0.0.1:8081
make web-install    # terminal 2, once
make web-dev        # then open http://localhost:5173
```

**Full guide: [docs/MINIAPP.md](docs/MINIAPP.md)**. It covers how it works and how login is secured,
step-by-step local runs (sample data, real bot in a browser, real bot inside Telegram through a tunnel),
building, deploying on an Ubuntu server with HTTPS, configuration, the API, tests and troubleshooting.
