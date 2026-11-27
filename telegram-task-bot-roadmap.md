# Telegram Task Manager Bot Roadmap

Nov 18, 2026 · @Arya

## 1. Product summary

A Telegram bot automates a team's daily routine: each person shares a plan in the morning, reports progress during the day, and records outcomes at night. Without manual follow-up, the team owner receives two daily summaries (morning and evening), both privately and in the team group.

**Primary goal:** Responding to the bot should take less than 30 seconds. Use buttons instead of typing wherever possible.

### Roles

| Role | Who | What they can do |
| --- | --- | --- |
| Team creator (called the owner here) | Person who creates the team | Create a team, get an invite key, connect a group, set times, remove members, receive private reports |
| Team member | Anyone who joins with the key | Submit morning tasks, respond to check-ins, submit evening results, request leave |

The owner can also participate as an active member and submit tasks. Ask about this once during team creation.

## 2. User journeys

### A. Owner: create a team (target: under 2 minutes)

1. The user sends `/start`. The bot offers two buttons: "Create a new team" and "Join a team with a key."
2. After "Create a new team," the bot asks for a team name (3–40 characters), then shows a preview with "Confirm" and "Change" buttons.
3. The bot asks, "Will you also submit tasks every day?" ("Yes" / "I only want reports").
4. Workdays and times are set through Telegram keyboards with suggested choices (see section D). Defaults: Saturday–Wednesday, 09:00 / 12:30 / 21:00 / 22:30, Tehran time. A "These defaults work" button accepts them all at once. Do not force users to configure them.
5. The bot provides three things together:
   - A short, readable invite key, such as `MEPH-7K2Q`, without ambiguous characters such as O/0 and I/1
   - A direct invite link (`t.me/<bot>?start=MEPH-7K2Q`) so members can join in one click
   - A "Forward invitation" button that prepares a message for members
6. The bot immediately starts the group connection step below.

### B. Connect a reporting group

1. The bot offers an "Add me to a group" button using Telegram's group picker (`startgroup` link). The owner only has to select the group.
2. Once added, the bot privately asks the owner, "Connect group X to team Y?" with a confirmation button. Only the team owner may confirm.
3. The bot sends a short test message in the group ("Reports for team Y will appear here") so the owner can verify the connection.
4. If the owner skips this step, the team still works, but reports go only to their private chat. The morning report includes a small "Reporting group not connected" reminder, at most three times.

### C. Member: join a team

1. The member opens the invite link (or sends `/start` and enters the key).
2. The bot shows the team name, asks "Join team Y?", and requests a display name, defaulting to the Telegram name.
3. The owner may optionally enable manual member approval. In that mode, an accept/reject request goes to the owner's private chat.
4. The bot explains the routine in one short message: "I'll ask for your plan at 9 AM and your results at 9 PM each day."
5. If a member joins after 10:30, their daily cycle begins the next day; tell them so.

### D. Configure workdays and times

All choices use Telegram **Reply Keyboards** (buttons at the bottom of the screen), so the owner need not type. They can later change these settings from the "Settings" menu.

**Workdays:**

| Button | Result |
| --- | --- |
| Saturday–Wednesday | 5 days (default) |
| Saturday–Thursday | 6 days |
| Every day | 7 days |
| Choose manually | Open a seven-day keyboard; tapping a day toggles its ✅ mark, then tap "Confirm" |

**Times:** Each event has a keyboard of suggested times plus a "Custom time" button (input such as 09:45; accept Persian and English digits).

| Event | Suggested options |
| --- | --- |
| Morning plan request | 08:00 · 08:30 · 09:00 · 09:30 · 10:00 |
| Plan deadline | 10:00 · 10:30 · 11:00 · 12:00 · 12:30 |
| Check-ins | Every 3 hours · Every 5 hours · Once at noon · None |
| Evening report opens | 18:00 · 19:00 · 20:00 · 21:00 |
| Evening summary | 19:00 · 20:00 · 21:00 · 22:00 · 22:30 |

**Validation:** Keep the order morning request < deadline < evening report opening < summary, and leave at least one hour between the deadline and summary. If a choice breaks the order, briefly explain why and show only valid options again. Automatically remind non-respondents 30 minutes before the deadline and the summary.

Read all options and defaults from the configuration file, not from hardcoded values.

## 3. Daily cycle

