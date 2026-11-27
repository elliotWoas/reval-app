// Package dailycycle runs the morning, deadline, evening and summary events and handles
// plan submission and the evening report.
package dailycycle

import (
	"context"
	"time"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/dayview"
	"taskbot/internal/usecase/ports"
)

// Service runs the daily cycle.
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

// Handles reports whether the service runs an event kind.
func Handles(kind string) bool {
	switch kind {
	case team.EvMorning, team.EvRemindPlan, team.EvDeadline, team.EvEvening, team.EvRemindReport, team.EvSummary:
		return true
	}
	return false
}

// Run executes one scheduled event.
func (s *Service) Run(ctx context.Context, t *team.Team, ev team.Event) error {
	v, err := dayview.Build(ctx, s.st, t, ev.Date)
	if err != nil {
		return err
	}
	switch ev.Kind {
	case team.EvMorning:
		return s.morning(ctx, v)
	case team.EvRemindPlan:
		return s.eachRow(v, func(r ports.PlanRow) error {
			if r.OnFullLeave() || r.Blocked || r.Plan.Submitted() {
				return nil
			}
			return s.notify.PlanReminder(ctx, t, r.Member, v.Date)
		})
	case team.EvDeadline:
		max := s.cfg.Limits.GroupReminderMax
		if !t.HasGroup() && t.GroupReminders < max {
			v.RemindGroupSetup = true
			t.GroupReminders++
			if err := s.st.SaveTeam(ctx, t); err != nil {
				return err
			}
		}
		return s.notify.TeamPlan(ctx, v, false)
	case team.EvEvening:
		return s.eachRow(v, func(r ports.PlanRow) error {
			if !needsReport(r) {
				return nil
			}
			return s.notify.EveningRequest(ctx, t, r.Member, r.Plan)
		})
	case team.EvRemindReport:
		return s.eachRow(v, func(r ports.PlanRow) error {
			if !needsReport(r) {
				return nil
			}
			return s.notify.ReportReminder(ctx, t, r.Member, v.Date)
		})
	case team.EvSummary:
		return s.notify.DaySummary(ctx, v, false)
	}
	return nil
}

func needsReport(r ports.PlanRow) bool {
	return !r.OnFullLeave() && !r.Blocked && r.Plan.HasTasks() && !r.Plan.Reported()
}

