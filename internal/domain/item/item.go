// Package item holds a team backlog item: a unit of work the owner defines and a member
// takes on, moved across the board (to do → in progress → review → done). Daily plan tasks can
// point at an item, so a member's day connects to the team's work.
package item

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"taskbot/internal/domain"
)

// Statuses (board columns).
const (
	Todo   = "todo"
	Doing  = "doing"
	Review = "review"
	Done   = "done"
)

// Statuses in board order.
var Statuses = []string{Todo, Doing, Review, Done}

// Priorities.
const (
	Urgent = "urgent"
	High   = "high"
	Normal = "normal"
)

// Sizes (rough effort; empty when not estimated).
const (
	Small  = "s"
	Medium = "m"
	Large  = "l"
)

// Limits.
const (
	TitleMax      = 200
	DescMax       = 2000
	ChecklistMax  = 20
	CheckTextMax  = 200
	OpenPerMember = 30 // assigned, not done
	MaxWindowDays = 90 // longest pick-up or completion window
	MaxPoints     = 10
)

// Errors.
var (
	ErrTitle     = domain.E("item_title")
	ErrField     = domain.E("item_field")
	ErrTaken     = domain.E("item_taken")
	ErrNotYours  = domain.E("item_not_yours")
	ErrClosed    = domain.E("item_closed")
	ErrTransit   = domain.E("item_transition")
	ErrTooMany   = domain.E("item_too_many")
	ErrNotMember = domain.E("item_not_member")
	ErrAward     = domain.E("item_award")
	ErrChecklist = domain.E("item_award_checklist")
	ErrChanged   = domain.E("item_changed")
)

// Check is one line of the definition of done.
type Check struct {
	Text string `bson:"text"`
	Done bool   `bson:"done"`
}

// Item is one backlog item of a team.
type Item struct {
	ID          string     `bson:"_id"`
	TeamID      string     `bson:"teamId"`
	Title       string     `bson:"title"`
	Description string     `bson:"description,omitempty"`
	Checklist   []Check    `bson:"checklist,omitempty"`
	Priority    string     `bson:"priority"`
	Size        string     `bson:"size,omitempty"`
	Status      string     `bson:"status"`
	AssigneeID  string     `bson:"assigneeId,omitempty"` // membership id; empty = open for anyone to pick
	CreatedBy   int64      `bson:"createdBy"`
	CreatedAt   time.Time  `bson:"createdAt"`
	UpdatedAt   time.Time  `bson:"updatedAt"`
	StartedAt   *time.Time `bson:"startedAt,omitempty"`
	ReviewAt    *time.Time `bson:"reviewAt,omitempty"`
	DoneAt      *time.Time `bson:"doneAt,omitempty"`
	Archived    bool       `bson:"archived"`
	Revision    int64      `bson:"revision,omitempty"`

	// Deadlines. The owner sets windows in days; the dates follow from them. Dates are team-local
	// YYYY-MM-DD and mean "the last day": a deadline is missed once that day has passed.
	PickDays   int    `bson:"pickDays,omitempty"`   // days an open item may wait to be taken (0 = no limit)
	DoneDays   int    `bson:"doneDays,omitempty"`   // days to finish, counted from when it is taken (0 = no limit)
	PickBy     string `bson:"pickBy,omitempty"`     // last day to take it, while open
	AssignedOn string `bson:"assignedOn,omitempty"` // day the current assignee got it
	DueDate    string `bson:"dueDate,omitempty"`    // last day to finish, while assigned

	// Points: the owner sets the most the item is worth and awards 0..Points once it is done.
	Points  int  `bson:"points,omitempty"`
	Awarded *int `bson:"awarded,omitempty"`

	// One alert per missed deadline; reset whenever the deadline restarts.
	PickAlerted bool `bson:"pickAlerted,omitempty"`
	DueAlerted  bool `bson:"dueAlerted,omitempty"`
}

// PointTotals holds a member's board points, including the two most recent periods.
type PointTotals struct {
	Total    int `bson:"total"`
	Current  int `bson:"current"`
	Previous int `bson:"previous"`
}

// Fields are the owner-editable fields.
type Fields struct {
	Title       string
	Description string
	Checklist   []string // lines; existing done marks are kept by text
	Priority    string
	Size        string
	PickDays    int // 0 = no limit
	DoneDays    int // 0 = no limit
	Points      int // 0 = no points
}

