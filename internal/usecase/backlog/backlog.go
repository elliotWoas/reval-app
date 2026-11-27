// Package backlog manages the team board: the owner defines items, assigns them or leaves them
// open, members pick open items, and items move across to do → in progress → review → done.
// Callers resolve and authorize the team membership first (membership.Context); every method
// re-checks the role it needs.
package backlog

import (
	"context"
	"slices"
	"time"

	"taskbot/internal/domain"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/platform/idgen"
	"taskbot/internal/usecase/membership"
	"taskbot/internal/usecase/ports"
)

// DoneWindow is how long finished items stay on the board.
const DoneWindow = 14 * 24 * time.Hour

// Service runs the board.
type Service struct {
	st     ports.Store
	clock  clock.Clock
	notify ports.Notifier
}

// New creates the service.
func New(st ports.Store, c clock.Clock, n ports.Notifier) *Service {
	return &Service{st: st, clock: c, notify: n}
}

// Board is everything the board screen shows.
type Board struct {
	Items   []*item.Item
	Members []*member.Membership // active members, for names and assigning
}

func isOwner(tm membership.TeamMember) bool { return tm.Team.OwnerID == tm.Member.UserID }

// Board returns open items and items finished in the last two weeks, in board order.
func (s *Service) Board(ctx context.Context, tm membership.TeamMember) (Board, error) {
	items, err := s.st.TeamItems(ctx, tm.Team.ID, s.clock.Now().Add(-DoneWindow))
	if err != nil {
		return Board{}, err
	}
	item.SortBoard(items)
	members, err := s.st.TeamMembers(ctx, tm.Team.ID)
	if err != nil {
		return Board{}, err
	}
	return Board{Items: items, Members: members}, nil
}

