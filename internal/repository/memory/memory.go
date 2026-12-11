// Package memory is an in-memory implementation of every store, used by unit tests and
// simulations. Values are copied through BSON so behaviour matches the Mongo store.
package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"taskbot/internal/domain"
	"taskbot/internal/domain/item"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/stats"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/domain/weekboard"
	"taskbot/internal/outbox"
	"taskbot/internal/platform/idgen"
	"taskbot/internal/transport/telegram/fsm"
	"taskbot/internal/usecase/ports"
)

// Store keeps everything in maps.
type Store struct {
	mu         sync.Mutex
	users      map[int64]*member.User
	teams      map[string]*team.Team
	members    map[string]*member.Membership
	plans      map[string]*plan.Plan
	leaves     map[string]*leave.Leave
	items      map[string]*item.Item
	weekly     map[string]*stats.Weekly
	weekBoards map[string]*weekboard.Board
	jobs       map[string]bool // key → done
	reports    map[string]*ports.ReportMsg
	sessions   map[int64]*fsm.Session
	locks      map[string]lockRec
	outbox     map[string]*outbox.Item
	dedup      map[string]bool
	seq        int
	order      map[string]int
}

type lockRec struct {
	owner string
	until time.Time
}

// New creates an empty store.
func New() *Store {
	return &Store{
		users: map[int64]*member.User{}, teams: map[string]*team.Team{}, members: map[string]*member.Membership{},
		plans: map[string]*plan.Plan{}, leaves: map[string]*leave.Leave{}, items: map[string]*item.Item{}, weekly: map[string]*stats.Weekly{},
		jobs: map[string]bool{}, reports: map[string]*ports.ReportMsg{}, sessions: map[int64]*fsm.Session{},
		weekBoards: map[string]*weekboard.Board{},
		locks:      map[string]lockRec{}, outbox: map[string]*outbox.Item{}, dedup: map[string]bool{}, order: map[string]int{},
	}
}

func clone[T any](v *T) *T {
	if v == nil {
		return nil
	}
	raw, err := bson.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := bson.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return &out
}

// ---- users

func (s *Store) GetUser(_ context.Context, id int64) (*member.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return clone(u), nil
}

func (s *Store) UpsertUser(_ context.Context, u *member.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[u.ID] = clone(u)
	return nil
}

func (s *Store) SetUserBlocked(_ context.Context, id int64, blocked bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[id]; ok {
		u.Blocked = blocked
	}
	return nil
}

func (s *Store) SetActiveTeam(_ context.Context, id int64, teamID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[id]; ok {
		u.ActiveTeam = teamID
	}
	return nil
}

// ---- teams

func (s *Store) CreateTeam(_ context.Context, t *team.Team) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.teams {
		if o.InviteKey == t.InviteKey {
			return domain.ErrDuplicate
		}
	}
	s.teams[t.ID] = clone(t)
	return nil
}

