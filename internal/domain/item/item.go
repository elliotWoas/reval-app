// Package item holds a team backlog item: a unit of work the owner defines and a member
// takes on, moved across the board (to do → in progress → review → done). Daily plan tasks can
// point at an item, so a member's day connects to the team's work.
package item

import (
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
	DueDate     string     `bson:"dueDate,omitempty"` // YYYY-MM-DD, team local
	Status      string     `bson:"status"`
	AssigneeID  string     `bson:"assigneeId,omitempty"` // membership id; empty = open for anyone to pick
	CreatedBy   int64      `bson:"createdBy"`
	CreatedAt   time.Time  `bson:"createdAt"`
	UpdatedAt   time.Time  `bson:"updatedAt"`
	StartedAt   *time.Time `bson:"startedAt,omitempty"`
	DoneAt      *time.Time `bson:"doneAt,omitempty"`
	Archived    bool       `bson:"archived"`
}

// Fields are the owner-editable fields.
type Fields struct {
	Title       string
	Description string
	Checklist   []string // lines; existing done marks are kept by text
	Priority    string
	Size        string
	DueDate     string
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
	if f.DueDate != "" {
		if _, err := time.Parse("2006-01-02", f.DueDate); err != nil {
			return f, ErrField
		}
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
func (it *Item) Apply(f Fields, now time.Time) {
	done := map[string]bool{}
	for _, c := range it.Checklist {
		done[c.Text] = c.Done
	}
	it.Title, it.Description, it.Priority, it.Size, it.DueDate = f.Title, f.Description, f.Priority, f.Size, f.DueDate
	it.Checklist = nil
	for _, l := range f.Checklist {
		it.Checklist = append(it.Checklist, Check{Text: l, Done: done[l]})
	}
	it.UpdatedAt = now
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
	it.Status = status
	switch status {
	case Todo:
		it.StartedAt, it.DoneAt = nil, nil
	case Doing, Review:
		if it.StartedAt == nil {
			it.StartedAt = &now
		}
		it.DoneAt = nil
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

// SortBoard orders items by priority, then due date (earliest first, none last), then age.
func SortBoard(items []*Item) {
	slices.SortStableFunc(items, func(a, b *Item) int {
		if r := PriorityRank(a.Priority) - PriorityRank(b.Priority); r != 0 {
			return r
		}
		switch {
		case a.DueDate != b.DueDate && a.DueDate == "":
			return 1
		case a.DueDate != b.DueDate && b.DueDate == "":
			return -1
		case a.DueDate < b.DueDate:
			return -1
		case a.DueDate > b.DueDate:
			return 1
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
}
