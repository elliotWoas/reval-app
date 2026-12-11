// Package mongo implements every store on MongoDB with the official v2 driver.
package mongo

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"taskbot/internal/domain"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/stats"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/outbox"
	"taskbot/internal/platform/idgen"
	"taskbot/internal/transport/telegram/fsm"
	"taskbot/internal/usecase/ports"
)

// Store is the Mongo implementation of all repositories.
type Store struct {
	client *mongo.Client
	db     *mongo.Database
	opTO   time.Duration
	seq    atomic.Int64
}

// Connect opens the client and pings the server.
func Connect(ctx context.Context, uri, database string, maxPool uint64, connectTO, opTO time.Duration) (*Store, error) {
	opts := options.Client().ApplyURI(uri).SetMaxPoolSize(maxPool).SetTimeout(opTO)
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, connectTO)
	defer cancel()
	if err := client.Ping(pctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	s := &Store{client: client, db: client.Database(database), opTO: opTO}
	s.seq.Store(time.Now().UnixNano())
	return s, nil
}

// Close disconnects.
func (s *Store) Close(ctx context.Context) error { return s.client.Disconnect(ctx) }

// Ping checks the connection (health endpoint).
func (s *Store) Ping(ctx context.Context) error { return s.client.Ping(ctx, nil) }

// DropDatabase deletes the database (integration tests only).
func (s *Store) DropDatabase(ctx context.Context) error { return s.db.Drop(ctx) }

func (s *Store) c(name string) *mongo.Collection { return s.db.Collection(name) }

func d(kv ...any) bson.D {
	out := make(bson.D, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, bson.E{Key: kv[i].(string), Value: kv[i+1]})
	}
	return out
}

func set(kv ...any) bson.D { return d("$set", d(kv...)) }

func notFound(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return domain.ErrNotFound
	}
	return err
}

func findOne[T any](ctx context.Context, c *mongo.Collection, filter any) (*T, error) {
	var v T
	if err := c.FindOne(ctx, filter).Decode(&v); err != nil {
		return nil, notFound(err)
	}
	return &v, nil
}

// findOpt returns nil, nil when missing.
func findOpt[T any](ctx context.Context, c *mongo.Collection, filter any) (*T, error) {
	v, err := findOne[T](ctx, c, filter)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	return v, err
}

func findAll[T any](ctx context.Context, c *mongo.Collection, filter any, sort bson.D) ([]*T, error) {
	opts := options.Find()
	if sort != nil {
		opts.SetSort(sort)
	}
	cur, err := c.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	var out []*T
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) replace(ctx context.Context, col string, id any, doc any) error {
	_, err := s.c(col).ReplaceOne(ctx, d("_id", id), doc, options.Replace().SetUpsert(true))
	return err
}

// ---- users

func (s *Store) GetUser(ctx context.Context, id int64) (*member.User, error) {
	return findOne[member.User](ctx, s.c(colUsers), d("_id", id))
}

func (s *Store) UpsertUser(ctx context.Context, u *member.User) error {
	return s.replace(ctx, colUsers, u.ID, u)
}

func (s *Store) SetUserBlocked(ctx context.Context, id int64, blocked bool) error {
	_, err := s.c(colUsers).UpdateOne(ctx, d("_id", id), set("blocked", blocked))
	return err
}

func (s *Store) SetActiveTeam(ctx context.Context, id int64, teamID string) error {
	_, err := s.c(colUsers).UpdateOne(ctx, d("_id", id), set("activeTeam", teamID))
	return err
}

// ---- teams

func (s *Store) CreateTeam(ctx context.Context, t *team.Team) error {
	_, err := s.c(colTeams).InsertOne(ctx, t)
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrDuplicate
	}
	return err
}

func (s *Store) GetTeam(ctx context.Context, id string) (*team.Team, error) {
	return findOne[team.Team](ctx, s.c(colTeams), d("_id", id))
}

func (s *Store) GetTeamByKey(ctx context.Context, key string) (*team.Team, error) {
	return findOne[team.Team](ctx, s.c(colTeams), d("inviteKey", key))
}

func (s *Store) GetTeamByGroup(ctx context.Context, chatID int64) (*team.Team, error) {
	return findOne[team.Team](ctx, s.c(colTeams), d("groupChatId", chatID))
}