// Normalize trims and validates fields.
func (f Fields) Normalize() (Fields, error) {
	f.Title = strings.TrimSpace(f.Title)
	f.Description = strings.TrimSpace(f.Description)
	if n := utf8.RuneCountInString(f.Title); n == 0 || n > TitleMax {
		return f, ErrTitle
	}
	if utf8.RuneCountInString(f.Description) > DescMax {
		return f, ErrField
	}
	if f.Priority == "" {
		f.Priority = Normal
	}
	if !slices.Contains([]string{Urgent, High, Normal}, f.Priority) || !slices.Contains([]string{"", Small, Medium, Large}, f.Size) {
		return f, ErrField
	}
	if !between(f.PickDays, 0, MaxWindowDays) || !between(f.DoneDays, 0, MaxWindowDays) || !between(f.Points, 0, MaxPoints) {
		return f, ErrField
	}
	var lines []string
	for _, l := range f.Checklist {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if utf8.RuneCountInString(l) > CheckTextMax {
			return f, ErrField
		}
		lines = append(lines, l)
	}
	if len(lines) > ChecklistMax {
		return f, ErrField
	}
	f.Checklist = lines
	return f, nil
}

// Apply copies normalized fields, keeping the done mark of checklist lines that did not change.
// A changed window restarts its deadline from today.
func (it *Item) Apply(f Fields, today string, now time.Time) {
	done := map[string]bool{}
	for _, c := range it.Checklist {
		done[c.Text] = c.Done
	}
	it.Title, it.Description, it.Priority, it.Size = f.Title, f.Description, f.Priority, f.Size
	it.Checklist = nil
	for _, l := range f.Checklist {
		it.Checklist = append(it.Checklist, Check{Text: l, Done: done[l]})
	}
	if f.PickDays != it.PickDays {
		it.PickDays = f.PickDays
		if it.AssigneeID == "" {
			it.restartPick(today)
		}
	}
	if f.DoneDays != it.DoneDays {
		it.DoneDays = f.DoneDays
		if it.AssigneeID != "" {
			it.restartDue(cmp.Or(it.AssignedOn, today))
		}
	}
	it.Points = f.Points
	if it.Awarded != nil && *it.Awarded > it.Points {
		it.Awarded = &it.Points
	}
	it.UpdatedAt = now
}

// Take gives the item to a member and starts the completion window.
func (it *Item) Take(membershipID, today string, now time.Time) {
	if it.AssigneeID != membershipID {
		it.ReviewAt = nil
	}
	it.AssigneeID, it.AssignedOn = membershipID, today
	it.restartDue(today)
	it.UpdatedAt = now
}

// Free puts the item back in the open pool: back to "to do", pick-up window restarted.
func (it *Item) Free(today string, now time.Time) {
	it.AssigneeID, it.AssignedOn = "", ""
	_ = it.Move(Todo, now)
	it.restartPick(today)
	it.DueAlerted = false
	if it.DoneDays > 0 {
		it.DueDate = ""
	}
	it.UpdatedAt = now
}

// restartPick sets the last day to take the item, counted from today.
func (it *Item) restartPick(today string) {
	it.PickBy, it.PickAlerted = "", false
	if it.PickDays > 0 {
		it.PickBy = addDays(today, it.PickDays)
	}
}

// restartDue sets the last day to finish, counted from the day it was taken. Items without a
// completion window keep any due date they already had.
func (it *Item) restartDue(from string) {
	it.DueAlerted = false
	if it.DoneDays > 0 {
		it.DueDate = addDays(from, it.DoneDays)
	}
}

// PickMissed reports an open item nobody took in time whose alert is still to be sent.
func (it *Item) PickMissed(today string) bool {
	return it.Open() && it.AssigneeID == "" && it.PickBy != "" && it.PickBy < today && !it.PickAlerted
}

// DueMissed reports assigned, unfinished work past its due date whose alert is still to be sent.
func (it *Item) DueMissed(today string) bool {
	return it.Open() && it.AssigneeID != "" && it.DueDate != "" && it.DueDate < today && !it.DueAlerted
}

// DeliveryTime falls back to completion for work without a review timestamp.
func (it *Item) DeliveryTime() *time.Time {
	if it.ReviewAt != nil {
		return it.ReviewAt
	}
	return it.DoneAt
}