Times use Tehran time and can be configured per team. Items marked "new" are proposed user experience improvements.

| Time | Event | Audience |
| --- | --- | --- |
| 09:00 | "What's your plan today?" with "Carry over yesterday's unfinished tasks" and "I'm on leave today" buttons | All members (private chat) |
| 10:00 (new) | Gentle reminder: "You have 30 minutes left" | Only members who have not submitted |
| 10:30 | Plan window closes; send "Today's team plan" | Group and owner's private chat |
| 15:30 | First check-in: "How are tasks going?" with progress buttons for each task | Members with tasks |
| 20:30 | Second check-in (see open decisions) | Members with tasks |
| 21:00 | Evening reporting opens; bot sends each member's morning task list with buttons | Members with tasks |
| 22:00 (new) | Reminder: "Half an hour until the summary" | Only members who have not reported |
| 22:30 | Daily summary: done / partial / not done / no report | Group and owner's private chat |

### Timing rules

- Tasks submitted after 10:30 are still recorded with a "Late" label and announced in a short follow-up group message. A few minutes of delay should not erase someone's entire day.
- Evening reports are accepted through 22:30. After that, they may still be recorded as "Late" until 09:00 the next morning.
- Members who finish before 21:00 can mark tasks "Done" immediately, reducing evening reporting work.
- A member who submitted no morning tasks receives no check-in or evening report prompt.
- No messages are sent on team days off (Thursday and Friday by default). The owner can also mark a particular date as a day off.

## 4. User experience improvements

### Morning task submission

- A member sends one message with **one task per line**. The bot turns it into a numbered list and previews it with "Save," "Edit," and "Add item" buttons. The structured list enables button-based evening reporting.
- Accept voice messages later (phase 4: speech to text); voice notes are common among Iranian teams.
- Optional priority: mark a task as important if its line starts with `!`. Do not require this.
- Carry over yesterday's unfinished tasks with one button.

### Midday check-in

- Instead of an open-ended progress question, offer 0% / 50% / 90% / ✅ buttons for each task. A separate "I'm stuck" button immediately alerts the owner.
- Do not post check-in results to the group; send only "I'm stuck" alerts privately to the owner. This keeps the group quiet.
- Do not chase members who ignore a check-in. It should not feel like an interrogation.

### Evening report

- Send the morning task list again, with ✅ Done / ◑ Partial / ❌ Not done for each task. Default to the status from the latest check-in.
- After the buttons, ask an optional "Anything to add?" question (text, photo, or file as work evidence), with a "No, finish" button.
- For unfinished tasks, ask for a brief reason: dependency / insufficient time / changed priority / other. This is more useful to the owner than "Not done" alone.

### Group messages

- Send one compact message per report, rather than one per member.
- If the bot has pin permission, pin the daily plan and edit it when late plans arrive instead of sending a new message.
- Start the evening report with numbers (for example, "23 of 31 tasks done, 74%"), followed by member details.
- Keep the group tone encouraging. Show negative details, such as reasons for unfinished tasks, only to the owner privately. This avoids public blame and encourages honest reports.

### Owner tools

- A persistent bottom keyboard: Today's status / Members / Settings / Invite key.
- "Today's status" shows who has submitted and who has not, with a "Remind this person" button.
- A Wednesday evening weekly report with completion rates, punctuality, and common reasons for unfinished work.
- Let the owner react to or leave a note on a member's task from the report, and deliver it to that member.

### General principles

- Correct Solar Hijri dates, Persian digits, and right-to-left text in the bot's Persian interface.
- A user may join multiple teams; show the team name at the top of every message in that case.
- Always offer "Back" or "Cancel" so users cannot get stuck in a step.
- Keep bot messages to at most four lines of text before the buttons.

### Weekly reports and statistics

**When:** Immediately after the summary on the week's last workday (Wednesday 22:45 by default), configurable by the owner. Also available at any time through a "This week's report" button.

**Three versions of one report:**

