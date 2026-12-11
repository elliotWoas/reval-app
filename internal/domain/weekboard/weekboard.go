// Package weekboard models a team's recurring goals and the work recorded in a week.
package weekboard

import (
	"strings"
	"unicode/utf8"

	"taskbot/internal/domain"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/team"
)

var (
	ErrInput   = domain.E("week_board_input")
	ErrClosed  = domain.E("week_board_closed")
	ErrChanged = domain.E("week_board_changed")
)

const (
	Draft  = "draft"
	Review = "review"
	Done   = "done"
)

type Goal struct {
	Title        string `json:"title" bson:"title"`
	Group        string `json:"group" bson:"group"`
	Criteria     string `json:"criteria" bson:"criteria"`
	OwnerID      string `json:"ownerId" bson:"ownerId"`
	OwnerName    string `json:"ownerName" bson:"ownerName"`
	ReviewerID   string `json:"reviewerId" bson:"reviewerId"`
	ReviewerName string `json:"reviewerName" bson:"reviewerName"`
	Target       int    `json:"target" bson:"target"`
	DueDay       int    `json:"dueDay" bson:"dueDay"` // days after Saturday
	Points       int    `json:"points" bson:"points"`
}

func (g *Goal) Normalize() bool {
	g.Title = strings.TrimSpace(g.Title)
	g.Group = strings.TrimSpace(g.Group)
	g.Criteria = strings.TrimSpace(g.Criteria)
	return validText(g.Title, 120) && validText(g.Group, 60) && validText(g.Criteria, 500) &&
		g.Target >= 1 && g.Target <= 100 && g.DueDay >= 0 && g.DueDay <= 6 &&
		g.Points >= 0 && g.Points <= item.MaxPoints && g.OwnerID != g.ReviewerID
}

type Work struct {
	ID          string `json:"id" bson:"id"`
	Goal        int    `json:"goal" bson:"goal"`
	Title       string `json:"title" bson:"title"`
	MemberID    string `json:"memberId" bson:"memberId"`
	MemberName  string `json:"memberName" bson:"memberName"`
	Status      string `json:"status" bson:"status"`
	Evidence    string `json:"evidence,omitempty" bson:"evidence,omitempty"`
	SubmittedOn string `json:"submittedOn,omitempty" bson:"submittedOn,omitempty"`
	Points      int    `json:"points" bson:"points"`
}

type Board struct {
	ID       string `json:"-" bson:"_id"`
	Revision int64  `json:"revision" bson:"revision"`
	Goals    []Goal `json:"goals" bson:"goals"`
	Work     []Work `json:"work" bson:"work"`
}

type Action struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Goal     int    `json:"goal"`
	Text     string `json:"text"`
	Revision int64  `json:"revision"`
}

// Apply changes a task and reports whether a write is needed. A repeated action is safe.
func (b *Board) Apply(a Action, memberID, name, today, start string, owner bool) (bool, error) {
	a.Text = strings.TrimSpace(a.Text)
	for i := range b.Work {
		w := &b.Work[i]
		if w.ID != a.ID {
			continue
		}
		g := b.Goals[w.Goal]
		switch a.Kind {
		case "create":
			if w.MemberID == memberID && w.Goal == a.Goal && w.Title == a.Text {
				return false, nil
			}
		case "submit":
			if w.MemberID != memberID {
				return false, domain.ErrForbidden
			}
			if w.Status == Review && w.Evidence == a.Text {
				return false, nil
			}
			if w.Status == Draft && validText(a.Text, 1000) {
				w.Status, w.Evidence, w.SubmittedOn = Review, a.Text, today
				return true, nil
			}
		case "approve", "return":
			if w.MemberID == memberID || (!owner && g.ReviewerID != memberID) {
				return false, domain.ErrForbidden
			}
			if a.Kind == "approve" && w.Status == Done || a.Kind == "return" && w.Status == Draft {
				return false, nil
			}
			if w.Status == Review {
				if a.Revision != b.Revision {
					return false, ErrChanged
				}
				if a.Kind == "return" {
					w.Status, w.SubmittedOn = Draft, ""
				} else {
					w.Status = Done
					w.Points = item.DeliveryPoints(g.Points, w.SubmittedOn <= team.AddDays(start, g.DueDay))
				}
				return true, nil
			}
		}
		return false, ErrInput
	}
	if a.Kind != "create" {
		return false, domain.ErrNotFound
	}
	if a.Goal < 0 || a.Goal >= len(b.Goals) || len(b.Work) >= 600 || !validText(a.ID, 64) || !validText(a.Text, 200) {
		return false, ErrInput
	}
	b.Work = append(b.Work, Work{ID: a.ID, Goal: a.Goal, Title: a.Text, MemberID: memberID, MemberName: name, Status: Draft})
	return true, nil
}

func validText(s string, max int) bool { return s != "" && utf8.RuneCountInString(s) <= max }
