// Command devserver runs the Mini App API on an in-memory store with sample data created through
// the real use cases. It is for frontend development only: no Telegram, no MongoDB, nothing persists,
// and every request is trusted as the chosen user.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"
	_ "time/tzdata"

	"taskbot/internal/app"
	"taskbot/internal/config"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/platform/i18n"
	"taskbot/internal/repository/memory"
	"taskbot/internal/transport/telegram/notify"
	"taskbot/internal/transport/telegram/views"
	"taskbot/internal/usecase/membership"
	"taskbot/internal/usecase/onboarding"
)

const (
	ownerID int64 = 1001
	saraID  int64 = 1002
	rezaID  int64 = 1003
	minaID  int64 = 1004
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "listen address")
	as := flag.String("as", "owner", "act as: owner | member")
	cfgPath := flag.String("config", "configs/defaults.yaml", "defaults YAML")
	static := flag.String("static", "", "serve a built frontend from this directory (optional)")
	flag.Parse()

	raw, err := os.ReadFile(*cfgPath)
	must(err)
	cfg, err := config.Parse(raw, false)
	must(err)
	cfg.Telegram.Token, cfg.Mongo.URI = "dev", "mongodb://dev"
	cfg.WebApp.StaticDir = *static
	cfg.WebApp.DevUserID = ownerID
	if *as == "member" {
		cfg.WebApp.DevUserID = saraID
	}
	must(cfg.Validate())
	bundle, err := i18n.Load(cfg.App.LocalePath)
	must(err)

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	st := memory.New()
	clk := clock.NewFake(time.Now())
	n := notify.New(st, st, &views.V{T: bundle, Cfg: cfg, BotName: "devbot"}, clk, cfg)
	svc := app.NewServices(st, clk, cfg, n)
	must(seed(context.Background(), cfg, st, clk, svc))

	// keep the fake clock on wall time after seeding
	go func() {
		for range time.Tick(time.Second) {
			clk.Set(time.Now())
		}
	}()
	h := app.NewWebApp(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), clk, "devbot", svc)
	srv := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	log.Info("dev API (in-memory sample data, development only)", "addr", *addr, "as", *as, "user", cfg.WebApp.DevUserID)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		must(err)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// seed creates a team and replays the last two weeks through the use cases.
func seed(ctx context.Context, cfg *config.Config, st *memory.Store, clk *clock.Fake, svc *app.Services) error {
	now := time.Now()
	for _, u := range []member.User{{ID: ownerID, FirstName: "Keyhan"}, {ID: saraID, FirstName: "Sara"}, {ID: rezaID, FirstName: "Reza"}, {ID: minaID, FirstName: "Mina"}} {
		u.CreatedAt, u.SeenAt = now, now
		if err := st.UpsertUser(ctx, &u); err != nil {
			return err
		}
	}
	// start 15 days ago so the history has data
	clk.Set(now.AddDate(0, 0, -15))
	t, _, err := svc.Onboarding.CreateTeam(ctx, onboarding.Input{
		OwnerID: ownerID, OwnerName: "کیهان", Name: "تیم محصول", Participates: true, Schedule: onboarding.DefaultSchedule(cfg),
	})
	if err != nil {
		return err
	}
	names := map[int64]string{saraID: "سارا", rezaID: "رضا", minaID: "مینا"}
	for _, id := range []int64{saraID, rezaID, minaID} {
		if _, err := svc.Members.Join(ctx, id, t.ID, names[id]); err != nil {
			return err
		}
	}
	work := [][]string{
		{"بررسی طراحی صفحه ورود", "!رفع باگ همگام‌سازی", "نوشتن تست‌های سرویس پرداخت", "جلسه با تیم پشتیبانی"},
		{"به‌روزرسانی مستندات API", "!آماده‌سازی نسخه آزمایشی", "بازبینی کد درخواست‌های باز"},
		{"تحلیل بازخورد کاربران", "طراحی داشبورد گزارش‌ها", "!بهینه‌سازی کوئری‌های کند", "هماهنگی انتشار"},
	}
	users := []int64{ownerID, saraID, rezaID, minaID}
	today := t.LocalDate(now)
	for d := team.AddDays(today, -14); d <= today; d = team.AddDays(d, 1) {
		if !t.IsWorkDay(d) {
			continue
		}
		for i, uid := range users {
			m, _ := st.FindMembership(ctx, t.ID, uid)
			if m == nil || d < m.StartDate {
				continue
			}
			roll := (len(d) + int(d[9]) + i*7) % 10
			if d != today && roll == 0 {
				continue // a missed day
			}
			at := t.At(d, t.Schedule.Deadline-team.TimeOfDay(20+i*5))
			if roll == 1 {
				at = t.At(d, t.Schedule.Deadline+15) // late plan
			}
			if at.After(now) {
				continue // today's plan is not due yet
			}
			clk.Set(at)
			if carry, err := svc.Cycle.CarryTasks(ctx, m, d); err == nil && len(carry) > 0 && roll%2 == 0 {
				_, _ = svc.Cycle.SubmitTasks(ctx, t, m, carry, false)
			}
			lines := work[(i+int(d[9]))%len(work)]
			tasks, _ := task.Parse(join(lines), cfg.Limits.MaxTasks, cfg.Limits.TaskMaxLen)
			p, err := svc.Cycle.SubmitTasks(ctx, t, m, tasks, false)
			if err != nil {
				continue
			}
			if d == today && now.Before(t.At(d, t.Schedule.Evening)) {
				// today: some progress only
				if now.After(t.At(d, t.Schedule.Deadline)) && len(p.Tasks) > 1 {
					clk.Set(now.Add(-30 * time.Minute))
					_, _ = svc.Checkin.SetProgress(ctx, uid, p.ID, p.Tasks[0].ID, 100)
					_, _ = svc.Checkin.SetProgress(ctx, uid, p.ID, p.Tasks[1].ID, 50)
				}
				continue
			}
			clk.Set(t.At(d, t.Schedule.Evening+30))
			for k, tk := range p.Tasks {
				switch (k + roll) % 4 {
				case 0, 1:
					_, _ = svc.Cycle.SetFinal(ctx, uid, p.ID, tk.ID, task.Done, "")
				case 2:
					_, _ = svc.Cycle.SetFinal(ctx, uid, p.ID, tk.ID, task.Partial, "")
				default:
					_, _ = svc.Cycle.SetFinal(ctx, uid, p.ID, tk.ID, task.NotDone, cfg.Options.FailReasons[(k+i)%len(cfg.Options.FailReasons)])
				}
			}
			if roll == 3 {
				clk.Set(t.At(d, t.Schedule.Summary+20)) // late report
			}
			_, _ = svc.Cycle.SubmitReport(ctx, uid, p.ID, "", nil)
		}
	}
	clk.Set(now)
	// a board: some assigned, some open, a few already moving
	if err := seedBoard(ctx, st, svc, t); err != nil {
		return err
	}
	// an upcoming leave
	if m, _ := st.FindMembership(ctx, t.ID, rezaID); m != nil {
		if days := svc.Leaves.Selectable(t); len(days) > 2 {
			_, _ = svc.Leaves.Request(ctx, t, m, days[2:3], false, "سفر کاری")
		}
	}
	return nil
}

