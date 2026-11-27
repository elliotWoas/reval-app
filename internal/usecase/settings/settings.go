// Package settings changes a team's schedule, holidays and options.
package settings

import (
	"context"
	"slices"
	"time"

	"taskbot/internal/config"
	"taskbot/internal/domain"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/ports"
)

// Flags the owner can toggle.
const (
	FlagManualApproval = "manual_approval"
	FlagLeaveApproval  = "leave_approval"
	FlagShowMissing    = "show_missing"
	FlagParticipate    = "participate"
)

// Service updates team settings.
type Service struct {
	st    ports.Store
	clock clock.Clock
	cfg   *config.Config
}

// New creates the service.
func New(st ports.Store, c clock.Clock, cfg *config.Config) *Service {
	return &Service{st: st, clock: c, cfg: cfg}
}

func (s *Service) owned(ctx context.Context, ownerID int64, teamID string) (*team.Team, error) {
	t, err := s.st.GetTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if t.OwnerID != ownerID {
		return nil, domain.ErrNotOwner
	}
	return t, nil
}

// reschedule restarts the scheduler cursor at now so the new times apply from the next event.
func (s *Service) reschedule(ctx context.Context, t *team.Team) error {
	now := s.clock.Now()
	t.Cursor = now
	if ev, ok := t.NextEventAfter(now); ok {
		t.NextRunAt = ev.At
	} else {
		t.NextRunAt = now.Add(24 * time.Hour)
	}
	return s.st.SaveTeam(ctx, t)
}

// UpdateSchedule validates and stores a new schedule.
func (s *Service) UpdateSchedule(ctx context.Context, ownerID int64, teamID string, sch team.Schedule) (*team.Team, error) {
	t, err := s.owned(ctx, ownerID, teamID)
	if err != nil {
		return nil, err
	}
	if err := sch.Validate(s.cfg.Limits.MinGapMinutes); err != nil {
		return nil, err
	}
	t.Schedule = sch
	return t, s.reschedule(ctx, t)
}

// SetFlag toggles one boolean option.
func (s *Service) SetFlag(ctx context.Context, ownerID int64, teamID, flag string, v bool) (*team.Team, error) {
	t, err := s.owned(ctx, ownerID, teamID)
	if err != nil {
		return nil, err
	}
	switch flag {
	case FlagManualApproval:
		t.ManualApproval = v
	case FlagLeaveApproval:
		t.LeaveApproval = v
	case FlagShowMissing:
		t.ShowMissingInGroup = v
	case FlagParticipate:
		t.OwnerParticipates = v
		m, err := s.st.FindMembership(ctx, teamID, ownerID)
		if err != nil {
			return nil, err
		}
		if m != nil {
			m.Participates = v
			if err := s.st.SaveMembership(ctx, m); err != nil {
				return nil, err
			}
		}
	default:
		return nil, domain.ErrNotFound
	}
	return t, s.st.SaveTeam(ctx, t)
}

// ToggleOffDay marks or unmarks a one-off holiday.
func (s *Service) ToggleOffDay(ctx context.Context, ownerID int64, teamID, date string) (*team.Team, bool, error) {
	t, err := s.owned(ctx, ownerID, teamID)
	if err != nil {
		return nil, false, err
	}
	off := true
	if i := slices.Index(t.OffDays, date); i >= 0 {
		t.OffDays = slices.Delete(t.OffDays, i, i+1)
		off = false
	} else {
		t.OffDays = append(t.OffDays, date)
	}
	// keep only recent entries
	today := t.LocalDate(s.clock.Now())
	t.OffDays = slices.DeleteFunc(t.OffDays, func(d string) bool { return d < team.AddDays(today, -30) })
	if err := s.st.SaveTeam(ctx, t); err != nil {
		return nil, false, err
	}
	return t, off, s.reschedule(ctx, t)
}
