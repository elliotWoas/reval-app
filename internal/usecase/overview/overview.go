// Package overview provides read-only views over plans, leaves and memberships for dashboards
// (the Telegram Mini App). It never changes data; every write goes through the existing use cases.
package overview

import (
	"context"
	"slices"
	"time"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/dayview"
	"taskbot/internal/usecase/ports"
)

// MaxRangeDays is the longest history range served at once.
const MaxRangeDays = 93

// ErrBadRange is returned for malformed or too long date ranges.
var ErrBadRange = domain.E("bad_range")

// Service builds read-only views.
type Service struct {
	st    ports.Store
	clock clock.Clock
	cfg   *config.Config
}

// New creates the service.
func New(st ports.Store, c clock.Clock, cfg *config.Config) *Service {
	return &Service{st: st, clock: c, cfg: cfg}
}

// Today returns the team's current local date.
func (s *Service) Today(t *team.Team) string { return t.LocalDate(s.clock.Now()) }

// Now returns the current time.
func (s *Service) Now() time.Time { return s.clock.Now() }

// Day is one calendar day of one member.
type Day struct {
	Date    string
	WorkDay bool
	Plan    *plan.Plan   // nil when nothing was sent
	Leave   *leave.Leave // active (registered or approved) leave, or nil
}

// ValidRange checks two YYYY-MM-DD dates and the maximum span.
func ValidRange(from, to string) error {
	f, err1 := time.Parse(team.DateLayout, from)
	t, err2 := time.Parse(team.DateLayout, to)
	if err1 != nil || err2 != nil || t.Before(f) || t.Sub(f) > (MaxRangeDays-1)*24*time.Hour {
		return ErrBadRange
	}
	return nil
}

// History returns every calendar day from..to (inclusive) of a member, oldest first.
func (s *Service) History(ctx context.Context, t *team.Team, m *member.Membership, from, to string) ([]Day, error) {
	if err := ValidRange(from, to); err != nil {
		return nil, err
	}
	plans, err := s.st.MemberPlansRange(ctx, m.ID, from, to)
	if err != nil {
		return nil, err
	}
	leaves, err := s.st.TeamLeavesRange(ctx, t.ID, from, to)
	if err != nil {
		return nil, err
	}
	planBy := map[string]*plan.Plan{}
	for _, p := range plans {
		planBy[p.Date] = p
	}
	leaveBy := map[string]*leave.Leave{}
	for _, l := range leaves {
		if l.MembershipID == m.ID && l.Active() {
			leaveBy[l.Date] = l
		}
	}
	var out []Day
	for d := from; d <= to; d = team.AddDays(d, 1) {
		out = append(out, Day{Date: d, WorkDay: t.IsWorkDay(d), Plan: planBy[d], Leave: leaveBy[d]})
	}
	return out, nil
}

// Pulse is a team-wide aggregate of one day. It names nobody, so every member may see it.
type Pulse struct {
	Date      string
	WorkDay   bool
	Members   int // members in today's cycle
	Submitted int // members who sent a plan
	Reported  int // members who sent the evening report
	OnLeave   int // members on a full day off
	Counts    plan.Counts
}

// TeamPulse aggregates today's plans of the whole team.
func (s *Service) TeamPulse(ctx context.Context, t *team.Team) (Pulse, error) {
	date := s.Today(t)
	p := Pulse{Date: date, WorkDay: t.IsWorkDay(date)}
	v, err := dayview.Build(ctx, s.st, t, date)
	if err != nil {
		return p, err
	}
	for _, r := range v.Rows {
		p.Members++
		if r.OnFullLeave() {
			p.OnLeave++
			continue
		}
		if r.Plan.Submitted() {
			p.Submitted++
		}
		if r.Plan.Reported() {
			p.Reported++
		}
		p.Counts = p.Counts.Add(r.Plan.Count())
	}
	return p, nil
}

// LeaveRow is a leave with the member's name.
type LeaveRow struct {
	Member *member.Membership
	Leave  *leave.Leave
}

// TeamLeaves returns active leaves of active members from today to the request horizon.
// The caller must have checked that the user owns the team.
func (s *Service) TeamLeaves(ctx context.Context, t *team.Team) ([]LeaveRow, error) {
	today := s.Today(t)
	ls, err := s.st.TeamLeavesRange(ctx, t.ID, today, team.AddDays(today, s.cfg.Limits.LeaveDaysAhead))
	if err != nil {
		return nil, err
	}
	members, err := s.st.TeamMembers(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	byID := map[string]*member.Membership{}
	for _, m := range members {
		byID[m.ID] = m
	}
	var out []LeaveRow
	for _, l := range ls {
		m := byID[l.MembershipID]
		if m == nil || !l.Active() {
			continue
		}
		out = append(out, LeaveRow{Member: m, Leave: l})
	}
	slices.SortStableFunc(out, func(a, b LeaveRow) int {
		switch {
		case a.Leave.Date < b.Leave.Date:
			return -1
		case a.Leave.Date > b.Leave.Date:
			return 1
		}
		return 0
	})
	return out, nil
}

// TeamLeave returns one leave of the team by member and date, or ErrNotFound.
func (s *Service) TeamLeave(ctx context.Context, t *team.Team, membershipID, date string) (*leave.Leave, error) {
	l, err := s.st.FindLeave(ctx, membershipID, date)
	if err != nil {
		return nil, err
	}
	if l == nil || l.TeamID != t.ID {
		return nil, domain.ErrNotFound
	}
	return l, nil
}
