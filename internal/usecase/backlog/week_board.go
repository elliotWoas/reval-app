package backlog

import (
	"context"
	"errors"
	"time"

	"taskbot/internal/domain"
	"taskbot/internal/domain/team"
	"taskbot/internal/domain/weekboard"
	"taskbot/internal/usecase/membership"
)

func weekKey(teamID, week string) string { return teamID + ":" + week }

func (s *Service) WeekBoard(ctx context.Context, tm membership.TeamMember, date string) (*weekboard.Board, string, bool, error) {
	current := team.WeekStart(tm.Team.LocalDate(s.clock.Now()))
	start := current
	if date != "" {
		if _, err := team.ParseDate(date, time.UTC); err != nil {
			return nil, "", false, weekboard.ErrInput
		}
		start = team.WeekStart(date)
	}
	if start > current {
		return nil, "", false, weekboard.ErrInput
	}
	if start == current {
		b, err := s.ensureWeek(ctx, tm.Team.ID, start)
		return b, start, true, err
	}
	b, err := s.st.GetWeekBoard(ctx, weekKey(tm.Team.ID, start))
	return b, start, false, err
}

// ensureWeek copies a team's goals once. Past weeks are read as saved.
func (s *Service) ensureWeek(ctx context.Context, teamID, start string) (*weekboard.Board, error) {
	id := weekKey(teamID, start)
	b, err := s.st.GetWeekBoard(ctx, id)
	if err != nil || b != nil {
		return b, err
	}
	template, err := s.st.GetWeekBoard(ctx, weekKey(teamID, "template"))
	if err != nil || template == nil || len(template.Goals) == 0 {
		return nil, err
	}
	b = &weekboard.Board{ID: id, Goals: template.Goals}
	if err := s.st.SaveWeekBoard(ctx, b); err != nil {
		if errors.Is(err, weekboard.ErrChanged) {
			return s.st.GetWeekBoard(ctx, id)
		}
		return nil, err
	}
	return b, nil
}

func (s *Service) WeekTemplate(ctx context.Context, tm membership.TeamMember) (*weekboard.Board, error) {
	if !isOwner(tm) {
		return nil, domain.ErrNotOwner
	}
	return s.st.GetWeekBoard(ctx, weekKey(tm.Team.ID, "template"))
}

func (s *Service) SaveWeekTemplate(ctx context.Context, tm membership.TeamMember, b *weekboard.Board) error {
	if !isOwner(tm) {
		return domain.ErrNotOwner
	}
	if len(b.Goals) > 30 || b.Revision < 0 {
		return weekboard.ErrInput
	}
	members, err := s.st.TeamMembers(ctx, tm.Team.ID)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(members))
	for _, m := range members {
		if m.Active() {
			names[m.ID] = m.DisplayName
		}
	}
	for i := range b.Goals {
		g := &b.Goals[i]
		owner, owns := names[g.OwnerID]
		reviewer, reviews := names[g.ReviewerID]
		if !g.Normalize() || !owns || !reviews {
			return weekboard.ErrInput
		}
		g.OwnerName, g.ReviewerName = owner, reviewer
	}
	start := team.WeekStart(tm.Team.LocalDate(s.clock.Now()))
	if _, err := s.ensureWeek(ctx, tm.Team.ID, start); err != nil {
		return err
	}
	return s.st.SaveWeekBoard(ctx, &weekboard.Board{ID: weekKey(tm.Team.ID, "template"), Revision: b.Revision, Goals: b.Goals})
}

func (s *Service) UpdateWeekWork(ctx context.Context, tm membership.TeamMember, start string, action weekboard.Action) error {
	today := tm.Team.LocalDate(s.clock.Now())
	if start != team.WeekStart(today) {
		return weekboard.ErrClosed
	}
	b, err := s.ensureWeek(ctx, tm.Team.ID, start)
	if err != nil {
		return err
	}
	if b == nil {
		return domain.ErrNotFound
	}
	changed, err := b.Apply(action, tm.Member.ID, tm.Member.DisplayName, today, start, isOwner(tm))
	if err != nil || !changed {
		return err
	}
	if team.WeekStart(tm.Team.LocalDate(s.clock.Now())) != start {
		return weekboard.ErrClosed
	}
	return s.st.SaveWeekBoard(ctx, b)
}