func (s *Store) SaveTeam(ctx context.Context, t *team.Team) error {
	res, err := s.c(colTeams).ReplaceOne(ctx, d("_id", t.ID), t)
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrDuplicate
	}
	if err == nil && res.MatchedCount == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (s *Store) DueTeams(ctx context.Context, now time.Time, limit int) ([]*team.Team, error) {
	cur, err := s.c(colTeams).Find(ctx, d("nextRunAt", d("$lte", now)),
		options.Find().SetSort(d("nextRunAt", 1)).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var out []*team.Team
	return out, cur.All(ctx, &out)
}

func (s *Store) SetTeamRun(ctx context.Context, id string, cursor, next time.Time) error {
	_, err := s.c(colTeams).UpdateOne(ctx, d("_id", id), set("cursor", cursor, "nextRunAt", next))
	return err
}

func (s *Store) CountTeams(ctx context.Context) (int64, error) {
	return s.c(colTeams).CountDocuments(ctx, d())
}

// ---- memberships

func (s *Store) CreateMembership(ctx context.Context, m *member.Membership) error {
	_, err := s.c(colMembers).InsertOne(ctx, m)
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrDuplicate
	}
	return err
}

func (s *Store) GetMembership(ctx context.Context, id string) (*member.Membership, error) {
	return findOne[member.Membership](ctx, s.c(colMembers), d("_id", id))
}

func (s *Store) FindMembership(ctx context.Context, teamID string, userID int64) (*member.Membership, error) {
	return findOpt[member.Membership](ctx, s.c(colMembers), d("teamId", teamID, "userId", userID))
}

func (s *Store) SaveMembership(ctx context.Context, m *member.Membership) error {
	return s.replace(ctx, colMembers, m.ID, m)
}

func (s *Store) TeamMembers(ctx context.Context, teamID string) ([]*member.Membership, error) {
	return findAll[member.Membership](ctx, s.c(colMembers), d("teamId", teamID, "status", member.StatusActive), d("joinedAt", 1, "_id", 1))
}

func (s *Store) UserMemberships(ctx context.Context, userID int64) ([]*member.Membership, error) {
	return findAll[member.Membership](ctx, s.c(colMembers), d("userId", userID, "status", member.StatusActive), d("joinedAt", 1, "_id", 1))
}

// ---- plans

func (s *Store) FindPlan(ctx context.Context, membershipID, date string) (*plan.Plan, error) {
	return findOpt[plan.Plan](ctx, s.c(colPlans), d("_id", plan.ID(membershipID, date)))
}

func (s *Store) SavePlan(ctx context.Context, p *plan.Plan) error {
	return s.replace(ctx, colPlans, p.ID, p)
}

// UpdateTask sets one array element atomically, so concurrent changes to other tasks are kept.
func (s *Store) UpdateTask(ctx context.Context, planID string, t task.Task) error {
	res, err := s.c(colPlans).UpdateOne(ctx, d("_id", planID, "tasks.id", t.ID), set("tasks.$", t))
	if err == nil && res.MatchedCount == 0 {
		return domain.ErrNotFound
	}
	return err
}

func (s *Store) TeamPlans(ctx context.Context, teamID, date string) ([]*plan.Plan, error) {
	return findAll[plan.Plan](ctx, s.c(colPlans), d("teamId", teamID, "date", date), d("_id", 1))
}

func (s *Store) TeamPlansRange(ctx context.Context, teamID, from, to string) ([]*plan.Plan, error) {
	return findAll[plan.Plan](ctx, s.c(colPlans), d("teamId", teamID, "date", d("$gte", from, "$lte", to)), d("date", 1, "_id", 1))
}

func (s *Store) MemberPlansRange(ctx context.Context, membershipID, from, to string) ([]*plan.Plan, error) {
	return findAll[plan.Plan](ctx, s.c(colPlans), d("membershipId", membershipID, "date", d("$gte", from, "$lte", to)), d("date", 1))
}

// ---- leaves

func (s *Store) FindLeave(ctx context.Context, membershipID, date string) (*leave.Leave, error) {
	return findOpt[leave.Leave](ctx, s.c(colLeaves), d("_id", leave.ID(membershipID, date)))
}

func (s *Store) GetLeave(ctx context.Context, id string) (*leave.Leave, error) {
	return findOne[leave.Leave](ctx, s.c(colLeaves), d("_id", id))
}

func (s *Store) SaveLeave(ctx context.Context, l *leave.Leave) error {
	return s.replace(ctx, colLeaves, l.ID, l)
}

func (s *Store) MemberLeaves(ctx context.Context, membershipID, from string) ([]*leave.Leave, error) {
	return findAll[leave.Leave](ctx, s.c(colLeaves), d("membershipId", membershipID, "date", d("$gte", from)), d("date", 1))
}

func (s *Store) TeamLeavesRange(ctx context.Context, teamID, from, to string) ([]*leave.Leave, error) {
	return findAll[leave.Leave](ctx, s.c(colLeaves), d("teamId", teamID, "date", d("$gte", from, "$lte", to)), d("date", 1, "_id", 1))
}

// ---- backlog items

func (s *Store) CreateItem(ctx context.Context, it *item.Item) error {
	_, err := s.c(colItems).InsertOne(ctx, it)
	if mongo.IsDuplicateKeyError(err) {
		return domain.ErrDuplicate
	}
	return err
}