| Audience | Content |
| --- | --- |
| Team group | Team totals, comparison with the previous week, and positive highlights (most punctual member, team's best day) |
| Owner's private chat | Per-member statistics, common reasons tasks were not done, tasks carried over repeatedly |
| Each member's private chat | Only their own statistics and comparison with their previous week |

**Metrics:**

- Completion rate: completed tasks out of all tasks, counting partial tasks as half, with ▲▼ change from the previous week
- Task counts: submitted / done / partial / not done
- Punctuality: percentage of days with on-time morning plans and evening reports
- Streak: consecutive days of on-time reporting
- Leave days per person
- Most common reason for unfinished tasks (owner only)
- Stuck tasks: tasks carried forward for three or more days (owner only)

**Calculation rules:** Exclude leave days and days off from all statistics. Do not rank members who were on leave all week. Count members who joined midweek starting on their join date.

**Presentation:** Use readable text bars in Telegram (such as ▰▰▰▰▰▰▰▱▱▱ 74%) without relying on images. Visual charts and monthly reports are planned for phase 4.

**Example group report:**

> 📊 Week of 22–27 Aban — Team Mephist. Completion: ▰▰▰▰▰▰▰▱▱▱ 74% (▲ 6% from last week). 118 tasks submitted · 87 done · 12 partial · 19 not done. On-time reports: 91%. 🏅 Most punctual: Sara (5 of 5 days). 🔥 Best team day: Monday (88%).

### Leave

A member taps "🏖 Leave" in the persistent menu (also available in the 09:00 message):

1. **Which day?** Buttons for "Today" and "Tomorrow," followed by next week's workdays with Solar Hijri dates (for example, "Saturday, 30 Aban"). Several days can be selected, and "Next week" allows dates up to 14 days ahead.
2. **Full or half day?** Full-day leave stops all messages that day; a half day only adds a label, and the morning plan is still requested.
3. **Optional note:** Visible only to the owner. Also offer "No note."
4. **Confirmation:** Show a summary with a "Submit" button.

**After submission:**

- Notify the owner privately. Their setting determines whether they merely receive notice (default) or must approve the request with Accept / Reject buttons. Inform the member of the outcome.
- On a full leave day, send the member no prompts, check-ins, or reminders.
- Show "🏖 On leave" in group reports instead of "No report," and exclude the day from weekly statistics.
- At 09:00 Saturday, send the owner a weekly leave summary ("This week: Sara on Monday; Mehdi half day on Wednesday").

**Manage and cancel:** "My leave" lists future leave entries and lets a member cancel any of them. If today's leave is canceled after 09:00, immediately request today's plan.

**Same-day leave after task submission:** If a member requests leave after submitting today's plan, ask whether to carry open tasks to the next workday or cancel them.

**Example message:**

> 🏖 Which day would you like off? [Today] [Tomorrow] [Saturday, 30 Aban] [Sunday, 1 Azar] [Monday, 2 Azar] … [Next week ⬅️] [✅ Continue]

## 5. Sample messages

Tone: friendly and brief, rather than formal. These are suggested messages.

**09:00 — task request**

> Good morning, Arya ☀️ Wednesday, 27 Aban. Send today's plan, one task per line. You have until 10:30. [↩️ 2 unfinished tasks from yesterday] [🏖 I'm on leave today]

**Preview after submission**

> Save these 3 tasks? 1. Design the landing page 2. Meet the client ⭐ 3. Finish the monthly report [✅ Save] [✏️ Edit] [➕ Add]

**10:30 — group**

> 📋 Today's plan for Team Mephist — 27 Aban. 6 of 7 members submitted a plan · 1 member on leave. 👤 Sara: 1. … 2. … 👤 Mehdi: 1. …

**15:30 — check-in**