// eachRow calls f for every row and returns the first error after visiting all rows.
func (s *Service) eachRow(v ports.DayView, f func(ports.PlanRow) error) error {
	var first error
	for _, r := range v.Rows {
		if err := f(r); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (s *Service) morning(ctx context.Context, v ports.DayView) error {
	return s.eachRow(v, func(r ports.PlanRow) error {
		if r.OnFullLeave() || r.Blocked || r.Plan.Submitted() {
			return nil
		}
		carry := 0
		if prev, err := dayview.PreviousPlan(ctx, s.st, r.Member, v.Date); err == nil && prev != nil {
			carry = len(prev.OpenTasks())
		}
		return s.notify.MorningRequest(ctx, v.Team, r.Member, v.Date, carry)
	})
}

// Today returns the team's current work date.
func (s *Service) Today(t *team.Team) string { return t.LocalDate(s.clock.Now()) }

// PlanState is what a member sees about today.
type PlanState struct {
	Team    *team.Team
	Member  *member.Membership
	Date    string
	Plan    *plan.Plan // nil when nothing was sent
	OnLeave bool
	WorkDay bool
}

// State loads today's plan state of a member.
func (s *Service) State(ctx context.Context, t *team.Team, m *member.Membership) (PlanState, error) {
	date := s.Today(t)
	ps := PlanState{Team: t, Member: m, Date: date, WorkDay: t.IsWorkDay(date)}
	p, err := s.st.FindPlan(ctx, m.ID, date)
	if err != nil {
		return ps, err
	}
	ps.Plan = p
	l, err := dayview.EffectiveLeave(ctx, s.st, t, m.ID, date)
	if err != nil {
		return ps, err
	}
	ps.OnLeave = l != nil && !l.Half
	return ps, nil
}

// CarryTasks returns yesterday's unfinished tasks as new carried tasks.
func (s *Service) CarryTasks(ctx context.Context, m *member.Membership, date string) ([]task.Task, error) {
	prev, err := dayview.PreviousPlan(ctx, s.st, m, date)
	if err != nil || prev == nil {
		return nil, err
	}
	// skip tasks already carried into today's plan
	today, err := s.st.FindPlan(ctx, m.ID, date)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	if today != nil {
		for _, t := range today.Tasks {
			have[t.Text] = true
		}
	}
	var out []task.Task
	for _, t := range plan.CarryFrom(prev) {
		if !have[t.Text] {
			out = append(out, t)
		}
	}
	return out, nil
}

// SubmitTasks adds tasks to today's plan. replace=true replaces the plan (only before the deadline).
// Submissions after the deadline are labelled late and announced in the group.
func (s *Service) SubmitTasks(ctx context.Context, t *team.Team, m *member.Membership, tasks []task.Task, replace bool) (*plan.Plan, error) {
	now := s.clock.Now()
	date := t.LocalDate(now)
	if !t.IsWorkDay(date) {
		return nil, domain.ErrNotWorkDay
	}
	if !m.Active() || !m.Participates {
		return nil, domain.ErrForbidden
	}
	if l, err := dayview.EffectiveLeave(ctx, s.st, t, m.ID, date); err != nil {
		return nil, err
	} else if l != nil && !l.Half {
		return nil, domain.ErrOnLeave
	}
	p, err := s.st.FindPlan(ctx, m.ID, date)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = plan.New(m.ID, t.ID, m.UserID, date)
	}
	open := t.PlanWindowOpen(date, now)
	if replace {
		if !open && p.Submitted() {
			return nil, domain.ErrWindowClosed
		}
		p.Tasks = nil
	}
	if len(p.Tasks)+len(tasks) > s.cfg.Limits.MaxTasks {
		return nil, domain.ErrTooManyTasks
	}
	wasSubmitted := p.Submitted()
	p.Append(tasks, wasSubmitted && !open)
	if !wasSubmitted {
		p.Status = plan.StatusSubmitted
		if !open {
			p.Status = plan.StatusLate
		}
		p.SubmittedAt = &now
	}
	if err := s.st.SavePlan(ctx, p); err != nil {
		return nil, err
	}
	s.startItems(ctx, t, m, tasks, now)
	if !open {
		if !wasSubmitted {
			if err := s.notify.LatePlan(ctx, t, m, p); err != nil {
				return p, err
			}
		}
		if v, err := dayview.Build(ctx, s.st, t, date); err == nil {
			_ = s.notify.TeamPlan(ctx, v, true)
		}
		// joined the cycle after the evening request went out
		if !wasSubmitted && !now.Before(t.At(date, t.Schedule.Evening)) && t.ReportAccepted(date, now) {
			_ = s.notify.EveningRequest(ctx, t, m, p)
		}
	}
	return p, nil
}

// startItems moves the member's board items that entered today's plan from "to do" into progress.
// The plan is already saved; a failure here only leaves the board one step behind.
func (s *Service) startItems(ctx context.Context, t *team.Team, m *member.Membership, tasks []task.Task, now time.Time) {
	for _, tk := range tasks {
		if tk.ItemID == "" {
			continue
		}
		it, err := s.st.GetItem(ctx, tk.ItemID)
		if err != nil || it.TeamID != t.ID || it.AssigneeID != m.ID {
			continue
		}
		if it.Start(now) {
			_ = s.st.SaveItem(ctx, it)
		}
	}
}

// SetFinal stores the evening status of a task (also usable during the day for "done").
func (s *Service) SetFinal(ctx context.Context, userID int64, planID string, taskID int, final, reason string) (*plan.Plan, error) {
	p, t, _, err := dayview.Owned(ctx, s.st, userID, planID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if !t.ReportAccepted(p.Date, now) {
		return nil, domain.ErrWindowClosed
	}
	tk := p.Task(taskID)
	if tk == nil {
		return nil, domain.ErrNotFound
	}
	tk.Final = final
	tk.Reason = ""
	tk.DoneAt = nil
	switch final {
	case task.Done:
		tk.Progress = 100
		tk.DoneAt = &now
	case task.NotDone:
		tk.Reason = reason
	}
	if err := s.st.UpdateTask(ctx, p.ID, *tk); err != nil {
		return nil, err
	}
	return p, nil
}

// SubmitReport closes the evening report with an optional note and attachments.
func (s *Service) SubmitReport(ctx context.Context, userID int64, planID, note string, attachments []string) (*plan.Plan, error) {
	p, t, _, err := dayview.Owned(ctx, s.st, userID, planID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if !t.ReportAccepted(p.Date, now) {
		return nil, domain.ErrWindowClosed
	}
	p.FinalizeUnknown()
	if note != "" {
		p.Note = note
	}
	p.Attachments = append(p.Attachments, attachments...)
	wasReported := p.Reported()
	if !wasReported {
		p.ReportStatus = plan.ReportOnTime
		if !t.ReportOnTime(p.Date, now) {
			p.ReportStatus = plan.ReportLate
		}
		p.ReportedAt = &now
	}
	if err := s.st.SavePlan(ctx, p); err != nil {
		return nil, err
	}
	if !now.Before(t.At(p.Date, t.Schedule.Summary)) {
		if v, err := dayview.Build(ctx, s.st, t, p.Date); err == nil {
			_ = s.notify.DaySummary(ctx, v, true)
		}
	}
	return p, nil
}

// DropOpenTasks removes unfinished tasks of a plan (member chose "cancel" when taking leave).
func (s *Service) DropOpenTasks(ctx context.Context, userID int64, planID string) error {
	p, _, _, err := dayview.Owned(ctx, s.st, userID, planID)
	if err != nil {
		return err
	}
	var keep []task.Task
	for _, t := range p.Tasks {
		if t.EffectiveFinal() == task.Done {
			keep = append(keep, t)
		}
	}
	p.Tasks = keep
	return s.st.SavePlan(ctx, p)
}

// TodayView returns the live status of today for the owner.
func (s *Service) TodayView(ctx context.Context, t *team.Team) (ports.DayView, error) {
	return dayview.Build(ctx, s.st, t, s.Today(t))
}

// ManualRemind lets the owner nudge one member.
func (s *Service) ManualRemind(ctx context.Context, t *team.Team, membershipID string) error {
	m, err := s.st.GetMembership(ctx, membershipID)
	if err != nil {
		return err
	}
	if m.TeamID != t.ID || !m.Active() {
		return domain.ErrForbidden
	}
	return s.notify.ManualReminder(ctx, t, m, s.Today(t))
}

// OwnerNote sends the owner's note about one task to the member.
func (s *Service) OwnerNote(ctx context.Context, ownerID int64, planID string, taskID int, note string) error {
	p, err := s.planByID(ctx, planID)
	if err != nil {
		return err
	}
	t, err := s.st.GetTeam(ctx, p.TeamID)
	if err != nil {
		return err
	}
	if t.OwnerID != ownerID {
		return domain.ErrNotOwner
	}
	tk := p.Task(taskID)
	if tk == nil {
		return domain.ErrNotFound
	}
	tk.OwnerNote = note
	if err := s.st.UpdateTask(ctx, p.ID, *tk); err != nil {
		return err
	}
	m, err := s.st.GetMembership(ctx, p.MembershipID)
	if err != nil {
		return err
	}
	return s.notify.OwnerNote(ctx, t, m, p, taskID, note)
}

func (s *Service) planByID(ctx context.Context, planID string) (*plan.Plan, error) {
	for i := len(planID) - 1; i > 0; i-- {
		if planID[i] == ':' {
			p, err := s.st.FindPlan(ctx, planID[:i], planID[i+1:])
			if err != nil {
				return nil, err
			}
			if p == nil {
				return nil, domain.ErrNoPlan
			}
			return p, nil
		}
	}
	return nil, domain.ErrNotFound
}

// PlanForOwner loads any plan of a team the caller owns.
func (s *Service) PlanForOwner(ctx context.Context, ownerID int64, planID string) (*plan.Plan, *team.Team, error) {
	p, err := s.planByID(ctx, planID)
	if err != nil {
		return nil, nil, err
	}
	t, err := s.st.GetTeam(ctx, p.TeamID)
	if err != nil {
		return nil, nil, err
	}
	if t.OwnerID != ownerID {
		return nil, nil, domain.ErrNotOwner
	}
	return p, t, nil
}

// Now exposes the clock for handlers that need the current time.
func (s *Service) Now() time.Time { return s.clock.Now() }
