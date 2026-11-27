// Package checkin runs mid-day check-ins and stores progress and "I'm stuck" signals.
package checkin

import (
	"context"

	"taskbot/internal/domain"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/dayview"
	"taskbot/internal/usecase/ports"
)

// Service handles check-ins.
type Service struct {
	st     ports.Store
	clock  clock.Clock
	notify ports.Notifier
}

// New creates the service.
func New(st ports.Store, c clock.Clock, n ports.Notifier) *Service {
	return &Service{st: st, clock: c, notify: n}
}

// Run sends a check-in to members who have open tasks and did not report yet.
// No follow-up is sent when nobody answers.
func (s *Service) Run(ctx context.Context, t *team.Team, ev team.Event) error {
	v, err := dayview.Build(ctx, s.st, t, ev.Date)
	if err != nil {
		return err
	}
	var first error
	for _, r := range v.Rows {
		if r.OnFullLeave() || r.Blocked || !r.Plan.HasTasks() || r.Plan.Reported() || len(r.Plan.OpenTasks()) == 0 {
			continue
		}
		if err := s.notify.Checkin(ctx, t, r.Member, r.Plan, ev.Index); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// SetProgress stores a task's percent. 100 marks the task done.
func (s *Service) SetProgress(ctx context.Context, userID int64, planID string, taskID, pct int) (*plan.Plan, error) {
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
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	tk.Progress = pct
	if pct == 100 {
		tk.Final = task.Done
		tk.DoneAt = &now
	} else if tk.Final == task.Done {
		tk.Final = ""
		tk.DoneAt = nil
	}
	if err := s.st.UpdateTask(ctx, p.ID, *tk); err != nil {
		return nil, err
	}
	return p, nil
}

// Stuck flags the plan (optionally one task) and alerts the owner at once.
func (s *Service) Stuck(ctx context.Context, userID int64, planID string, taskID int) error {
	p, t, m, err := dayview.Owned(ctx, s.st, userID, planID)
	if err != nil {
		return err
	}
	p.Stuck = true
	if err := s.st.SavePlan(ctx, p); err != nil {
		return err
	}
	return s.notify.StuckAlert(ctx, t, m, p, taskID)
}