func join(lines []string) string {
	out := ""
	for _, l := range lines {
		out += l + "\n"
	}
	return out
}

func seedBoard(ctx context.Context, st *memory.Store, svc *app.Services, t *team.Team) error {
	tm := func(uid int64) membership.TeamMember {
		m, _ := st.FindMembership(ctx, t.ID, uid)
		return membership.TeamMember{Team: t, Member: m}
	}
	owner := tm(ownerID)
	today := t.LocalDate(time.Now())
	specs := []struct {
		f      item.Fields
		to     int64
		status string
	}{
		{item.Fields{Title: "طراحی صفحه پرداخت", Priority: item.Urgent, DueDate: team.AddDays(today, 2), Size: item.Large,
			Description: "صفحه پرداخت با درگاه جدید، نسخه موبایل اول.", Checklist: []string{"طرح اولیه", "تأیید مدیر محصول", "نسخه نهایی در فیگما"}}, saraID, item.Doing},
		{item.Fields{Title: "رفع باگ همگام‌سازی سفارش‌ها", Priority: item.High, DueDate: team.AddDays(today, -1), Size: item.Medium}, rezaID, item.Doing},
		{item.Fields{Title: "نوشتن تست‌های سرویس پرداخت", Priority: item.Normal, Size: item.Medium, Checklist: []string{"تست واحد", "تست یکپارچه"}}, minaID, item.Review},
		{item.Fields{Title: "به‌روزرسانی مستندات API", Priority: item.Normal, Size: item.Small}, 0, item.Todo},
		{item.Fields{Title: "بهینه‌سازی کوئری گزارش ماهانه", Priority: item.High, DueDate: team.AddDays(today, 5)}, 0, item.Todo},
		{item.Fields{Title: "جلسه بازخورد با پشتیبانی", Priority: item.Normal}, ownerID, item.Todo},
		{item.Fields{Title: "راه‌اندازی مانیتورینگ خطا", Priority: item.Normal, Size: item.Small}, rezaID, item.Done},
	}
	for _, sp := range specs {
		to := ""
		if sp.to != 0 {
			to = tm(sp.to).Member.ID
		}
		it, err := svc.Backlog.Create(ctx, owner, sp.f, to)
		if err != nil {
			return err
		}
		if sp.status != item.Todo {
			if _, err := svc.Backlog.Move(ctx, owner, it.ID, sp.status); err != nil {
				return err
			}
		}
	}
	return nil
}
