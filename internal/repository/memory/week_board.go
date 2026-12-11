package memory

import (
	"context"

	"taskbot/internal/domain/weekboard"
)

func (s *Store) GetWeekBoard(_ context.Context, id string) (*weekboard.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.weekBoards[id]), nil
}

func (s *Store) SaveWeekBoard(_ context.Context, b *weekboard.Board) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var revision int64
	if current := s.weekBoards[b.ID]; current != nil {
		revision = current.Revision
	}
	if revision != b.Revision {
		return weekboard.ErrChanged
	}
	b.Revision++
	s.weekBoards[b.ID] = clone(b)
	return nil
}

func (s *Store) WeekBoardPoints(_ context.Context, teamID, membershipID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int
	for id, board := range s.weekBoards {
		if id < teamID+":0" || id >= teamID+"::" {
			continue
		}
		for _, work := range board.Work {
			if work.MemberID == membershipID && work.Status == weekboard.Done {
				total += work.Points
			}
		}
	}
	return total, nil
}
