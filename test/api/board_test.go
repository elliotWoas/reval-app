package api

import (
	"net/http"
	"sync"
	"testing"

	"taskbot/internal/testkit"
	"taskbot/internal/usecase/onboarding"
)

type boardResp struct {
	Items []struct {
		ID, Title, Status, Priority, AssigneeID, AssigneeName, DueDate string
		Checklist                                                      []struct {
			Text string
			Done bool
		}
	}
	Members   []struct{ MembershipID, DisplayName string }
	CanManage bool
	Me        string
}

func (b boardResp) item(title string) (id, status, assignee string) {
	for _, it := range b.Items {
		if it.Title == title {
			return it.ID, it.Status, it.AssigneeID
		}
	}
	return "", "", ""
}

func (e *env) membershipID(userID int64) string {
	m, _ := e.Store.FindMembership(e.t.Context(), e.team.ID, userID)
	return m.ID
}

func TestBoardFlow(t *testing.T) {
	// Saturday 14 Nov 2026, 09:30 Tehran
	e := setup(t, testkit.Tehran(2026, 11, 14, 9, 30))
	saraID, mahdiID := e.membershipID(sara), e.membershipID(mahdi)
	var b boardResp
	var m map[string]any

	// only the owner defines work
	if code := e.call(sara, "POST", e.url("/items"), map[string]any{"title": "x"}, &m); code != http.StatusForbidden || errCode(m) != "not_owner" {
		t.Fatalf("member created an item: %d %v", code, m)
	}
	if code := e.call(owner, "POST", e.url("/items"), map[string]any{"title": "  "}, &m); code != http.StatusUnprocessableEntity || errCode(m) != "item_title" {
		t.Fatalf("empty title: %d %v", code, m)
	}
	before := len(e.Client.To(sara))
	code := e.call(owner, "POST", e.url("/items"), map[string]any{
		"title": "صفحه پرداخت", "priority": "urgent", "doneDays": 4, "points": 8,
		"checklist": []string{"طراحی", "تست"}, "assigneeId": saraID,
	}, &b)
	if code != 200 || !b.CanManage {
		t.Fatalf("create: %d %+v", code, b)
	}
	if len(e.Client.To(sara)) == before || e.Client.Count(sara, "صفحه پرداخت") == 0 {
		t.Fatal("assignee was not told about the new item")
	}
	if code := e.call(owner, "POST", e.url("/items"), map[string]any{"title": "مستندات API"}, &b); code != 200 {
		t.Fatalf("create open item: %d", code)
	}
	payID, _, who := b.item("صفحه پرداخت")
	docsID, docsStatus, docsWho := b.item("مستندات API")
	if who != saraID || docsWho != "" || docsStatus != "todo" || b.Items[0].Title != "صفحه پرداخت" {
		t.Fatalf("board: %+v", b.Items)
	}

	// members see the board, not other teams
	if code := e.call(mahdi, "GET", e.url("/board"), nil, &b); code != 200 || b.CanManage || len(b.Items) != 2 || b.Me != mahdiID {
		t.Fatalf("member board: %d %+v", code, b)
	}
	if code := e.call(stranger, "GET", e.url("/board"), nil, &m); code != http.StatusForbidden {
		t.Fatalf("stranger board: %d", code)
	}

	// picking: exactly one of two simultaneous picks wins
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, u := range []int64{sara, mahdi} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var mm map[string]any
			codes[i] = e.call(u, "POST", e.url("/items/%s/pick", docsID), struct{}{}, &mm)
		}()
	}
	wg.Wait()
	if !(codes[0] == 200 && codes[1] == 409 || codes[0] == 409 && codes[1] == 200) {
		t.Fatalf("simultaneous picks: %v", codes)
	}
	e.call(owner, "GET", e.url("/board"), nil, &b)
	_, _, picker := b.item("مستندات API")
	if picker != saraID && picker != mahdiID {
		t.Fatalf("nobody got the item: %q", picker)
	}
	if e.Client.Count(owner, "را برداشت") == 0 {
		t.Fatal("owner was not told about the pick")
	}

	// only the assignee (or the owner) moves an item
	if code := e.call(mahdi, "POST", e.url("/items/%s/move", payID), map[string]string{"status": "doing"}, &m); code != http.StatusForbidden || errCode(m) != "item_not_yours" {
		t.Fatalf("someone else moved sara's item: %d %v", code, m)
	}
	if code := e.call(sara, "POST", e.url("/items/%s/check", payID), map[string]any{"index": 0, "done": true}, &b); code != 200 || !b.Items[0].Checklist[0].Done {
		t.Fatalf("check: %d %+v", code, b.Items)
	}

	// putting an item into today's plan links the task and starts the item
	var d struct {
		Plan *struct {
			Tasks []struct {
				Text, ItemID string
				Important    bool
			}
		}
	}
	if code := e.call(mahdi, "POST", e.url("/plan/items"), map[string][]string{"itemIds": {payID}}, &m); code != http.StatusForbidden {
		t.Fatalf("planned someone else's item: %d %v", code, m)
	}
	if code := e.call(sara, "POST", e.url("/plan/items"), map[string][]string{"itemIds": {payID}}, &d); code != 200 {
		t.Fatalf("plan items: %d", code)
	}
	if d.Plan == nil || len(d.Plan.Tasks) != 1 || d.Plan.Tasks[0].ItemID != payID || !d.Plan.Tasks[0].Important {
		t.Fatalf("linked task: %+v", d.Plan)
	}
	e.call(sara, "GET", e.url("/board"), nil, &b)
	if _, st, _ := b.item("صفحه پرداخت"); st != "doing" {
		t.Fatalf("item not started by the plan: %s", st)
	}
	// adding it twice does nothing
	e.call(sara, "POST", e.url("/plan/items"), map[string][]string{"itemIds": {payID}}, &d)
	if len(d.Plan.Tasks) != 1 {
		t.Fatalf("item added twice: %+v", d.Plan.Tasks)
	}

	// review and done reach the owner; reopening reaches the assignee
	e.call(sara, "POST", e.url("/items/%s/move", payID), map[string]string{"status": "review"}, &b)
	if e.Client.Count(owner, "برای بررسی") == 0 {
		t.Fatal("owner was not told about the review")
	}
	e.call(owner, "POST", e.url("/items/%s/move", payID), map[string]string{"status": "doing"}, &b)
	if e.Client.Count(sara, "دوباره باز شد") == 0 {
		t.Fatal("assignee was not told the item was reopened")
	}
	e.call(sara, "POST", e.url("/items/%s/move", payID), map[string]string{"status": "done"}, &b)
	if _, st, _ := b.item("صفحه پرداخت"); st != "done" || e.Client.Count(owner, "را تمام کرد") == 0 {
		t.Fatalf("done: %s", st)
	}

	// release puts work back in the open pool
	pickerUser := sara
	if picker == mahdiID {
		pickerUser = mahdi
	}
	if code := e.call(pickerUser, "POST", e.url("/items/%s/release", docsID), struct{}{}, &b); code != 200 {
		t.Fatalf("release: %d", code)
	}
	if _, st, who := b.item("مستندات API"); who != "" || st != "todo" {
		t.Fatalf("released item: %s %q", st, who)
	}
	if code := e.call(owner, "POST", e.url("/items/%s/move", docsID), map[string]string{"status": "doing"}, &m); code != http.StatusConflict {
		t.Fatalf("work in progress without an owner: %d", code)
	}

	// owner edits, reassigns and archives
	if code := e.call(owner, "PUT", e.url("/items/%s", docsID), map[string]any{"title": "مستندات API نسخه ۲", "priority": "high", "assigneeId": mahdiID}, &b); code != 200 {
		t.Fatalf("update: %d", code)
	}
	if id, _, who := b.item("مستندات API نسخه ۲"); id != docsID || who != mahdiID {
		t.Fatalf("update result: %+v", b.Items)
	}
	if code := e.call(owner, "POST", e.url("/items/%s/archive", docsID), struct{}{}, &b); code != 200 || len(b.Items) != 1 {
		t.Fatalf("archive: %d %+v", code, b.Items)
	}

	// another team's owner cannot touch this team's items
	t2, _, err := e.Svc.Onboarding.CreateTeam(t.Context(), onboarding.Input{OwnerID: mahdi, OwnerName: "مهدی", Name: "تیم دوم", Participates: true, Schedule: onboarding.DefaultSchedule(e.Cfg)})
	if err != nil {
		t.Fatal(err)
	}
	if code := e.call(mahdi, "POST", "/api/v1/teams/"+t2.ID+"/items/"+payID+"/move", map[string]string{"status": "todo"}, &m); code != http.StatusNotFound {
		t.Fatalf("cross-team move: %d", code)
	}
}

