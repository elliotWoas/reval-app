// Package ports declares the interfaces the use cases depend on. Mongo, memory and
// Telegram implementations live at the edges.
package ports

import (
	"context"
	"strconv"
	"time"

	"taskbot/internal/domain/item"
	"taskbot/internal/domain/leave"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/stats"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/domain/weekboard"
)

// Users stores Telegram users.
type Users interface {
	GetUser(ctx context.Context, id int64) (*member.User, error)
	UpsertUser(ctx context.Context, u *member.User) error
	SetUserBlocked(ctx context.Context, id int64, blocked bool) error
	SetActiveTeam(ctx context.Context, id int64, teamID string) error
}

// Teams stores teams.
type Teams interface {
	CreateTeam(ctx context.Context, t *team.Team) error
	GetTeam(ctx context.Context, id string) (*team.Team, error)
	GetTeamByKey(ctx context.Context, key string) (*team.Team, error)
	GetTeamByGroup(ctx context.Context, chatID int64) (*team.Team, error)
	SaveTeam(ctx context.Context, t *team.Team) error
	DueTeams(ctx context.Context, now time.Time, limit int) ([]*team.Team, error)
	SetTeamRun(ctx context.Context, id string, cursor, next time.Time) error
	CountTeams(ctx context.Context) (int64, error)
}

// Memberships stores team memberships.
type Memberships interface {
	CreateMembership(ctx context.Context, m *member.Membership) error
	GetMembership(ctx context.Context, id string) (*member.Membership, error)
	// FindMembership returns the membership of a user in a team in any status, or nil.
	FindMembership(ctx context.Context, teamID string, userID int64) (*member.Membership, error)
	SaveMembership(ctx context.Context, m *member.Membership) error
	// TeamMembers returns active memberships ordered by join time.
	TeamMembers(ctx context.Context, teamID string) ([]*member.Membership, error)
	// UserMemberships returns active memberships of a user.
	UserMemberships(ctx context.Context, userID int64) ([]*member.Membership, error)
}

// Plans stores daily plans with embedded tasks.
type Plans interface {
	// FindPlan returns the plan or nil when none exists.
	FindPlan(ctx context.Context, membershipID, date string) (*plan.Plan, error)
	SavePlan(ctx context.Context, p *plan.Plan) error
	// UpdateTask atomically replaces one task inside a plan.
	UpdateTask(ctx context.Context, planID string, t task.Task) error
	TeamPlans(ctx context.Context, teamID, date string) ([]*plan.Plan, error)
	TeamPlansRange(ctx context.Context, teamID, from, to string) ([]*plan.Plan, error)
	MemberPlansRange(ctx context.Context, membershipID, from, to string) ([]*plan.Plan, error)
}

// Leaves stores day-off requests.
type Leaves interface {
	FindLeave(ctx context.Context, membershipID, date string) (*leave.Leave, error)
	GetLeave(ctx context.Context, id string) (*leave.Leave, error)
	SaveLeave(ctx context.Context, l *leave.Leave) error
	MemberLeaves(ctx context.Context, membershipID, from string) ([]*leave.Leave, error)
	TeamLeavesRange(ctx context.Context, teamID, from, to string) ([]*leave.Leave, error)
}

// Stats stores weekly statistics.
type Stats interface {
	SaveWeekly(ctx context.Context, ws []stats.Weekly) error
	FindWeekly(ctx context.Context, teamID, weekStart, membershipID string) (*stats.Weekly, error)
}

// JobRuns records executed scheduler events so a restart never repeats them.
type JobRuns interface {
	// ClaimJob records (team, kind, date) before running it. It returns false when the job
	// already finished. An unfinished job (crash mid-run) is returned as claimable again;
	// outbox dedup keys keep its messages from being sent twice.
	ClaimJob(ctx context.Context, teamID, kind, date string) (bool, error)
	FinishJob(ctx context.Context, teamID, kind, date string) error
}

// ReportMsg remembers a group/owner report message so later changes edit it.
type ReportMsg struct {
	ID        string `bson:"_id"` // team:date:kind:chat
	TeamID    string `bson:"teamId"`
	Date      string `bson:"date"`
	Kind      string `bson:"kind"`
	ChatID    int64  `bson:"chatId"`
	MessageID int    `bson:"messageId"`
	Pinned    bool   `bson:"pinned"`
}

// ReportMsgID builds the id of a report message.
func ReportMsgID(teamID, date, kind string, chatID int64) string {
	return teamID + ":" + date + ":" + kind + ":" + strconv.FormatInt(chatID, 10)
}

// ReportMsgs stores report message ids.
type ReportMsgs interface {
	SaveReportMsg(ctx context.Context, r ReportMsg) error
	FindReportMsg(ctx context.Context, teamID, date, kind string, chatID int64) (*ReportMsg, error)
	MigrateChat(ctx context.Context, from, to int64) error
}

// Items stores team backlog items.
type Items interface {
	CreateItem(ctx context.Context, it *item.Item) error
	// GetItem returns domain.ErrNotFound when missing.
	GetItem(ctx context.Context, id string) (*item.Item, error)
	// SaveItem returns item.ErrChanged if another writer saved the item first.
	SaveItem(ctx context.Context, it *item.Item) error
	// TeamItems returns the team's items that are not archived; done items only when finished at or
	// after doneSince.
	TeamItems(ctx context.Context, teamID string, doneSince time.Time) ([]*item.Item, error)
	// ItemPointTotals sums live awards by completion time, including archived items.
	ItemPointTotals(ctx context.Context, teamID, membershipID string, from, currentStart, until time.Time) (item.PointTotals, error)
	// MissedDeadlines returns open items of every team whose pick-up or due date is before the
	// given YYYY-MM-DD and whose alert has not been sent.
	MissedDeadlines(ctx context.Context, before string) ([]*item.Item, error)
}

