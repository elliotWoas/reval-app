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

func (s *Store) WeekBoardPoints(ctx context.Context, teamID, membershipID string) (int, error) {
	// Weekly IDs end in an ISO date. The range excludes the template and other teams.
	cur, err := s.c(colWeekBoards).Aggregate(ctx, mongo.Pipeline{
		d("$match", d("_id", d("$gte", teamID+":0", "$lt", teamID+"::"), "work.memberId", membershipID)),
		d("$unwind", "$work"),
		d("$match", d("work.memberId", membershipID, "work.status", weekboard.Done)),
		d("$group", d("_id", nil, "total", d("$sum", "$work.points"))),
	})
	if err != nil {
		return 0, err
	}
	var totals []struct {
		Total int `bson:"total"`
	}
	if err := cur.All(ctx, &totals); err != nil || len(totals) == 0 {
		return 0, err
	}
	return totals[0].Total, nil
}
