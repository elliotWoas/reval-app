// Package integration runs the Mongo store against a real database.
// Set MONGO_TEST_URI (e.g. an Atlas test cluster); the test uses a throw-away database.
package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"taskbot/internal/domain"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/domain/weekboard"
	"taskbot/internal/outbox"
	mongorepo "taskbot/internal/repository/mongo"
)

func store(t *testing.T) *mongorepo.Store {
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set")
	}
	ctx := context.Background()
	db := fmt.Sprintf("taskbot_test_%d", time.Now().UnixNano())
	s, err := mongorepo.Connect(ctx, uri, db, 10, 15*time.Second, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.DropDatabase(context.Background())
		_ = s.Close(context.Background())
	})
	if err := s.EnsureIndexes(ctx, 90*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureIndexes(ctx, 90*24*time.Hour); err != nil { // idempotent
		t.Fatal(err)
	}
	return s
}

func TestMongoWeekBoardSnapshot(t *testing.T) {
	s := store(t)
	ctx := t.Context()
	board := &weekboard.Board{ID: "team:2026-11-21", Goals: []weekboard.Goal{{Title: "Cafés", Target: 2}}}
	if got, err := s.GetWeekBoard(ctx, board.ID); err != nil || got != nil {
		t.Fatalf("missing board: %+v %v", got, err)
	}
	if err := s.SaveWeekBoard(ctx, board); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWeekBoard(ctx, &weekboard.Board{ID: board.ID}); err != weekboard.ErrChanged {
		t.Fatalf("duplicate snapshot: %v", err)
	}
	stale := *board
	board.Work = []weekboard.Work{
		{ID: "work", MemberID: "m1", Points: 4, Status: weekboard.Done},
		{ID: "pending", MemberID: "m1", Points: 9, Status: weekboard.Review},
		{ID: "other", MemberID: "m2", Points: 8, Status: weekboard.Done},
	}
	if err := s.SaveWeekBoard(ctx, board); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWeekBoard(ctx, &stale); err != weekboard.ErrChanged {
		t.Fatalf("stale snapshot: %v", err)
	}
	got, err := s.GetWeekBoard(ctx, board.ID)
	if err != nil || got == nil || got.Revision != 2 || len(got.Work) != 3 || got.Work[0].Points != 4 {
		t.Fatalf("saved board: %+v %v", got, err)
	}
	if total, err := s.WeekBoardPoints(ctx, "team", "m1"); err != nil || total != 4 {
		t.Fatalf("week board points: %d %v", total, err)
	}
}

func TestMongoItemPointTotals(t *testing.T) {
	s := store(t)
	ctx := t.Context()
	start := time.Date(2026, time.November, 21, 0, 0, 0, 0, time.UTC)
	from, until := start.AddDate(0, 0, -14), start.AddDate(0, 0, 14)
	points := 5
	for i, done := range []time.Time{from.AddDate(0, 0, -30), from, start, until} {
		it := &item.Item{ID: fmt.Sprint(i), TeamID: "t1", AssigneeID: "m1", Status: item.Done, DoneAt: &done, Awarded: &points, Archived: i == 1}
		if err := s.CreateItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.ItemPointTotals(ctx, "t1", "m1", from, start, until); err != nil || got != (item.PointTotals{Total: 15, Current: 5, Previous: 5}) {
		t.Fatalf("point totals: %+v %v", got, err)
	}
	first, err := s.GetItem(ctx, "0")
	if err != nil {
		t.Fatal(err)
	}
	stale := *first
	if err := s.SaveItem(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveItem(ctx, &stale); err != item.ErrChanged {
		t.Fatalf("stale item save: %v", err)
	}
}

func TestMongoStore(t *testing.T) {
	s := store(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	tm := &team.Team{ID: "t1", Name: "x", OwnerID: 1, InviteKey: "AAAA-BBBB", Timezone: "Asia/Tehran", NextRunAt: now}
	if err := s.CreateTeam(ctx, tm); err != nil {
		t.Fatal(err)
	}
	dup := *tm
	dup.ID = "t2"
	if err := s.CreateTeam(ctx, &dup); err != domain.ErrDuplicate {
		t.Fatalf("duplicate invite key: %v", err)
	}
	due, err := s.DueTeams(ctx, now.Add(time.Second), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("due teams: %v %v", due, err)
	}

	m := &member.Membership{ID: "m1", TeamID: "t1", UserID: 7, Status: member.StatusActive, JoinedAt: now}
	if err := s.CreateMembership(ctx, m); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.FindMembership(ctx, "t1", 7); got == nil || got.ID != "m1" {
		t.Fatal("membership not found")
	}

	p := plan.New("m1", "t1", 7, "2026-11-18")
	p.Append([]task.Task{{Text: "a"}, {Text: "b"}}, false)
	if err := s.SavePlan(ctx, p); err != nil {
		t.Fatal(err)
	}
	tk := p.Tasks[1]
	tk.Final = task.Done
	if err := s.UpdateTask(ctx, p.ID, tk); err != nil {
		t.Fatal(err)
	}
	got, _ := s.FindPlan(ctx, "m1", "2026-11-18")
	if got.Tasks[1].Final != task.Done || got.Tasks[0].Final != "" {
		t.Fatalf("atomic task update: %+v", got.Tasks)
	}

	ok, _ := s.ClaimJob(ctx, "t1", "morning", "2026-11-18")
	ok2, _ := s.ClaimJob(ctx, "t1", "morning", "2026-11-18")
	if !ok || !ok2 {
		t.Fatal("unfinished job should stay claimable")
	}
	_ = s.FinishJob(ctx, "t1", "morning", "2026-11-18")
	if ok, _ := s.ClaimJob(ctx, "t1", "morning", "2026-11-18"); ok {
		t.Fatal("finished job claimed again")
	}

	items := []outbox.Item{{ChatID: 1, Text: "x", Dedup: "k1", NotBefore: now, CreatedAt: now}, {ChatID: 1, Text: "y", NotBefore: now, CreatedAt: now}}
	if err := s.Enqueue(ctx, items...); err != nil {
		t.Fatal(err)
	}
	if err := s.Enqueue(ctx, outbox.Item{ChatID: 1, Text: "x again", Dedup: "k1", NotBefore: now, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	dueItems, _ := s.Due(ctx, now.Add(time.Second), 10)
	if len(dueItems) != 2 || dueItems[0].Text != "x" {
		t.Fatalf("outbox: %+v", dueItems)
	}

	a, _ := s.AcquireLock(ctx, "leader", "A", time.Minute)
	b, _ := s.AcquireLock(ctx, "leader", "B", time.Minute)
	a2, _ := s.AcquireLock(ctx, "leader", "A", time.Minute)
	if !a || b || !a2 {
		t.Fatalf("lock: a=%v b=%v renew=%v", a, b, a2)
	}
}