// Store groups all repositories.
type Store interface {
	GetWeekBoard(ctx context.Context, id string) (*weekboard.Board, error)
	SaveWeekBoard(ctx context.Context, b *weekboard.Board) error
	WeekBoardPoints(ctx context.Context, teamID, membershipID string) (int, error)
	Items
	Users
	Teams
	Memberships
	Plans
	Leaves
	Stats
	JobRuns
	ReportMsgs
}

// PlanRow is one member's line in a day view.
type PlanRow struct {
	Member  *member.Membership
	Plan    *plan.Plan   // nil when nothing was sent
	Leave   *leave.Leave // effective leave of that day, or nil
	Blocked bool         // the user blocked the bot
}

// OnFullLeave reports whether the row is a full day off.
func (r PlanRow) OnFullLeave() bool { return r.Leave != nil && !r.Leave.Half }

// DayView is everything needed to render the team plan or the day summary.
type DayView struct {
	Team             *team.Team
	Date             string
	Rows             []PlanRow
	RemindGroupSetup bool // show "group not connected" hint to the owner
}

// MemberWeek is a member's weekly stat with the previous week for comparison.
type MemberWeek struct {
	Member *member.Membership
	This   stats.Weekly
	Prev   *stats.Weekly
}

// WeekView is everything needed to render the weekly report.
type WeekView struct {
	Team      *team.Team
	WeekStart string
	WeekEnd   string
	TeamWeek  stats.Weekly
	PrevTeam  *stats.Weekly
	Members   []MemberWeek
}

// LeaveRow is one leave with its member.
type LeaveRow struct {
	Member *member.Membership
	Leave  *leave.Leave
}

// Notifier sends messages to people other than the current chat. Implementations render
// localized text and queue messages; they never block on Telegram.
type Notifier interface {
	MorningRequest(ctx context.Context, t *team.Team, m *member.Membership, date string, carry int) error
	PlanReminder(ctx context.Context, t *team.Team, m *member.Membership, date string) error
	TeamPlan(ctx context.Context, v DayView, edit bool) error
	LatePlan(ctx context.Context, t *team.Team, m *member.Membership, p *plan.Plan) error
	Checkin(ctx context.Context, t *team.Team, m *member.Membership, p *plan.Plan, index int) error
	EveningRequest(ctx context.Context, t *team.Team, m *member.Membership, p *plan.Plan) error
	ReportReminder(ctx context.Context, t *team.Team, m *member.Membership, date string) error
	DaySummary(ctx context.Context, v DayView, edit bool) error
	WeeklyReport(ctx context.Context, v WeekView, toGroup bool) error
	WeeklyReportTo(ctx context.Context, v WeekView, chatID int64, owner bool, mw *MemberWeek) error
	LeaveDigest(ctx context.Context, t *team.Team, weekStart string, rows []LeaveRow) error
	StuckAlert(ctx context.Context, t *team.Team, m *member.Membership, p *plan.Plan, taskID int) error
	JoinRequest(ctx context.Context, t *team.Team, m *member.Membership) error
	JoinDecision(ctx context.Context, t *team.Team, m *member.Membership, approved bool) error
	MemberJoined(ctx context.Context, t *team.Team, m *member.Membership) error
	MemberLeft(ctx context.Context, t *team.Team, m *member.Membership) error
	MemberRemoved(ctx context.Context, t *team.Team, m *member.Membership) error
	LeaveRequested(ctx context.Context, t *team.Team, m *member.Membership, ls []*leave.Leave) error
	LeaveCancelled(ctx context.Context, t *team.Team, m *member.Membership, l *leave.Leave) error
	LeaveDecision(ctx context.Context, t *team.Team, m *member.Membership, l *leave.Leave) error
	OwnerNote(ctx context.Context, t *team.Team, m *member.Membership, p *plan.Plan, taskID int, note string) error
	TransferRequest(ctx context.Context, t *team.Team, to *member.Membership) error
	TransferDone(ctx context.Context, t *team.Team, oldOwnerID int64, to *member.Membership) error
	GroupConnected(ctx context.Context, t *team.Team) error
	GroupLost(ctx context.Context, t *team.Team) error
	ManualReminder(ctx context.Context, t *team.Team, m *member.Membership, date string) error
	AskPlanNow(ctx context.Context, t *team.Team, m *member.Membership, date string) error
	// ItemNotice tells "to" about a board change made by actor (kind: assigned, unassigned,
	// picked, released, review, done, reopened, awarded, pick_missed, due_missed, due_missed_owner).
	ItemNotice(ctx context.Context, t *team.Team, it *item.Item, kind string, actor, to *member.Membership) error
}

// Locker provides a leader lock so only one instance polls and schedules.
type Locker interface {
	AcquireLock(ctx context.Context, name, owner string, ttl time.Duration) (bool, error)
	ReleaseLock(ctx context.Context, name, owner string) error
}