func TestBoardInMorningMessage(t *testing.T) {
	// Friday evening, so the next morning request is Saturday 09:00
	e := setup(t, testkit.Tehran(2026, 11, 13, 20, 0))
	var b boardResp
	e.call(owner, "POST", e.url("/items"), map[string]any{"title": "رفع باگ ورود", "assigneeId": e.membershipID(sara)}, &b)
	itemID, _, _ := b.item("رفع باگ ورود")

	e.RunUntil(testkit.Tehran(2026, 11, 14, 9, 1))
	label := e.Tr("board.btn_morning", "n", "۱")
	e.Click(sara, label)
	if e.Client.Count(sara, "رفع باگ ورود") < 2 {
		t.Fatalf("board item not in the plan preview: %q", e.Client.Last(sara).Text)
	}
	e.Click(sara, e.Tr("plan.btn_save"))
	p, _ := e.Store.FindPlan(t.Context(), e.membershipID(sara), "2026-11-14")
	if p == nil || len(p.Tasks) != 1 || p.Tasks[0].ItemID != itemID {
		t.Fatalf("plan from the bot is not linked to the item: %+v", p)
	}
	it, _ := e.Store.GetItem(t.Context(), itemID)
	if it.Status != "doing" {
		t.Fatalf("item not started: %s", it.Status)
	}
}

