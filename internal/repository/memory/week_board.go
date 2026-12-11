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