> How are tasks going? [👌 All on track] [📊 Update each task] [🚧 I'm stuck]

**22:30 — group**

> 🌙 Daily summary — 23 of 31 tasks done (74%). Sara ✅✅✅ · Mehdi ✅◑ · Negin ✅❌ · Ali — no report. [Full details] (owner's private chat only)

## 6. Edge cases and errors

| Situation | Bot behavior |
| --- | --- |
| Invalid invite key | "Key not found; please check it and try again" plus a rate limit (for example, five attempts per hour) |
| Invite key is exposed | Owner rotates the key; the old key stops working, but existing members remain |
| Member blocks the bot | Bot cannot send messages; show "Access lost" in the owner's report |
| Bot is removed from the group or loses send permission | Immediately notify the owner privately and send reports only there until the group is reconnected |
| Group migrates to a supergroup (ID changes) | Automatically save the new group ID |
| Owner wants to leave | Transfer ownership to a member with confirmation from both parties |
| Member wants to leave | Provide a "Leave team" button with confirmation and notify the owner |
| Member edits morning tasks | Allow freely until 10:30; afterward allow additions labeled "Added during the day" |
| Server was offline at a scheduled time | Catch up on unfinished jobs after restart without sending any message twice |
| Large team (50+ members) | Compact group report with a "Details" button; respect Telegram's 4,096-character message limit |
| Member has not started the bot | Telegram bots cannot initiate private conversations, so joining requires the invite link or key in a private chat |

## 7. Data model (language independent)

| Entity | Main fields |
| --- | --- |
| User | Telegram ID, display name, access status (active/blocked) |
| Team | Name, owner, invite key, group ID, time zone, times, workdays, manual member approval (yes/no) |
| Membership | User, team, role, join date, active/inactive |
| Daily plan | Membership, date, status (submitted / late / missing / on leave), submission time |
| Task | Daily plan, text, importance, progress percentage, final status, reason, note, source (new / carried over) |
| Scheduled event | Team, type (request/reminder/summary/check-in), date, completed/not completed |
| Report message | Team, date, message ID in group (for later edits) |
| Leave | Membership, date, full/half day, note, status (submitted / approved / rejected / canceled) |
| Weekly summary | Team, member, week, calculated metrics (stored for quick comparison and to preserve results if source data later changes) |

Two technical principles apply regardless of the implementation language:

- **Per-team scheduling:** Each team has its own times and time zone, so a minute loop asking "Which teams have work due now?" is safer than one fixed cron schedule.
- **At-most-once dispatch:** Record each event before sending so a server restart does not resend it. Handle Telegram's approximate rate limits (30 messages per second overall and 20 per minute per group) with a sending queue; 09:00 arrives simultaneously for all teams.

## 8. Roadmap: one phase, five stages

All features in this document are built in one phase. Each stage has a testable deliverable that the next stage builds on.

### Stage 1 — Foundation

- Go project skeleton following section 10; load configuration from files and environment variables with startup validation
- MongoDB connection and automatic index creation
- Long polling, update router, worker pool, middleware (recovery, logging, user loading)
- Persian localization file, Solar Hijri date and Persian digit utilities, conversation state machine (FSM)
- Docker and Docker Compose, graceful shutdown
- **Deliverable:** Bot starts and responds to `/start` with the main menu.

### Stage 2 — Teams and members

- Team creation; keyboard-based workday and time configuration (section 2D)
- Invite key and link, member joining, multiple-team membership
- Group connection with owner confirmation and a test message
- Owner menu: members, removal, key rotation, settings, ownership transfer
- **Deliverable:** A real team can be created, connected to a group, and joined by members.

### Stage 3 — Daily cycle

- Per-team scheduler and rate-controlled sending queue
- Morning request, one-task-per-line submission with preview, carryover of unfinished work, late submission
- Missing-plan reminders; daily plan in group and private chat (with pinning and message edits)
- Progress-button check-ins and "I'm stuck" alerts
- Button-based evening report with reasons and notes; daily summary
- Holidays and other non-workdays
- **Deliverable:** A full day runs without manual intervention.

### Stage 4 — Leave and weekly reports

- Leave for today, tomorrow, and the next week; full or half day; cancellation; optional owner approval; Saturday summary
- Aggregation-based statistics saved in weekly summaries
- Three versions of the weekly report (group, owner, member), also available on demand
- **Deliverable:** The first full week ends with an accurate report.

### Stage 5 — Reliability and release

- All section 6 edge cases (blocks, group removal, supergroups, duplicate sends, large teams)
- Unit tests with a fake clock, integration tests with real MongoDB, load tests with several hundred simulated teams
- Structured logs, health endpoint, error alerts
- Deploy and run with a real team for one workweek
- **Success criterion:** Over 80% of submissions on time, with no duplicate or missed messages.

**Later (outside this phase):** Visual charts and monthly reports, Excel export, voice messages, a Mini App, paid plans, and an English bot interface.

## 9. Open decisions

- **20:30 check-in:** "Every 5 hours" from 10:30 yields 15:30 and 20:30. The second check-in comes only half an hour before evening reporting and is nearly redundant. Proposal: one check-in at 15:30 (or two at 13:00 and 17:30), dropping 20:30.
- **End of workday:** If a team finishes at 18:00, a 21:00 report sends work messages during personal time. Keep 21:00 as the default but allow changes from stage 3?
- **Group visibility:** Should names of members who have not reported appear in the group or only in the owner's private chat? (Social pressure versus a safer environment.)
- **Member approval:** Default to open joining with a key or owner approval?
- **Key expiry:** Should keys remain valid indefinitely or expire after a time or usage limit?
- **Hosting:** A VPS outside Iran, or a server in Iran with a proxy? A domain and SSL are unnecessary (section 10).

## 10. Technical architecture

### Technology stack

| Component | Choice |
| --- | --- |
| Language | Go (1.23 or later) |
| Database | MongoDB with the official `go.mongodb.org/mongo-driver/v2` driver |
| Telegram connection | Long polling (`getUpdates`) through `github.com/go-telegram/bot`, behind an interface |
| Solar Hijri calendar | `github.com/yaa110/go-persian-calendar` |
| Configuration | YAML file and environment variables (`caarlos0/env`) |
| Validation | `go-playground/validator` |
| Logging | `log/slog` (JSON) |

**Why these libraries:**

- **Official MongoDB driver:** Maintained by MongoDB, stable, and without an extra abstraction layer. Models are Go structs with `bson` tags; validation uses validator and MongoDB's `$jsonSchema`; indexes and migrations are defined in code and applied at startup.
- **go-telegram/bot:** No secondary dependencies, support for the current Telegram API, long polling and webhooks, and proxy configuration through an HTTP client.
- **go-persian-calendar:** Accurate Solar Hijri conversion and weekday and month names.
- **slog:** Part of Go itself; structured logging without another library.
- Implement the remaining pieces (scheduler, sending queue, rate limiting, FSM) with Go's standard library to keep dependencies low.

### Directory structure

```
taskbot/
├── cmd/
│   └── bot/main.go              # Start the app
├── internal/
│   ├── app/                     # Dependency wiring, lifecycle, graceful shutdown
│   ├── config/                  # Load and validate configuration
│   ├── domain/                  # Entities and business rules, no external dependencies
│   │   ├── team/  member/  plan/  task/  leave/  stats/
│   ├── usecase/                 # Feature logic and repository interfaces
│   │   ├── onboarding/  membership/  settings/
│   │   ├── dailycycle/  checkin/  leave/  reporting/
│   ├── repository/mongo/        # Repository implementations, indexes.go, migrations/
│   ├── transport/telegram/
│   │   ├── poller/              # Long polling
│   │   ├── dispatcher/          # Distribute updates across workers
│   │   ├── router/  handlers/  middleware/
│   │   ├── keyboards/           # Build keyboards from config
│   │   ├── callbackdata/        # Compact encoding (64-byte limit)
│   │   └── fsm/                 # Conversation state, stored in MongoDB
│   ├── scheduler/               # Minute ticks, leader lock, idempotent runs
│   ├── outbox/                  # Sending queue, rate limits, retries
│   ├── render/                  # Message templates, Persian digits, Solar Hijri dates, progress bars
│   └── platform/                # Clock, logger, ID generation, i18n
├── locales/fa.yaml              # All Persian messages and button labels
├── configs/defaults.yaml        # Time and workday options, limits
├── deployments/                 # Dockerfile, docker-compose.yml
├── test/integration/
├── .env.example
└── Makefile
```

**Dependency rule:** transport ← usecase ← domain. The usecase layer knows only interfaces; MongoDB and Telegram stay at the edges. Switching to webhooks or another Telegram library later changes only transport.

### No hardcoded settings

- All messages live under keys in `locales/fa.yaml` (for example, `onboarding.ask_team_name`); no Persian message strings are embedded in application code.
- Suggested times, workday presets, default time zone, invite key length, maximum leave horizon, reminder lead time, sending rate limits, and worker counts live in `configs/defaults.yaml`, with environment overrides.
- Bot token and database URI come only from environment variables.
- Team settings live in the database; configuration values are defaults only for new teams.
- Always read time through the `Clock` interface; no direct `time.Now()` in business logic.

### Long polling, simply explained

Bots can receive Telegram messages in two ways. We use **long polling** because it needs no domain or SSL certificate.

- **Webhook (not used here):** Telegram sends each message to our server, like a postal worker delivering a letter. This requires a public address: a domain, an SSL certificate (Telegram sends only to HTTPS), and an open port.
- **Long polling (our choice):** The bot connects to Telegram and asks whether there are new messages. If not, Telegram holds the connection open for up to 50 seconds and responds as soon as one arrives; the bot then asks again. Because the connection starts from our side, no domain, SSL certificate, or open inbound port is needed.

| | Long polling | Webhook |
| --- | --- | --- |
| Domain and SSL | Not required | Required |
| Run on a laptop or simple server | Yes | No |
| Message delivery | Immediate (under one second) | Immediate |
| Multiple bot instances | Only one can receive updates | Multiple behind a load balancer |

One instance with parallel processing (below) is sufficient for thousands of teams. If a domain is added later, the Telegram connection is behind an interface, so changing `TELEGRAM_MODE=webhook` can switch the transport without changing bot logic.

### Run without a domain or SSL

- `docker compose up` starts one bot container and one MongoDB container.
- No inbound port is exposed to the internet. MongoDB is available only on the Docker network and is password protected.
- The server only needs to connect to `api.telegram.org`. Because Telegram is filtered in Iran, use a server outside Iran (an inexpensive VPS is enough) or a proxy. Read the HTTP or SOCKS5 proxy address from `TELEGRAM_PROXY_URL`.
- The same setup can run on a development laptop; use a separate bot and token for testing.
- Back up the database with a daily `mongodump` job to a separate volume.

### Long polling and parallel processing

- One goroutine calls `getUpdates` with a 50-second timeout and `allowed_updates` limited to `message`, `callback_query`, and `my_chat_member`.
- The dispatcher hashes each chat ID to one of N workers. Updates from one user stay in order while different users are processed in parallel. Each worker has a bounded queue for backpressure.
- Run every handler with a context and timeout; one user's panic must not stop others.
- **Important limit:** Telegram accepts only one `getUpdates` consumer per token. Therefore, run the poller on only one instance, guarded by a MongoDB leader lock. Keep the design ready to separate the poller and workers with a queue later, without changing business logic.

### Scheduler

- Instead of a cron job for each team, store its next event in `nextRunAt` (UTC). A minute ticker queries indexed teams with `nextRunAt <= now`, runs the event, and calculates the next time from team settings. Even with thousands of teams, this takes only one query per minute.
- First record each run in `job_runs` with a unique index on team, type, and date; restarting the server must not send duplicates.
- Run missed events after downtime if they are still useful; otherwise skip them (for example, a morning request after its deadline).

### Message sending (outbox)

- The scheduler enqueues messages instead of sending directly. A token bucket enforces the overall rate (about 25 messages per second), per-chat rate (one per second), and per-group rate (20 per minute); all values come from config.
- On error 429, wait for `retry_after`. On error 403, mark the member "Access lost" or tell the owner that the group connection failed.
- Store IDs of group report messages so they can be edited instead of sending new messages.

### MongoDB collections and indexes

| Collection | Indexes |
| --- | --- |
| users | `telegramId` (unique) |
| teams | `inviteKey` (unique), `groupChatId`, `nextRunAt` |
| memberships | `(teamId, userId)` (unique), `userId` |
| daily_plans (tasks embedded) | `(membershipId, date)` (unique), `(teamId, date)` |
| leaves | `(membershipId, date)` (unique), `(teamId, date)` |
| weekly_stats | `(teamId, weekStart, membershipId)` (unique) |
| job_runs | `(teamId, kind, date)` (unique), 90-day TTL |
| sessions (FSM state) | `userId`, TTL on `expireAt` |
| locks | `name` (unique), TTL |

- Store timestamps in UTC. Store work dates as `YYYY-MM-DD` strings in the team's time zone for simple queries without midnight ambiguity.
- Embed tasks in their daily plan document because their daily count is bounded; one query can then build a report.
- Update task status atomically (`$set` on an array element) instead of reading and rewriting the whole document.
- Calculate weekly statistics with an aggregation pipeline and store them in `weekly_stats`.
- Configure connection pool and timeouts through config.

### Code quality

- Generate invite keys with `crypto/rand` and limit key-entry attempts.
- Verify that the owner is an admin of the group before connecting it.
- Use typed domain errors and translate them into appropriate transport messages.
- Unit test use cases with in-memory repositories and a fake clock; use testcontainers for integration tests.
- Include `golangci-lint` and `go test -race` in the Makefile.