func (s *Store) GetTeam(_ context.Context, id string) (*team.Team, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.teams[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return clone(t), nil
}

func (s *Store) GetTeamByKey(_ context.Context, key string) (*team.Team, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.teams {
		if t.InviteKey == key {
			return clone(t), nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *Store) GetTeamByGroup(_ context.Context, chatID int64) (*team.Team, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.teams {
		if t.GroupChatID == chatID {
			return clone(t), nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *Store) SaveTeam(_ context.Context, t *team.Team) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.teams[t.ID]; !ok {
		return domain.ErrNotFound
	}
	s.teams[t.ID] = clone(t)
	return nil
}

func (s *Store) DueTeams(_ context.Context, now time.Time, limit int) ([]*team.Team, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*team.Team
	for _, t := range s.teams {
		if !t.NextRunAt.After(now) {
			out = append(out, clone(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NextRunAt.Before(out[j].NextRunAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) SetTeamRun(_ context.Context, id string, cursor, next time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.teams[id]; ok {
		t.Cursor, t.NextRunAt = cursor, next
	}
	return nil
}

func (s *Store) CountTeams(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.teams)), nil
}

// ---- memberships

func (s *Store) CreateMembership(_ context.Context, m *member.Membership) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.members {
		if o.TeamID == m.TeamID && o.UserID == m.UserID {
			return domain.ErrDuplicate
		}
	}
	s.members[m.ID] = clone(m)
	s.seq++
	s.order[m.ID] = s.seq
	return nil
}

func (s *Store) GetMembership(_ context.Context, id string) (*member.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return clone(m), nil
}

func (s *Store) FindMembership(_ context.Context, teamID string, userID int64) (*member.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.members {
		if m.TeamID == teamID && m.UserID == userID {
			return clone(m), nil
		}
	}
	return nil, nil
}

func (s *Store) SaveMembership(_ context.Context, m *member.Membership) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.members[m.ID] = clone(m)
	return nil
}

func (s *Store) sortedMembers(filter func(*member.Membership) bool) []*member.Membership {
	var out []*member.Membership
	for _, m := range s.members {
		if filter(m) {
			out = append(out, clone(m))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].JoinedAt.Equal(out[j].JoinedAt) {
			return out[i].JoinedAt.Before(out[j].JoinedAt)
		}
		return s.order[out[i].ID] < s.order[out[j].ID]
	})
	return out
}

func (s *Store) TeamMembers(_ context.Context, teamID string) ([]*member.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedMembers(func(m *member.Membership) bool { return m.TeamID == teamID && m.Active() }), nil
}

func (s *Store) UserMemberships(_ context.Context, userID int64) ([]*member.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedMembers(func(m *member.Membership) bool { return m.UserID == userID && m.Active() }), nil
}

// ---- plans

func (s *Store) FindPlan(_ context.Context, membershipID, date string) (*plan.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.plans[plan.ID(membershipID, date)]), nil
}

func (s *Store) SavePlan(_ context.Context, p *plan.Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[p.ID] = clone(p)
	return nil
}

func (s *Store) UpdateTask(_ context.Context, planID string, t task.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[planID]
	if !ok {
		return domain.ErrNotFound
	}
	for i := range p.Tasks {
		if p.Tasks[i].ID == t.ID {
			p.Tasks[i] = *clone(&t)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (s *Store) plansWhere(f func(*plan.Plan) bool) []*plan.Plan {
	var out []*plan.Plan
	for _, p := range s.plans {
		if f(p) {
			out = append(out, clone(p))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) TeamPlans(_ context.Context, teamID, date string) ([]*plan.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plansWhere(func(p *plan.Plan) bool { return p.TeamID == teamID && p.Date == date }), nil
}

func (s *Store) TeamPlansRange(_ context.Context, teamID, from, to string) ([]*plan.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plansWhere(func(p *plan.Plan) bool { return p.TeamID == teamID && p.Date >= from && p.Date <= to }), nil
}

func (s *Store) MemberPlansRange(_ context.Context, membershipID, from, to string) ([]*plan.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plansWhere(func(p *plan.Plan) bool { return p.MembershipID == membershipID && p.Date >= from && p.Date <= to }), nil
}

// ---- leaves

func (s *Store) FindLeave(_ context.Context, membershipID, date string) (*leave.Leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.leaves[leave.ID(membershipID, date)]), nil
}

func (s *Store) GetLeave(_ context.Context, id string) (*leave.Leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.leaves[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return clone(l), nil
}

func (s *Store) SaveLeave(_ context.Context, l *leave.Leave) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaves[l.ID] = clone(l)
	return nil
}

func (s *Store) leavesWhere(f func(*leave.Leave) bool) []*leave.Leave {
	var out []*leave.Leave
	for _, l := range s.leaves {
		if f(l) {
			out = append(out, clone(l))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) MemberLeaves(_ context.Context, membershipID, from string) ([]*leave.Leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leavesWhere(func(l *leave.Leave) bool { return l.MembershipID == membershipID && l.Date >= from }), nil
}

func (s *Store) TeamLeavesRange(_ context.Context, teamID, from, to string) ([]*leave.Leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leavesWhere(func(l *leave.Leave) bool { return l.TeamID == teamID && l.Date >= from && l.Date <= to }), nil
}

// ---- stats

func (s *Store) SaveWeekly(_ context.Context, ws []stats.Weekly) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range ws {
		s.weekly[ws[i].ID] = clone(&ws[i])
	}
	return nil
}

func (s *Store) FindWeekly(_ context.Context, teamID, weekStart, membershipID string) (*stats.Weekly, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.weekly[stats.ID(teamID, weekStart, membershipID)]), nil
}

// ---- job runs

func (s *Store) ClaimJob(_ context.Context, teamID, kind, date string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := teamID + ":" + kind + ":" + date
	if done, ok := s.jobs[k]; ok && done {
		return false, nil
	}
	s.jobs[k] = false
	return true, nil
}

func (s *Store) FinishJob(_ context.Context, teamID, kind, date string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[teamID+":"+kind+":"+date] = true
	return nil
}

// ---- report messages

func (s *Store) SaveReportMsg(_ context.Context, r ports.ReportMsg) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = ports.ReportMsgID(r.TeamID, r.Date, r.Kind, r.ChatID)
	s.reports[r.ID] = &r
	return nil
}

func (s *Store) FindReportMsg(_ context.Context, teamID, date, kind string, chatID int64) (*ports.ReportMsg, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reports[ports.ReportMsgID(teamID, date, kind, chatID)]
	if !ok {
		return nil, nil
	}
	c := *r
	return &c, nil
}

func (s *Store) MigrateChat(_ context.Context, from, to int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.reports {
		if r.ChatID == from {
			delete(s.reports, id)
		}
	}
	for _, t := range s.teams {
		if t.GroupChatID == from {
			t.GroupChatID = to
		}
	}
	return nil
}

// ---- sessions

func (s *Store) GetSession(_ context.Context, userID int64) (*fsm.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.sessions[userID]), nil
}

func (s *Store) SaveSession(_ context.Context, ss *fsm.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[ss.UserID] = clone(ss)
	return nil
}

func (s *Store) DeleteSession(_ context.Context, userID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, userID)
	return nil
}

// ---- locks

func (s *Store) AcquireLock(_ context.Context, name, owner string, ttl time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if l, ok := s.locks[name]; ok && l.owner != owner && l.until.After(now) {
		return false, nil
	}
	s.locks[name] = lockRec{owner: owner, until: now.Add(ttl)}
	return true, nil
}

func (s *Store) ReleaseLock(_ context.Context, name, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.locks[name]; ok && l.owner == owner {
		delete(s.locks, name)
	}
	return nil
}

// ---- outbox

func (s *Store) Enqueue(_ context.Context, items ...outbox.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range items {
		it := items[i]
		if it.Dedup != "" {
			if s.dedup[it.Dedup] {
				continue
			}
			s.dedup[it.Dedup] = true
		}
		if it.ID == "" {
			it.ID = idgen.ID()
		}
		if it.Status == "" {
			it.Status = outbox.StatusPending
		}
		s.seq++
		s.order[it.ID] = s.seq
		s.outbox[it.ID] = &it
	}
	return nil
}

func (s *Store) Due(_ context.Context, now time.Time, limit int) ([]outbox.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []outbox.Item
	for _, it := range s.outbox {
		if it.Status == outbox.StatusPending && !it.NotBefore.After(now) {
			out = append(out, *it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return s.order[out[i].ID] < s.order[out[j].ID] })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) MarkSent(_ context.Context, id string, messageID int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.outbox[id]; ok {
		it.Status, it.MessageID, it.SentAt = outbox.StatusSent, messageID, at
		it.Attempts++
	}
	return nil
}

func (s *Store) MarkRetry(_ context.Context, id string, notBefore time.Time, errText string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.outbox[id]; ok {
		it.Attempts++
		it.NotBefore, it.Error = notBefore, errText
	}
	return nil
}

func (s *Store) MarkFailed(_ context.Context, id string, errText string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if it, ok := s.outbox[id]; ok {
		it.Attempts++
		it.Status, it.Error = outbox.StatusFailed, errText
	}
	return nil
}

func (s *Store) RetargetChat(_ context.Context, from, to int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.outbox {
		if it.ChatID == from && it.Status == outbox.StatusPending {
			it.ChatID = to
			it.EditMessageID = 0
		}
	}
	return nil
}

func (s *Store) CountPending(_ context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for _, it := range s.outbox {
		if it.Status == outbox.StatusPending {
			n++
		}
	}
	return n, nil
}

func (s *Store) PurgeSent(_ context.Context, before time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, it := range s.outbox {
		if it.Status != outbox.StatusPending && it.CreatedAt.Before(before) {
			delete(s.outbox, id)
		}
	}
	return nil
}

// Outbox returns a copy of all queue items in insertion order (test helper).
func (s *Store) Outbox() []outbox.Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]outbox.Item, 0, len(s.outbox))
	for _, it := range s.outbox {
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool { return s.order[out[i].ID] < s.order[out[j].ID] })
	return out
}

var _ ports.Store = (*Store)(nil)
var _ outbox.Store = (*Store)(nil)
var _ fsm.Store = (*Store)(nil)
var _ ports.Locker = (*Store)(nil)

// ---- backlog items

func (s *Store) CreateItem(_ context.Context, it *item.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[it.ID]; ok {
		return domain.ErrDuplicate
	}
	s.items[it.ID] = clone(it)
	return nil
}

func (s *Store) GetItem(_ context.Context, id string) (*item.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return clone(it), nil
}

func (s *Store) SaveItem(_ context.Context, it *item.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.items[it.ID]
	if current == nil || current.Revision != it.Revision {
		return item.ErrChanged
	}
	it.Revision++
	s.items[it.ID] = clone(it)
	return nil
}

func (s *Store) TeamItems(_ context.Context, teamID string, doneSince time.Time) ([]*item.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*item.Item
	for _, it := range s.items {
		if it.TeamID != teamID || it.Archived {
			continue
		}
		if it.Status == item.Done && (it.DoneAt == nil || it.DoneAt.Before(doneSince)) {
			continue
		}
		out = append(out, clone(it))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *Store) ItemPointTotals(_ context.Context, teamID, membershipID string, from, currentStart, until time.Time) (item.PointTotals, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var totals item.PointTotals
	for _, it := range s.items {
		if it.TeamID != teamID || it.AssigneeID != membershipID || it.Status != item.Done || it.Awarded == nil ||
			it.DoneAt == nil || !it.DoneAt.Before(until) {
			continue
		}
		totals.Total += *it.Awarded
		if !it.DoneAt.Before(currentStart) {
			totals.Current += *it.Awarded
		} else if !it.DoneAt.Before(from) {
			totals.Previous += *it.Awarded
		}
	}
	return totals, nil
}

func (s *Store) MissedDeadlines(_ context.Context, before string) ([]*item.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*item.Item
	for _, it := range s.items {
		if it.Archived || it.Status == item.Done {
			continue
		}
		pick := it.AssigneeID == "" && it.PickBy != "" && it.PickBy < before && !it.PickAlerted
		due := it.AssigneeID != "" && it.DueDate != "" && it.DueDate < before && !it.DueAlerted
		if pick || due {
			out = append(out, clone(it))
		}
	}
	return out, nil
}