func (s *Store) GetItem(ctx context.Context, id string) (*item.Item, error) {
	return findOne[item.Item](ctx, s.c(colItems), d("_id", id))
}

func (s *Store) SaveItem(ctx context.Context, it *item.Item) error {
	var revision any = it.Revision
	if it.Revision == 0 {
		revision = d("$in", bson.A{nil, 0})
	}
	next := *it
	next.Revision++
	res, err := s.c(colItems).ReplaceOne(ctx, d("_id", it.ID, "revision", revision), &next)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return item.ErrChanged
	}
	it.Revision = next.Revision
	return nil
}

func (s *Store) TeamItems(ctx context.Context, teamID string, doneSince time.Time) ([]*item.Item, error) {
	return findAll[item.Item](ctx, s.c(colItems), d("teamId", teamID, "archived", false, "$or", bson.A{
		d("status", d("$ne", item.Done)), d("doneAt", d("$gte", doneSince)),
	}), d("createdAt", 1))
}

func (s *Store) ItemPointTotals(ctx context.Context, teamID, membershipID string, from, currentStart, until time.Time) (item.PointTotals, error) {
	cur, err := s.c(colItems).Aggregate(ctx, mongo.Pipeline{
		d("$match", d("teamId", teamID, "assigneeId", membershipID, "status", item.Done,
			"doneAt", d("$lt", until), "awarded", d("$exists", true))),
		d("$group", d("_id", nil,
			"total", d("$sum", "$awarded"),
			"current", d("$sum", d("$cond", bson.A{d("$gte", bson.A{"$doneAt", currentStart}), "$awarded", 0})),
			"previous", d("$sum", d("$cond", bson.A{d("$and", bson.A{
				d("$gte", bson.A{"$doneAt", from}), d("$lt", bson.A{"$doneAt", currentStart}),
			}), "$awarded", 0})))),
	})
	if err != nil {
		return item.PointTotals{}, err
	}
	var totals []item.PointTotals
	if err := cur.All(ctx, &totals); err != nil || len(totals) == 0 {
		return item.PointTotals{}, err
	}
	return totals[0], nil
}

func (s *Store) MissedDeadlines(ctx context.Context, before string) ([]*item.Item, error) {
	return findAll[item.Item](ctx, s.c(colItems), d("archived", false, "status", d("$ne", item.Done), "$or", bson.A{
		d("assigneeId", d("$in", bson.A{nil, ""}), "pickBy", d("$gt", "", "$lt", before), "pickAlerted", d("$ne", true)),
		d("assigneeId", d("$nin", bson.A{nil, ""}), "dueDate", d("$gt", "", "$lt", before), "dueAlerted", d("$ne", true)),
	}), nil)
}

// ---- weekly stats

