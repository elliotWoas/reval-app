package item

import (
	"testing"
	"time"
)

func TestDeadlines(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	f, err := Fields{Title: "API docs", PickDays: 1, DoneDays: 7, Points: 10}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	it := &Item{Status: Todo}
	it.Apply(f, "2026-11-28", now)
	if it.PickBy != "2026-11-29" || it.DueDate != "" {
		t.Fatalf("open item: pickBy %q due %q", it.PickBy, it.DueDate)
	}
	if it.PickMissed("2026-11-29") || !it.PickMissed("2026-11-30") {
		t.Fatal("pick deadline is the last day to take it")
	}

	it.Take("m1", "2026-11-29", now)
	if it.DueDate != "2026-12-06" || it.AssignedOn != "2026-11-29" || it.PickMissed("2026-12-30") {
		t.Fatalf("taken item: due %q", it.DueDate)
	}
	if it.DueMissed("2026-12-06") || !it.DueMissed("2026-12-07") {
		t.Fatal("due date is the last day to finish")
	}
	it.DueAlerted = true
	if it.DueMissed("2026-12-07") {
		t.Fatal("one alert per missed deadline")
	}

	// giving it back restarts the pick-up window and clears the due date
	it.Free("2026-12-01", now)
	if it.AssigneeID != "" || it.PickBy != "2026-12-02" || it.DueDate != "" || it.DueAlerted {
		t.Fatalf("freed item: %+v", it)
	}

	// changing a window restarts it
	it.Take("m2", "2026-12-01", now)
	f.DoneDays = 3
	it.Apply(f, "2026-12-02", now)
	if it.DueDate != "2026-12-04" {
		t.Fatalf("new window counts from the day it was taken: %q", it.DueDate)
	}
}

func TestPoints(t *testing.T) {
	now := time.Now()
	it := &Item{Status: Todo, Points: 10, AssigneeID: "m1"}
	if it.Award(5, now) == nil {
		t.Fatal("points before the work is done")
	}
	_ = it.Move(Done, now)
	if it.Award(11, now) == nil || it.Award(-1, now) == nil {
		t.Fatal("points outside 0..Points")
	}
	if err := it.Award(7, now); err != nil || *it.Awarded != 7 {
		t.Fatalf("award: %v", err)
	}
	// lowering the value caps the award; reopening clears it
	f, _ := Fields{Title: "x", Points: 6}.Normalize()
	it.Apply(f, "2026-11-28", now)
	if *it.Awarded != 6 {
		t.Fatalf("award above the new value: %d", *it.Awarded)
	}
	_ = it.Move(Doing, now)
	if it.Awarded != nil {
		t.Fatal("reopened work keeps its award")
	}
	if _, err := (Fields{Title: "x", Points: 11}).Normalize(); err == nil {
		t.Fatal("more than 10 points accepted")
	}
	none := &Item{Status: Done}
	if none.Award(0, now) == nil {
		t.Fatal("award on an item without points")
	}
}

func TestOnTime(t *testing.T) {
	it := &Item{Status: Done, DueDate: "2026-12-06"}
	if !*it.OnTime("2026-12-06") || *it.OnTime("2026-12-07") {
		t.Fatal("on time means on or before the due date")
	}
	if (&Item{Status: Done}).OnTime("2026-12-06") != nil {
		t.Fatal("no due date, no verdict")
	}
}