// load returns an item of the team.
func (s *Service) load(ctx context.Context, t *team.Team, itemID string) (*item.Item, error) {
	it, err := s.st.GetItem(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if it.TeamID != t.ID {
		return nil, domain.ErrNotFound
	}
	return it, nil
}

// activeMember returns an active membership of the team by id.
func (s *Service) activeMember(ctx context.Context, t *team.Team, membershipID string) (*member.Membership, error) {
	m, err := s.st.GetMembership(ctx, membershipID)
	if err != nil || m.TeamID != t.ID || !m.Active() {
		return nil, item.ErrNotMember
	}
	return m, nil
}

func (s *Service) checkCapacity(ctx context.Context, t *team.Team, membershipID string) error {
	items, err := s.st.TeamItems(ctx, t.ID, s.clock.Now())
	if err != nil {
		return err
	}
	n := 0
	for _, it := range items {
		if it.AssigneeID == membershipID && it.Open() {
			n++
		}
	}
	if n >= item.OpenPerMember {
		return item.ErrTooMany
	}
	return nil
}

func (s *Service) owner(ctx context.Context, t *team.Team) *member.Membership {
	m, err := s.st.FindMembership(ctx, t.ID, t.OwnerID)
	if err != nil {
		return nil
	}
	return m
}

func (s *Service) member(ctx context.Context, id string) *member.Membership {
	if id == "" {
		return nil
	}
	m, err := s.st.GetMembership(ctx, id)
	if err != nil {
		return nil
	}
	return m
}

// Create adds an item (owner only). assigneeID may be empty to leave it open for anyone.
func (s *Service) Create(ctx context.Context, tm membership.TeamMember, f item.Fields, assigneeID string) (*item.Item, error) {
	if !isOwner(tm) {
		return nil, domain.ErrNotOwner
	}
	f, err := f.Normalize()
	if err != nil {
		return nil, err
	}
	var assignee *member.Membership
	if assigneeID != "" {
		if assignee, err = s.activeMember(ctx, tm.Team, assigneeID); err != nil {
			return nil, err
		}
		if err := s.checkCapacity(ctx, tm.Team, assigneeID); err != nil {
			return nil, err
		}
	}
	now := s.clock.Now()
	it := &item.Item{ID: idgen.ID(), TeamID: tm.Team.ID, Status: item.Todo, AssigneeID: assigneeID, CreatedBy: tm.Member.UserID, CreatedAt: now}
	it.Apply(f, now)
	if err := s.st.CreateItem(ctx, it); err != nil {
		return nil, err
	}
	if assignee != nil {
		_ = s.notify.ItemNotice(ctx, tm.Team, it, "assigned", tm.Member, assignee)
	}
	return it, nil
}

// Update changes the fields of an item (owner only).
func (s *Service) Update(ctx context.Context, tm membership.TeamMember, itemID string, f item.Fields) (*item.Item, error) {
	if !isOwner(tm) {
		return nil, domain.ErrNotOwner
	}
	f, err := f.Normalize()
	if err != nil {
		return nil, err
	}
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if it.Archived {
		return nil, item.ErrClosed
	}
	it.Apply(f, s.clock.Now())
	return it, s.st.SaveItem(ctx, it)
}

// Assign gives an item to a member, or makes it open again with an empty id (owner only).
// Work in progress that loses its owner goes back to "to do".
func (s *Service) Assign(ctx context.Context, tm membership.TeamMember, itemID, membershipID string) (*item.Item, error) {
	if !isOwner(tm) {
		return nil, domain.ErrNotOwner
	}
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if it.AssigneeID == membershipID {
		return it, nil
	}
	if !it.Open() {
		return nil, item.ErrClosed
	}
	var next *member.Membership
	if membershipID != "" {
		if next, err = s.activeMember(ctx, tm.Team, membershipID); err != nil {
			return nil, err
		}
		if err := s.checkCapacity(ctx, tm.Team, membershipID); err != nil {
			return nil, err
		}
	}
	prev := s.member(ctx, it.AssigneeID)
	now := s.clock.Now()
	it.AssigneeID = membershipID
	if membershipID == "" {
		_ = it.Move(item.Todo, now)
	}
	it.UpdatedAt = now
	if err := s.st.SaveItem(ctx, it); err != nil {
		return nil, err
	}
	if prev != nil {
		_ = s.notify.ItemNotice(ctx, tm.Team, it, "unassigned", tm.Member, prev)
	}
	if next != nil {
		_ = s.notify.ItemNotice(ctx, tm.Team, it, "assigned", tm.Member, next)
	}
	return it, nil
}

// Pick lets any active member take an open, unassigned item. Two members picking at once:
// exactly one wins, the other gets ErrTaken.
func (s *Service) Pick(ctx context.Context, tm membership.TeamMember, itemID string) (*item.Item, error) {
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if !it.Open() {
		return nil, item.ErrClosed
	}
	if it.AssigneeID == tm.Member.ID {
		return it, nil
	}
	if it.AssigneeID != "" {
		return nil, item.ErrTaken
	}
	if err := s.checkCapacity(ctx, tm.Team, tm.Member.ID); err != nil {
		return nil, err
	}
	ok, err := s.st.ClaimItem(ctx, it.ID, tm.Member.ID, s.clock.Now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, item.ErrTaken
	}
	if it, err = s.load(ctx, tm.Team, itemID); err != nil {
		return nil, err
	}
	_ = s.notify.ItemNotice(ctx, tm.Team, it, "picked", tm.Member, s.owner(ctx, tm.Team))
	return it, nil
}

// Release gives an item back to the open pool (its assignee only).
func (s *Service) Release(ctx context.Context, tm membership.TeamMember, itemID string) (*item.Item, error) {
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if it.AssigneeID != tm.Member.ID {
		return nil, item.ErrNotYours
	}
	if !it.Open() {
		return nil, item.ErrClosed
	}
	now := s.clock.Now()
	it.AssigneeID = ""
	_ = it.Move(item.Todo, now)
	it.UpdatedAt = now
	if err := s.st.SaveItem(ctx, it); err != nil {
		return nil, err
	}
	_ = s.notify.ItemNotice(ctx, tm.Team, it, "released", tm.Member, s.owner(ctx, tm.Team))
	return it, nil
}

// Move changes the column (the assignee or the owner). The owner hears about review and done;
// the assignee hears when the owner reopens finished work.
func (s *Service) Move(ctx context.Context, tm membership.TeamMember, itemID, status string) (*item.Item, error) {
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if it.AssigneeID != tm.Member.ID && !isOwner(tm) {
		return nil, item.ErrNotYours
	}
	from := it.Status
	if err := it.Move(status, s.clock.Now()); err != nil {
		return nil, err
	}
	if from == status {
		return it, nil
	}
	if err := s.st.SaveItem(ctx, it); err != nil {
		return nil, err
	}
	switch {
	case status == item.Review || status == item.Done:
		_ = s.notify.ItemNotice(ctx, tm.Team, it, status, tm.Member, s.owner(ctx, tm.Team))
	case from == item.Done || from == item.Review:
		_ = s.notify.ItemNotice(ctx, tm.Team, it, "reopened", tm.Member, s.member(ctx, it.AssigneeID))
	}
	return it, nil
}

// Check ticks or unticks one line of the definition of done (the assignee or the owner).
func (s *Service) Check(ctx context.Context, tm membership.TeamMember, itemID string, index int, done bool) (*item.Item, error) {
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return nil, err
	}
	if it.AssigneeID != tm.Member.ID && !isOwner(tm) {
		return nil, item.ErrNotYours
	}
	if it.Archived {
		return nil, item.ErrClosed
	}
	if index < 0 || index >= len(it.Checklist) {
		return nil, domain.ErrNotFound
	}
	it.Checklist[index].Done = done
	it.UpdatedAt = s.clock.Now()
	return it, s.st.SaveItem(ctx, it)
}