func (s *Store) SaveWeekly(ctx context.Context, ws []stats.Weekly) error {
	for i := range ws {
		if err := s.replace(ctx, colWeekly, ws[i].ID, &ws[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) FindWeekly(ctx context.Context, teamID, weekStart, membershipID string) (*stats.Weekly, error) {
	return findOpt[stats.Weekly](ctx, s.c(colWeekly), d("_id", stats.ID(teamID, weekStart, membershipID)))
}

// ---- job runs

type jobRun struct {
	ID        string    `bson:"_id"`
	TeamID    string    `bson:"teamId"`
	Kind      string    `bson:"kind"`
	Date      string    `bson:"date"`
	Done      bool      `bson:"done"`
	CreatedAt time.Time `bson:"createdAt"`
}

func (s *Store) ClaimJob(ctx context.Context, teamID, kind, date string) (bool, error) {
	id := teamID + ":" + kind + ":" + date
	var jr jobRun
	err := s.c(colJobRuns).FindOneAndUpdate(ctx, d("_id", id),
		d("$setOnInsert", d("teamId", teamID, "kind", kind, "date", date, "done", false, "createdAt", time.Now().UTC())),
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&jr)
	if err != nil {
		return false, err
	}
	return !jr.Done, nil
}

func (s *Store) FinishJob(ctx context.Context, teamID, kind, date string) error {
	_, err := s.c(colJobRuns).UpdateOne(ctx, d("_id", teamID+":"+kind+":"+date), set("done", true))
	return err
}

// ---- report messages

func (s *Store) SaveReportMsg(ctx context.Context, r ports.ReportMsg) error {
	r.ID = ports.ReportMsgID(r.TeamID, r.Date, r.Kind, r.ChatID)
	return s.replace(ctx, colReports, r.ID, r)
}

func (s *Store) FindReportMsg(ctx context.Context, teamID, date, kind string, chatID int64) (*ports.ReportMsg, error) {
	return findOpt[ports.ReportMsg](ctx, s.c(colReports), d("_id", ports.ReportMsgID(teamID, date, kind, chatID)))
}

func (s *Store) MigrateChat(ctx context.Context, from, to int64) error {
	if _, err := s.c(colTeams).UpdateMany(ctx, d("groupChatId", from), set("groupChatId", to)); err != nil {
		return err
	}
	_, err := s.c(colReports).DeleteMany(ctx, d("chatId", from))
	return err
}

// ---- sessions

func (s *Store) GetSession(ctx context.Context, userID int64) (*fsm.Session, error) {
	return findOpt[fsm.Session](ctx, s.c(colSessions), d("_id", userID))
}

func (s *Store) SaveSession(ctx context.Context, ss *fsm.Session) error {
	return s.replace(ctx, colSessions, ss.UserID, ss)
}

func (s *Store) DeleteSession(ctx context.Context, userID int64) error {
	_, err := s.c(colSessions).DeleteOne(ctx, d("_id", userID))
	return err
}

// ---- locks

// AcquireLock takes or renews a named lock. A lock held by another owner and not expired
// makes the upsert collide on _id, which means "not acquired".
func (s *Store) AcquireLock(ctx context.Context, name, owner string, ttl time.Duration) (bool, error) {
	now := time.Now().UTC()
	filter := d("_id", name, "$or", bson.A{d("owner", owner), d("until", d("$lt", now))})
	_, err := s.c(colLocks).UpdateOne(ctx, filter,
		set("owner", owner, "until", now.Add(ttl), "expireAt", now.Add(ttl+time.Minute)),
		options.UpdateOne().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ReleaseLock(ctx context.Context, name, owner string) error {
	_, err := s.c(colLocks).DeleteOne(ctx, d("_id", name, "owner", owner))
	return err
}

// ---- outbox

func (s *Store) Enqueue(ctx context.Context, items ...outbox.Item) error {
	if len(items) == 0 {
		return nil
	}
	docs := make([]any, len(items))
	for i := range items {
		it := items[i]
		if it.ID == "" {
			it.ID = idgen.ID()
		}
		if it.Status == "" {
			it.Status = outbox.StatusPending
		}
		it.Seq = s.seq.Add(1)
		docs[i] = it
	}
	_, err := s.c(colOutbox).InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	if err != nil && isOnlyDuplicates(err) {
		return nil
	}
	return err
}

func isOnlyDuplicates(err error) bool {
	var bwe mongo.BulkWriteException
	if errors.As(err, &bwe) {
		if bwe.WriteConcernError != nil {
			return false
		}
		for _, we := range bwe.WriteErrors {
			if we.Code != 11000 {
				return false
			}
		}
		return true
	}
	return mongo.IsDuplicateKeyError(err)
}

func (s *Store) Due(ctx context.Context, now time.Time, limit int) ([]outbox.Item, error) {
	cur, err := s.c(colOutbox).Find(ctx, d("status", outbox.StatusPending, "notBefore", d("$lte", now)),
		options.Find().SetSort(d("seq", 1)).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var out []outbox.Item
	return out, cur.All(ctx, &out)
}

func (s *Store) MarkSent(ctx context.Context, id string, messageID int, at time.Time) error {
	_, err := s.c(colOutbox).UpdateOne(ctx, d("_id", id), d("$set", d("status", outbox.StatusSent, "messageId", messageID, "sentAt", at), "$inc", d("attempts", 1)))
	return err
}

func (s *Store) MarkRetry(ctx context.Context, id string, notBefore time.Time, errText string) error {
	_, err := s.c(colOutbox).UpdateOne(ctx, d("_id", id), d("$set", d("notBefore", notBefore, "error", errText), "$inc", d("attempts", 1)))
	return err
}

func (s *Store) MarkFailed(ctx context.Context, id string, errText string) error {
	_, err := s.c(colOutbox).UpdateOne(ctx, d("_id", id), d("$set", d("status", outbox.StatusFailed, "error", errText), "$inc", d("attempts", 1)))
	return err
}

func (s *Store) RetargetChat(ctx context.Context, from, to int64) error {
	_, err := s.c(colOutbox).UpdateMany(ctx, d("chatId", from, "status", outbox.StatusPending), set("chatId", to, "editMessageId", 0))
	return err
}

func (s *Store) CountPending(ctx context.Context) (int64, error) {
	return s.c(colOutbox).CountDocuments(ctx, d("status", outbox.StatusPending))
}

func (s *Store) PurgeSent(ctx context.Context, before time.Time) error {
	_, err := s.c(colOutbox).DeleteMany(ctx, d("status", d("$ne", outbox.StatusPending), "createdAt", d("$lt", before)))
	return err
}

var _ ports.Store = (*Store)(nil)
var _ outbox.Store = (*Store)(nil)
var _ fsm.Store = (*Store)(nil)
var _ ports.Locker = (*Store)(nil)
