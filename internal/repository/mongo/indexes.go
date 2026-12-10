package mongo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Collection names.
const (
	colUsers    = "users"
	colTeams    = "teams"
	colMembers  = "memberships"
	colPlans    = "daily_plans"
	colLeaves   = "leaves"
	colWeekly   = "weekly_stats"
	colJobRuns  = "job_runs"
	colSessions = "sessions"
	colLocks    = "locks"
	colOutbox   = "outbox"
	colReports  = "report_messages"
	colMeta     = "meta"
	colItems    = "backlog_items"
)

func idx(keys bson.D, opts ...*options.IndexOptionsBuilder) mongo.IndexModel {
	m := mongo.IndexModel{Keys: keys}
	if len(opts) > 0 {
		m.Options = opts[0]
	}
	return m
}

func unique() *options.IndexOptionsBuilder { return options.Index().SetUnique(true) }

// EnsureIndexes creates every index; it is idempotent and runs at boot.
func (s *Store) EnsureIndexes(ctx context.Context, jobRunsTTL time.Duration) error {
	specs := map[string][]mongo.IndexModel{
		colTeams: {
			idx(bson.D{{Key: "inviteKey", Value: 1}}, unique()),
			idx(bson.D{{Key: "groupChatId", Value: 1}}),
			idx(bson.D{{Key: "nextRunAt", Value: 1}}),
		},
		colMembers: {
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "userId", Value: 1}}, unique()),
			idx(bson.D{{Key: "userId", Value: 1}}),
		},
		colPlans: {
			idx(bson.D{{Key: "membershipId", Value: 1}, {Key: "date", Value: 1}}, unique()),
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "date", Value: 1}}),
		},
		colItems: {
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "archived", Value: 1}, {Key: "status", Value: 1}}),
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "assigneeId", Value: 1}, {Key: "status", Value: 1}, {Key: "doneAt", Value: 1}}),
			idx(bson.D{{Key: "archived", Value: 1}, {Key: "status", Value: 1}, {Key: "dueDate", Value: 1}}),
			idx(bson.D{{Key: "archived", Value: 1}, {Key: "status", Value: 1}, {Key: "pickBy", Value: 1}}),
		},
		colLeaves: {
			idx(bson.D{{Key: "membershipId", Value: 1}, {Key: "date", Value: 1}}, unique()),
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "date", Value: 1}}),
		},
		colWeekly: {
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "weekStart", Value: 1}, {Key: "membershipId", Value: 1}}, unique()),
		},
		colJobRuns: {
			idx(bson.D{{Key: "teamId", Value: 1}, {Key: "kind", Value: 1}, {Key: "date", Value: 1}}, unique()),
			idx(bson.D{{Key: "createdAt", Value: 1}}, options.Index().SetExpireAfterSeconds(int32(jobRunsTTL.Seconds()))),
		},
		colSessions: {
			idx(bson.D{{Key: "expireAt", Value: 1}}, options.Index().SetExpireAfterSeconds(0)),
		},
		colLocks: {
			idx(bson.D{{Key: "expireAt", Value: 1}}, options.Index().SetExpireAfterSeconds(0)),
		},
		colOutbox: {
			idx(bson.D{{Key: "status", Value: 1}, {Key: "notBefore", Value: 1}, {Key: "seq", Value: 1}}),
			idx(bson.D{{Key: "dedup", Value: 1}}, options.Index().SetUnique(true).
				SetPartialFilterExpression(bson.D{{Key: "dedup", Value: bson.D{{Key: "$type", Value: "string"}}}})),
			idx(bson.D{{Key: "chatId", Value: 1}, {Key: "status", Value: 1}}),
		},
		colReports: {
			idx(bson.D{{Key: "chatId", Value: 1}}),
		},
	}
	for col, models := range specs {
		if _, err := s.db.Collection(col).Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("indexes %s: %w", col, err)
		}
	}
	return s.migrate(ctx)
}

// migrations run once each, in order; the applied version is kept in meta.
var migrations = []func(ctx context.Context, db *mongo.Database) error{
	// v1: initial schema; nothing to transform.
	func(context.Context, *mongo.Database) error { return nil },
}

func (s *Store) migrate(ctx context.Context) error {
	meta := s.db.Collection(colMeta)
	var doc struct {
		Version int `bson:"version"`
	}
	err := meta.FindOne(ctx, bson.D{{Key: "_id", Value: "schema"}}).Decode(&doc)
	if err != nil && err != mongo.ErrNoDocuments {
		return fmt.Errorf("read schema version: %w", err)
	}
	for v := doc.Version; v < len(migrations); v++ {
		if err := migrations[v](ctx, s.db); err != nil {
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		_, err := meta.UpdateOne(ctx, bson.D{{Key: "_id", Value: "schema"}},
			bson.D{{Key: "$set", Value: bson.D{{Key: "version", Value: v + 1}}}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return fmt.Errorf("save schema version: %w", err)
		}
	}
	return nil
}