// OnTime reports whether submitted work met its due date. submittedDay is team-local.
func (it *Item) OnTime(submittedDay string) *bool {
	if (it.Status != Review && it.Status != Done) || it.DueDate == "" || submittedDay == "" {
		return nil
	}
	ok := submittedDay <= it.DueDate
	return &ok
}

// Award gives points for finished work: 0..Points, and can be changed later.
func (it *Item) Award(points int, now time.Time) error {
	if it.Archived {
		return ErrClosed
	}
	if it.Status != Done || it.Points == 0 || !between(points, 0, it.Points) {
		return ErrAward
	}
	it.Awarded = &points
	it.UpdatedAt = now
	return nil
}

// Approve completes reviewed work and sets its score. A retry preserves the recorded award.
func (it *Item) Approve(loc *time.Location, now time.Time) error {
	if it.Archived {
		return ErrClosed
	}
	if it.Awarded != nil {
		return nil
	}
	if (it.Status != Review && it.Status != Done) || it.Points == 0 || it.AssigneeID == "" {
		return ErrAward
	}
	if done, total := it.ChecklistProgress(); done != total {
		return ErrChecklist
	}
	if err := it.Move(Done, now); err != nil {
		return err
	}
	onTime := true
	if submitted := it.DeliveryTime(); submitted != nil {
		if result := it.OnTime(submitted.In(loc).Format(time.DateOnly)); result != nil {
			onTime = *result
		}
	}
	return it.Award(DeliveryPoints(it.Points, onTime), now)
}

// DeliveryPoints applies the automatic award rule to an accepted delivery.
func DeliveryPoints(points int, onTime bool) int {
	if onTime {
		return points
	}
	return max(0, points-1)
}

// Open reports whether the item is still to be finished.
func (it *Item) Open() bool { return !it.Archived && it.Status != Done }

// Move changes the column and keeps the timestamps right. Done items can be reopened.
func (it *Item) Move(status string, now time.Time) error {
	if !slices.Contains(Statuses, status) {
		return ErrTransit
	}
	if it.Archived {
		return ErrClosed
	}
	if status == it.Status {
		return nil
	}
	if status != Todo && it.AssigneeID == "" {
		return ErrTransit // someone has to own work in progress
	}
	if it.Status == Done {
		it.Awarded = nil // reopened work is judged again when it is done again
	}
	it.Status = status
	switch status {
	case Todo:
		it.StartedAt, it.ReviewAt, it.DoneAt = nil, nil, nil
	case Doing, Review:
		if it.StartedAt == nil {
			it.StartedAt = &now
		}
		it.ReviewAt, it.DoneAt = nil, nil
		if status == Review {
			it.ReviewAt = &now
		}
	case Done:
		if it.StartedAt == nil {
			it.StartedAt = &now
		}
		it.DoneAt = &now
	}
	it.UpdatedAt = now
	return nil
}

// Start moves a to-do item into progress (used when it enters a daily plan).
func (it *Item) Start(now time.Time) bool {
	if it.Status != Todo || it.AssigneeID == "" || it.Archived {
		return false
	}
	_ = it.Move(Doing, now)
	return true
}

// ChecklistProgress returns done and total checklist lines.
func (it *Item) ChecklistProgress() (done, total int) {
	for _, c := range it.Checklist {
		if c.Done {
			done++
		}
	}
	return done, len(it.Checklist)
}

// PriorityRank orders items: urgent first.
func PriorityRank(p string) int {
	switch p {
	case Urgent:
		return 0
	case High:
		return 1
	}
	return 2
}

// Deadline is the next date that matters: the due date once taken, the pick-up date while open.
func (it *Item) Deadline() string {
	if it.AssigneeID != "" {
		return it.DueDate
	}
	return it.PickBy
}

// SortBoard orders items by priority, then deadline (earliest first, none last), then age.
func SortBoard(items []*Item) {
	slices.SortStableFunc(items, func(a, b *Item) int {
		if r := PriorityRank(a.Priority) - PriorityRank(b.Priority); r != 0 {
			return r
		}
		da, db := a.Deadline(), b.Deadline()
		switch {
		case da != db && da == "":
			return 1
		case da != db && db == "":
			return -1
		case da != db:
			return strings.Compare(da, db)
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
}

func between(n, lo, hi int) bool { return n >= lo && n <= hi }

// addDays shifts a YYYY-MM-DD date.
func addDays(date string, n int) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
