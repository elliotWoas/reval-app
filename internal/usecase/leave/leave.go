// Package leave handles day-off requests, approval, cancellation and the weekly digest.
package leave

import (
	"context"
	"slices"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/ports"
)

// Service manages leaves.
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

// Selectable returns the work days a member may pick: today .. today+LeaveDaysAhead.
func (s *Service) Selectable(t *team.Team) []string {
	today := t.LocalDate(s.clock.Now())
	var out []string
	for i := 0; i <= s.cfg.Limits.LeaveDaysAhead; i++ {
		d := team.AddDays(today, i)
		if t.IsWorkDay(d) {
			out = append(out, d)
		}
	}
	return out
}

// Result of a leave request.
type Result struct {
	Leaves []*leave.Leave
	// TodayPlanID is set when today is a full day off and the member already sent today's plan
	// with open tasks: the caller asks whether to move or cancel them.
	TodayPlanID string
}

// Request registers leaves on several dates.
func (s *Service) Request(ctx context.Context, t *team.Team, m *member.Membership, dates []string, half bool, note string) (Result, error) {
	var res Result
	if len(dates) == 0 {
		return res, domain.ErrNotFound
	}
	allowed := s.Selectable(t)
	now := s.clock.Now()
	today := t.LocalDate(now)
	for _, d := range dates {
		if !slices.Contains(allowed, d) {
			return res, domain.ErrLeaveTooFar
		}
	}
	for _, d := range dates {
		l, err := s.st.FindLeave(ctx, m.ID, d)
		if err != nil {
			return res, err
		}
		if l != nil && l.Active() {
			continue
		}
		l = &leave.Leave{
			ID: leave.ID(m.ID, d), MembershipID: m.ID, TeamID: t.ID, UserID: m.UserID,
			Date: d, Half: half, Note: note, Status: leave.StatusRegistered, CreatedAt: now,
		}
		if err := s.st.SaveLeave(ctx, l); err != nil {
			return res, err
		}
		res.Leaves = append(res.Leaves, l)
		if d == today && !half && !t.LeaveApproval {
			p, err := s.st.FindPlan(ctx, m.ID, d)
			if err == nil && p != nil && len(p.OpenTasks()) > 0 {
				res.TodayPlanID = p.ID
			}
		}
	}
	if len(res.Leaves) == 0 {
		return res, domain.ErrLeaveExists
	}
	return res, s.notify.LeaveRequested(ctx, t, m, res.Leaves)
}

// Upcoming returns active leaves from today on.
func (s *Service) Upcoming(ctx context.Context, t *team.Team, m *member.Membership) ([]*leave.Leave, error) {
	ls, err := s.st.MemberLeaves(ctx, m.ID, t.LocalDate(s.clock.Now()))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(ls, func(l *leave.Leave) bool { return !l.Active() }), nil
}

// Cancel cancels a future or today's leave. Cancelling today's full leave after the
// morning request asks the member for today's plan right away.
func (s *Service) Cancel(ctx context.Context, userID int64, leaveID string) (*leave.Leave, error) {
	l, err := s.st.GetLeave(ctx, leaveID)
	if err != nil {
		return nil, err
	}
	if l.UserID != userID {
		return nil, domain.ErrForbidden
	}
	t, err := s.st.GetTeam(ctx, l.TeamID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	today := t.LocalDate(now)
	if l.Date < today || !l.Active() {
		return nil, domain.ErrWindowClosed
	}
	wasEffective := l.Effective(t.LeaveApproval)
	l.Status = leave.StatusCancelled
	if err := s.st.SaveLeave(ctx, l); err != nil {
		return nil, err
	}
	m, err := s.st.GetMembership(ctx, l.MembershipID)
	if err != nil {
		return nil, err
	}
	_ = s.notify.LeaveCancelled(ctx, t, m, l)
	if l.Date == today && wasEffective && !l.Half && t.IsWorkDay(today) &&
		!now.Before(t.At(today, t.Schedule.Morning)) && t.ReportAccepted(today, now) {
		p, _ := s.st.FindPlan(ctx, m.ID, today)
		if !p.Submitted() {
			return l, s.notify.AskPlanNow(ctx, t, m, today)
		}
	}
	return l, nil
}

// Decide lets the owner approve or reject a leave (when approval is required).
func (s *Service) Decide(ctx context.Context, ownerID int64, leaveID string, approve bool) (*leave.Leave, error) {
	l, err := s.st.GetLeave(ctx, leaveID)
	if err != nil {
		return nil, err
	}
	t, err := s.st.GetTeam(ctx, l.TeamID)
	if err != nil {
		return nil, err
	}
	if t.OwnerID != ownerID {
		return nil, domain.ErrNotOwner
	}
	if l.Status != leave.StatusRegistered {
		return l, nil
	}
	now := s.clock.Now()
	l.Status = leave.StatusRejected
	if approve {
		l.Status = leave.StatusApproved
	}
	l.DecidedAt = &now
	if err := s.st.SaveLeave(ctx, l); err != nil {
		return nil, err
	}
	m, err := s.st.GetMembership(ctx, l.MembershipID)
	if err != nil {
		return nil, err
	}
	return l, s.notify.LeaveDecision(ctx, t, m, l)
}

// Digest sends the owner the week's leaves (first work day of the week, morning).
func (s *Service) Digest(ctx context.Context, t *team.Team, ev team.Event) error {
	start := team.WeekStart(ev.Date)
	ls, err := s.st.TeamLeavesRange(ctx, t.ID, start, team.AddDays(start, 6))
	if err != nil {
		return err
	}
	var rows []ports.LeaveRow
	for _, l := range ls {
		if !l.Active() {
			continue
		}
		m, err := s.st.GetMembership(ctx, l.MembershipID)
		if err != nil || !m.Active() {
			continue
		}
		rows = append(rows, ports.LeaveRow{Member: m, Leave: l})
	}
	if len(rows) == 0 {
		return nil
	}
	return s.notify.LeaveDigest(ctx, t, start, rows)
}
