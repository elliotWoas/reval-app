// Package onboarding creates teams.
package onboarding

import (
	"context"
	"errors"
	"time"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/platform/idgen"
	"taskbot/internal/usecase/ports"
)

// Service creates teams.
type Service struct {
	st    ports.Store
	clock clock.Clock
	cfg   *config.Config
}

// New creates the service.
func New(st ports.Store, c clock.Clock, cfg *config.Config) *Service {
	return &Service{st: st, clock: c, cfg: cfg}
}

// DefaultSchedule returns the schedule from config defaults.
func DefaultSchedule(cfg *config.Config) team.Schedule {
	d := cfg.TeamDefaults
	s := team.Schedule{
		WorkDays:       append([]int(nil), d.WorkDays...),
		Morning:        team.MustTime(d.Morning),
		Deadline:       team.MustTime(d.Deadline),
		Evening:        team.MustTime(d.Evening),
		Summary:        team.MustTime(d.Summary),
		Weekly:         team.MustTime(d.Weekly),
		ReminderBefore: d.ReminderBeforeMin,
	}
	for _, c := range d.Checkins {
		s.Checkins = append(s.Checkins, team.MustTime(c))
	}
	return s
}

// ValidateName checks the team name against config limits.
func (s *Service) ValidateName(name string) (string, error) {
	return team.ValidateName(name, s.cfg.Limits.TeamNameMin, s.cfg.Limits.TeamNameMax)
}

// Input is everything collected by the create-team conversation.
type Input struct {
	OwnerID      int64
	OwnerName    string
	Name         string
	Participates bool
	Schedule     team.Schedule
}

// CreateTeam validates input, creates the team with a unique invite key and the owner membership.
func (s *Service) CreateTeam(ctx context.Context, in Input) (*team.Team, *member.Membership, error) {
	name, err := s.ValidateName(in.Name)
	if err != nil {
		return nil, nil, err
	}
	if err := in.Schedule.Validate(s.cfg.Limits.MinGapMinutes); err != nil {
		return nil, nil, err
	}
	now := s.clock.Now()
	d := s.cfg.TeamDefaults
	t := &team.Team{
		ID:                 idgen.ID(),
		Name:               name,
		OwnerID:            in.OwnerID,
		Timezone:           d.Timezone,
		Schedule:           in.Schedule,
		ManualApproval:     d.ManualApproval,
		LeaveApproval:      d.LeaveApproval,
		ShowMissingInGroup: d.ShowMissingInGroup,
		OwnerParticipates:  in.Participates,
		Cursor:             now,
		CreatedAt:          now,
	}
	if ev, ok := t.NextEventAfter(now); ok {
		t.NextRunAt = ev.At
	} else {
		t.NextRunAt = now.Add(24 * time.Hour)
	}
	for attempt := 0; ; attempt++ {
		t.InviteKey = idgen.InviteKey(s.cfg.Limits.InviteKeyGroups, s.cfg.Limits.InviteKeyGroupLen)
		err = s.st.CreateTeam(ctx, t)
		if !errors.Is(err, domain.ErrDuplicate) || attempt > 5 {
			break
		}
	}
	if err != nil {
		return nil, nil, err
	}
	m := &member.Membership{
		ID:           idgen.ID(),
		TeamID:       t.ID,
		UserID:       in.OwnerID,
		Role:         member.RoleOwner,
		DisplayName:  in.OwnerName,
		Status:       member.StatusActive,
		Participates: in.Participates,
		JoinedAt:     now,
		StartDate:    StartDate(t, now),
	}
	if err := s.st.CreateMembership(ctx, m); err != nil {
		return nil, nil, err
	}
	_ = s.st.SetActiveTeam(ctx, in.OwnerID, t.ID)
	return t, m, nil
}

// StartDate is today when the plan window is still open, otherwise tomorrow.
func StartDate(t *team.Team, now time.Time) string {
	today := t.LocalDate(now)
	if t.PlanWindowOpen(today, now) {
		return today
	}
	return team.AddDays(today, 1)
}
