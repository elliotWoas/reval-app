// Package reporting computes and sends the weekly report.
package reporting

import (
	"context"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/stats"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/ports"
)

// Service builds weekly statistics.
type Service struct {
	st     ports.Store
	clock  clock.Clock
	cfg    *config.Config
	notify ports.Notifier
}

// New creates the service.
func New(st ports.Store, c clock.Clock, cfg *config.Config, n ports.Notifier) *Service {
	return &Service{st: st, clock: c, cfg: cfg, notify: n}
}

const historyDays = 60

// Compute builds the week containing date, counting days up to upTo (inclusive), and stores it.
func (s *Service) Compute(ctx context.Context, t *team.Team, date, upTo string) (ports.WeekView, error) {
	v, weeks, err := s.build(ctx, t, date, upTo)
	if err != nil {
		return v, err
	}
	if err := s.st.SaveWeekly(ctx, append(weeks, v.TeamWeek)); err != nil {
		return v, err
	}
	return v, nil
}

// Preview builds the same week as Compute without storing it (read-only views such as the Mini App).
func (s *Service) Preview(ctx context.Context, t *team.Team, date, upTo string) (ports.WeekView, error) {
	v, _, err := s.build(ctx, t, date, upTo)
	return v, err
}

func (s *Service) build(ctx context.Context, t *team.Team, date, upTo string) (ports.WeekView, []stats.Weekly, error) {
	start := team.WeekStart(date)
	end := team.AddDays(start, 6)
	v := ports.WeekView{Team: t, WeekStart: start, WeekEnd: end}
	if upTo > end {
		upTo = end
	}
	members, err := s.st.TeamMembers(ctx, t.ID)
	if err != nil {
		return v, nil, err
	}
	histFrom := team.AddDays(start, -historyDays)
	plans, err := s.st.TeamPlansRange(ctx, t.ID, histFrom, upTo)
	if err != nil {
		return v, nil, err
	}
	leaves, err := s.st.TeamLeavesRange(ctx, t.ID, histFrom, upTo)
	if err != nil {
		return v, nil, err
	}
	planBy := map[string]*plan.Plan{}
	for _, p := range plans {
		planBy[p.ID] = p
	}
	leaveBy := map[string]*leave.Leave{}
	for _, l := range leaves {
		if l.Effective(t.LeaveApproval) {
			leaveBy[l.ID] = l
		}
	}
	// all work days in the history window, oldest first
	var allDays []string
	for d := histFrom; d <= upTo; d = team.AddDays(d, 1) {
		if t.IsWorkDay(d) {
			allDays = append(allDays, d)
		}
	}
	byDay := map[string]plan.Counts{}
	var weeks []stats.Weekly
	for _, m := range members {
		if !m.Participates {
			continue
		}
		var week, hist []stats.Day
		for _, d := range allDays {
			if d < m.StartDate {
				continue
			}
			l := leaveBy[leave.ID(m.ID, d)]
			day := stats.Day{Date: d, Plan: planBy[plan.ID(m.ID, d)], OnLeave: l != nil && !l.Half, Half: l != nil && l.Half}
			hist = append(hist, day)
			if d >= start {
				week = append(week, day)
				if day.Counted() && day.Plan != nil {
					byDay[d] = byDay[d].Add(day.Plan.Count())
				}
			}
		}
		w := stats.Member(t.ID, start, m.ID, m.DisplayName, week, hist, s.cfg.Limits.StuckCarryDays)
		w.ComputedAt = s.clock.Now()
		prev, _ := s.st.FindWeekly(ctx, t.ID, team.AddDays(start, -7), m.ID)
		v.Members = append(v.Members, ports.MemberWeek{Member: m, This: w, Prev: prev})
		weeks = append(weeks, w)
	}
	v.TeamWeek = stats.Team(t.ID, start, weeks, byDay)
	v.TeamWeek.ComputedAt = s.clock.Now()
	v.PrevTeam, _ = s.st.FindWeekly(ctx, t.ID, team.AddDays(start, -7), "")
	return v, weeks, nil
}

// Run is the scheduled weekly report: group, owner and every member.
func (s *Service) Run(ctx context.Context, t *team.Team, ev team.Event) error {
	v, err := s.Compute(ctx, t, ev.Date, ev.Date)
	if err != nil {
		return err
	}
	return s.notify.WeeklyReport(ctx, v, true)
}

// OnDemand sends "this week's report" to the caller: owner version for the owner,
// own stats for a member.
func (s *Service) OnDemand(ctx context.Context, t *team.Team, m *member.Membership) error {
	today := t.LocalDate(s.clock.Now())
	v, err := s.Compute(ctx, t, today, today)
	if err != nil {
		return err
	}
	if t.OwnerID == m.UserID {
		return s.notify.WeeklyReportTo(ctx, v, m.UserID, true, nil)
	}
	for i := range v.Members {
		if v.Members[i].Member.ID == m.ID {
			return s.notify.WeeklyReportTo(ctx, v, m.UserID, false, &v.Members[i])
		}
	}
	return domain.ErrNotFound
}