func TestBoardDeadlinesAndPoints(t *testing.T) {
	// Saturday 14 Nov 2026, 10:00 Tehran
	e := setup(t, testkit.Tehran(2026, 11, 14, 10, 0))
	type item struct {
		ID, Title, PickBy, DueDate string
		Points                     int
		Awarded                    *int
		OnTime                     *bool
	}
	var b struct{ Items []item }
	find := func(title string) item {
		for _, it := range b.Items {
			if it.Title == title {
				return it
			}
		}
		t.Fatalf("item %q not on the board", title)
		return item{}
	}

	// open item: one day to take it, a week to finish once taken, worth up to 10 points
	e.call(owner, "POST", e.url("/items"), map[string]any{"title": "ورود با کد", "pickDays": 1, "doneDays": 7, "points": 10}, &b)
	e.call(owner, "POST", e.url("/items"), map[string]any{"title": "کسی برنداشت", "pickDays": 1}, &b)
	if it := find("ورود با کد"); it.PickBy != "2026-11-15" || it.DueDate != "" || it.Points != 10 {
		t.Fatalf("open item deadlines: %+v", it)
	}
	var m map[string]any
	if code := e.call(owner, "POST", e.url("/items"), map[string]any{"title": "x", "points": 11}, &m); code != http.StatusUnprocessableEntity {
		t.Fatalf("11 points accepted: %d", code)
	}

	// taking it starts the completion window
	id := find("ورود با کد").ID
	e.call(sara, "POST", e.url("/items/%s/pick", id), struct{}{}, &b)
	if it := find("ورود با کد"); it.DueDate != "2026-11-21" {
		t.Fatalf("due date after pick: %+v", it)
	}

	// day 2: the other item was never taken -> the owner hears once
	e.Clock.Set(testkit.Tehran(2026, 11, 16, 10, 0))
	if err := e.Svc.Backlog.SweepDeadlines(t.Context()); err != nil {
		t.Fatal(err)
	}
	e.Flush()
	if e.Client.Count(owner, "برداشته نشد") != 1 {
		t.Fatal("owner was not told about the missed pick-up")
	}
	_ = e.Svc.Backlog.SweepDeadlines(t.Context())
	e.Flush()
	if e.Client.Count(owner, "برداشته نشد") != 1 {
		t.Fatal("pick-up alert repeated")
	}

	// a week later sara's work is overdue -> both hear once
	e.Clock.Set(testkit.Tehran(2026, 11, 22, 10, 0))
	_ = e.Svc.Backlog.SweepDeadlines(t.Context())
	_ = e.Svc.Backlog.SweepDeadlines(t.Context())
	e.Flush()
	if e.Client.Count(sara, "گذشت") != 1 || e.Client.Count(owner, "که دست") != 1 {
		t.Fatalf("overdue alerts: sara %d owner %d", e.Client.Count(sara, "گذشت"), e.Client.Count(owner, "که دست"))
	}

	// points only for done work, only by the owner, at most the item's value
	if code := e.call(owner, "POST", e.url("/items/%s/award", id), map[string]int{"points": 5}, &m); code != http.StatusUnprocessableEntity || errCode(m) != "item_award" {
		t.Fatalf("award before done: %d %v", code, m)
	}
	e.call(sara, "POST", e.url("/items/%s/move", id), map[string]string{"status": "done"}, &b)
	if it := find("ورود با کد"); it.OnTime == nil || *it.OnTime {
		t.Fatalf("late delivery not marked: %+v", it)
	}
	if code := e.call(sara, "POST", e.url("/items/%s/award", id), map[string]int{"points": 10}, &m); code != http.StatusForbidden {
		t.Fatalf("member awarded points: %d", code)
	}
	if code := e.call(owner, "POST", e.url("/items/%s/award", id), map[string]int{"points": 11}, &m); code != http.StatusUnprocessableEntity {
		t.Fatalf("award above the value: %d", code)
	}
	if code := e.call(owner, "POST", e.url("/items/%s/award", id), map[string]int{"points": 7}, &b); code != 200 || *find("ورود با کد").Awarded != 7 {
		t.Fatalf("award: %d %+v", code, find("ورود با کد"))
	}
	if e.Client.Count(sara, "۷ از ۱۰ امتیاز") != 1 {
		t.Fatal("sara was not told about her points")
	}
}