// Archive removes an item from the board (owner only). Its history in daily plans stays.
func (s *Service) Archive(ctx context.Context, tm membership.TeamMember, itemID string) error {
	if !isOwner(tm) {
		return domain.ErrNotOwner
	}
	it, err := s.load(ctx, tm.Team, itemID)
	if err != nil {
		return err
	}
	it.Archived = true
	it.UpdatedAt = s.clock.Now()
	return s.st.SaveItem(ctx, it)
}

// MyOpen returns the member's unfinished items in board order.
func (s *Service) MyOpen(ctx context.Context, t *team.Team, m *member.Membership) ([]*item.Item, error) {
	items, err := s.st.TeamItems(ctx, t.ID, s.clock.Now())
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(it *item.Item) bool { return it.AssigneeID != m.ID || !it.Open() })
	item.SortBoard(items)
	return items, nil
}

// PlanTasks turns the member's items into tasks for today's plan, skipping items already in it.
// With ids empty, every open item of the member is used; otherwise only those (they must be the
// member's own open items).
func (s *Service) PlanTasks(ctx context.Context, t *team.Team, m *member.Membership, ids []string, have []task.Task) ([]task.Task, error) {
	mine, err := s.MyOpen(ctx, t, m)
	if err != nil {
		return nil, err
	}
	inPlan := map[string]bool{}
	for _, tk := range have {
		if tk.ItemID != "" {
			inPlan[tk.ItemID] = true
		}
	}
	byID := map[string]*item.Item{}
	for _, it := range mine {
		byID[it.ID] = it
	}
	var pick []*item.Item
	if len(ids) == 0 {
		pick = mine
	} else {
		for _, id := range ids {
			it := byID[id]
			if it == nil {
				return nil, item.ErrNotYours
			}
			pick = append(pick, it)
		}
	}
	var out []task.Task
	for _, it := range pick {
		if inPlan[it.ID] {
			continue
		}
		inPlan[it.ID] = true
		out = append(out, task.Task{
			Text: it.Title, Important: it.Priority != item.Normal, Progress: -1, Source: task.SourceNew, ItemID: it.ID,
		})
	}
	return out, nil
}
