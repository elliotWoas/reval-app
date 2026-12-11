package api

import (
	"net/http"
	"testing"

	"taskbot/internal/domain/weekboard"
	"taskbot/internal/testkit"
)

func TestWeekBoardLifecycle(t *testing.T) {
	e := setup(t, testkit.Tehran(2026, 11, 21, 12, 0))
	var view struct {
		Board   *weekboard.Board
		Current bool
	}
	base := e.url("/week-board")
	template := base + "/template"
	work := base + "/2026-11-21/work"
	goal := weekboard.Goal{Title: "Cafés", Group: "Acquisition", Criteria: "Signed agreement", OwnerID: e.membershipID(sara), ReviewerID: e.membershipID(mahdi), Target: 2, DueDay: 0, Points: 5}
	send := func(user int64, method, path string, body any, status int) {
		t.Helper()
		if code := e.call(user, method, path, body, nil); code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, code, status)
		}
	}
	templateBody := map[string]any{"goals": []weekboard.Goal{goal}, "revision": 0}
	send(sara, "PUT", template, templateBody, http.StatusForbidden)
	send(owner, "PUT", template, templateBody, http.StatusNoContent)
	send(owner, "PUT", template, templateBody, http.StatusConflict)
	send(stranger, "GET", base, nil, http.StatusForbidden)
	create := weekboard.Action{ID: "work-1", Kind: "create", Goal: 0, Text: "Confirm weekend display"}
	send(sara, "POST", work, create, http.StatusNoContent)
	send(sara, "POST", work, create, http.StatusNoContent)
	e.Clock.Set(testkit.Tehran(2026, 11, 22, 12, 0))
	send(sara, "POST", work, weekboard.Action{ID: create.ID, Kind: "submit", Text: "Agreement confirmed"}, http.StatusNoContent)
	approve := weekboard.Action{ID: create.ID, Kind: "approve", Revision: 3}
	send(sara, "POST", work, approve, http.StatusForbidden)
	stale := approve
	stale.Revision--
	send(mahdi, "POST", work, stale, http.StatusConflict)
	send(mahdi, "POST", work, approve, http.StatusNoContent)
	send(mahdi, "POST", work, approve, http.StatusNoContent)
	goal.Target = 3
	send(owner, "PUT", template, map[string]any{"goals": []weekboard.Goal{goal}, "revision": 1}, http.StatusNoContent)
	e.Clock.Set(testkit.Tehran(2026, 11, 28, 12, 0))
	send(mahdi, "POST", work, approve, http.StatusConflict)
	if code := e.call(sara, "GET", base+"?date=2026-11-21", nil, &view); code != 200 || view.Current || view.Board == nil || view.Board.Goals[0].Target != 2 || len(view.Board.Work) != 1 || view.Board.Work[0].Points != 4 {
		t.Fatalf("archived week: %d %+v", code, view.Board)
	}
	if code := e.call(sara, "GET", base, nil, &view); code != 200 || !view.Current || view.Board == nil || view.Board.Goals[0].Target != 3 || len(view.Board.Work) != 0 {
		t.Fatalf("new week: %d %+v", code, view.Board)
	}
}
