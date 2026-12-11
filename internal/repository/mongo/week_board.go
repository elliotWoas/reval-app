package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"taskbot/internal/domain/weekboard"
)

const colWeekBoards = "team_week_boards"

func (s *Store) GetWeekBoard(ctx context.Context, id string) (*weekboard.Board, error) {
	return findOpt[weekboard.Board](ctx, s.c(colWeekBoards), d("_id", id))
}

func (s *Store) SaveWeekBoard(ctx context.Context, b *weekboard.Board) error {
	collection := s.c(colWeekBoards)
	next := *b
	next.Revision++
	if b.Revision == 0 {
		if _, err := collection.InsertOne(ctx, &next); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return weekboard.ErrChanged
			}
			return err
		}
	} else {
		result, err := collection.ReplaceOne(ctx, d("_id", b.ID, "revision", b.Revision), &next)
		if err != nil {
			return err
		}
		if result.MatchedCount == 0 {
			return weekboard.ErrChanged
		}
	}
	b.Revision = next.Revision
	return nil
}