func TestBoardApprovalAndPointPeriods(t *testing.T) {
	e := setup(t, testkit.Tehran(2026, 11, 20, 10, 0))
	var b boardResp
	var errBody map[string]any
	var summary struct {
		Start, End        string
		Current, Previous int
	}
	saraID := e.membershipID(sara)
	callOK := func(userID int64, path string, body any) {
		t.Helper()
		if code := e.call(userID, "POST", path, body, &b); code != http.StatusOK {
			t.Fatalf("%s: %d", path, code)
		}
	}
	checkPoints := func(userID int64, current, previous int) {
		t.Helper()
		if code := e.call(userID, "GET", e.url("/points"), nil, &summary); code != http.StatusOK ||
			summary.Start != "2026-11-21" || summary.End != "2026-12-04" || summary.Current != current || summary.Previous != previous {
			t.Fatalf("points: %d %+v", code, summary)
		}
	}
	callOK(owner, e.url("/items"), map[string]any{"title": "Previous", "assigneeId": saraID, "points": 4})
	oldID, _, _ := b.item("Previous")
	callOK(sara, e.url("/items/%s/move", oldID), map[string]string{"status": "done"})
	callOK(owner, e.url("/items/%s/award", oldID), map[string]int{"points": 4})

	e.Clock.Set(testkit.Tehran(2026, 11, 21, 12, 0))
	callOK(owner, e.url("/items"), map[string]any{
		"title": "Scored", "assigneeId": saraID, "points": 8, "doneDays": 1, "checklist": []string{"Tests pass"},
	})
	id, _, _ := b.item("Scored")
	movePath := e.url("/items/%s/move", id)
	awardPath := e.url("/items/%s/award", id)
	auto := map[string]bool{"auto": true}
	callOK(sara, movePath, map[string]string{"status": "review"})
	if code := e.call(sara, "POST", awardPath, auto, &errBody); code != http.StatusForbidden {
		t.Fatalf("member approved work: %d", code)
	}
	if code := e.call(owner, "POST", awardPath, auto, &errBody); code != http.StatusUnprocessableEntity || errCode(errBody) != "item_award_checklist" {
		t.Fatalf("accepted incomplete checklist: %d %v", code, errBody)
	}
	callOK(owner, e.url("/items/%s/check", id), map[string]any{"index": 0, "done": true})
	e.Clock.Set(testkit.Tehran(2026, 11, 23, 12, 0))
	callOK(owner, awardPath, auto)
	callOK(owner, awardPath, auto)
	if _, status, _ := b.item("Scored"); status != "done" || e.Client.Count(sara, "۸ از ۸ امتیاز") != 0 {
		t.Fatalf("Mini App approval: %s", status)
	}
	checkPoints(sara, 8, 4)
	checkPoints(mahdi, 0, 0)
	if code := e.call(stranger, "GET", e.url("/points"), nil, &errBody); code != http.StatusForbidden {
		t.Fatalf("points exposed to non-member: %d", code)
	}

	callOK(owner, movePath, map[string]string{"status": "doing"})
	checkPoints(sara, 0, 4)
	callOK(sara, movePath, map[string]string{"status": "review"})
	callOK(owner, awardPath, auto)
	callOK(owner, e.url("/items/%s/archive", id), struct{}{})
	checkPoints(sara, 7, 4)
}
