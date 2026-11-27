// Package views renders messages (text + keyboard) shared by handlers and the notifier.
// Every user-facing string comes from the locale bundle.
package views

import (
	"fmt"
	"strings"

	"taskbot/internal/config"
	"taskbot/internal/domain/member"
	"taskbot/internal/domain/plan"
	"taskbot/internal/domain/task"
	"taskbot/internal/domain/team"
	"taskbot/internal/platform/i18n"
	"taskbot/internal/render"
	cb "taskbot/internal/transport/telegram/callbackdata"
	kb "taskbot/internal/transport/telegram/keyboards"
	"taskbot/internal/usecase/ports"
)

// V renders views.
type V struct {
	T       *i18n.Bundle
	Cfg     *config.Config
	BotName string // username without @
}

// Msg is a rendered message.
type Msg struct {
	Text   string
	Markup string
}

// T is a shortcut to the bundle.
func (v *V) t(key string, kv ...any) string { return v.T.T(key, kv...) }

// Header prefixes the team name when the user is in several teams.
func (v *V) Header(t *team.Team, multi bool) string {
	if !multi || t == nil {
		return ""
	}
	return v.t("common.team_header", "team", t.Name) + "\n"
}

// InviteLink builds the deep link that joins a team in one tap.
func (v *V) InviteLink(key string) string {
	return fmt.Sprintf("https://t.me/%s?start=%s", v.BotName, key)
}

// GroupLink builds the "add me to a group" link.
func (v *V) GroupLink(teamID string) string {
	return fmt.Sprintf("https://t.me/%s?startgroup=%s", v.BotName, teamID)
}

// StatusIcon returns the icon of a final status.
func StatusIcon(final string) string {
	switch final {
	case task.Done:
		return "✅"
	case task.Partial:
		return "◑"
	case task.NotDone:
		return "❌"
	}
	return "⏳"
}

// TaskLine renders one task with its number.
func (v *V) TaskLine(n int, t task.Task, withStatus bool) string {
	var b strings.Builder
	if withStatus {
		b.WriteString(StatusIcon(t.EffectiveFinal()) + " ")
	}
	b.WriteString(render.Num(n) + ". " + t.Text)
	if t.Important {
		b.WriteString(" ⭐")
	}
	if t.Source == task.SourceCarried {
		b.WriteString(" ↩️")
	}
	if withStatus && t.EffectiveFinal() == "" && t.Progress > 0 {
		b.WriteString(" (" + render.Num(t.Progress) + "٪)")
	}
	if t.AddedLate {
		b.WriteString(" " + v.t("plan.tag_added_late"))
	}
	return b.String()
}

// TaskList renders numbered tasks.
func (v *V) TaskList(ts []task.Task, withStatus bool) string {
	lines := make([]string, 0, len(ts))
	for i, t := range ts {
		lines = append(lines, v.TaskLine(i+1, t, withStatus))
	}
	return strings.Join(lines, "\n")
}

// MorningRequest is the 9:00 message.
func (v *V) MorningRequest(t *team.Team, m *member.Membership, date string, carry, board int, multi bool) Msg {
	text := v.Header(t, multi) + v.t("cycle.morning", "name", m.DisplayName, "date", render.Date(date), "deadline", render.Time(t.Schedule.Deadline))
	var rows [][]kb.Btn
	if board > 0 {
		rows = append(rows, []kb.Btn{kb.B(v.t("board.btn_morning", "n", render.Num(board)), cb.Encode(cb.Board, t.ID))})
	}
	if carry > 0 {
		rows = append(rows, []kb.Btn{kb.B(v.t("cycle.btn_carry", "n", render.Num(carry)), cb.Encode(cb.Carry, t.ID))})
	}
	rows = append(rows, []kb.Btn{kb.B(v.t("cycle.btn_leave_today"), cb.Encode(cb.LeaveStart, t.ID))})
	return Msg{text, kb.Inline(rows...)}
}

// PlanPreview asks to confirm parsed tasks.
func (v *V) PlanPreview(t *team.Team, ts []task.Task, multi bool) Msg {
	text := v.Header(t, multi) + v.t("plan.preview", "n", render.Num(len(ts))) + "\n" + v.TaskList(ts, false)
	return Msg{text, kb.Inline(
		[]kb.Btn{kb.B(v.t("plan.btn_save"), cb.Encode(cb.PlanPreview, "save")), kb.B(v.t("plan.btn_edit"), cb.Encode(cb.PlanPreview, "edit")), kb.B(v.t("plan.btn_add"), cb.Encode(cb.PlanPreview, "add"))},
		[]kb.Btn{kb.B(v.t("common.cancel"), cb.Encode(cb.Cancel))},
	)}
}

// TodayPlan shows a member's plan of today with quick actions.
func (v *V) TodayPlan(t *team.Team, p *plan.Plan, windowOpen, multi bool) Msg {
	head := v.Header(t, multi) + v.t("plan.today_title", "date", render.Date(p.Date))
	if p.Status == plan.StatusLate {
		head += " " + v.t("plan.tag_late")
	}
	text := head + "\n" + v.TaskList(p.Tasks, true)
	var done []kb.Btn
	for i, tk := range p.Tasks {
		if tk.EffectiveFinal() != task.Done {
			done = append(done, kb.B("✅ "+render.Num(i+1), cb.Encode(cb.PlanView, "done", p.ID, fmt.Sprint(tk.ID))))
		}
	}
	rows := kb.Grid(done, 4)
	actions := []kb.Btn{kb.B(v.t("plan.btn_add_task"), cb.Encode(cb.PlanView, "add", t.ID))}
	if windowOpen {
		actions = append(actions, kb.B(v.t("plan.btn_edit_all"), cb.Encode(cb.PlanView, "edit", t.ID)))
	}
	rows = append(rows, actions, []kb.Btn{kb.B(v.t("checkin.btn_stuck"), cb.Encode(cb.Checkin, "stuck", p.ID))})
	if len(done) > 0 {
		text += "\n" + v.t("plan.tap_done_hint")
	}
	return Msg{text, kb.Inline(rows...)}
}

// Checkin asks how work goes.
func (v *V) Checkin(t *team.Team, p *plan.Plan, multi bool) Msg {
	text := v.Header(t, multi) + v.t("checkin.ask") + "\n" + v.TaskList(p.Tasks, true)
	return Msg{text, kb.Inline(
		[]kb.Btn{kb.B(v.t("checkin.btn_ok"), cb.Encode(cb.Checkin, "ok", p.ID))},
		[]kb.Btn{kb.B(v.t("checkin.btn_each"), cb.Encode(cb.Checkin, "each", p.ID)), kb.B(v.t("checkin.btn_stuck"), cb.Encode(cb.Checkin, "stuck", p.ID))},
	)}
}

// CheckinEach shows percent buttons for every open task.
func (v *V) CheckinEach(t *team.Team, p *plan.Plan, multi bool) Msg {
	text := v.Header(t, multi) + v.t("checkin.each_title") + "\n" + v.TaskList(p.Tasks, true)
	var rows [][]kb.Btn
	for i, tk := range p.Tasks {
		if tk.EffectiveFinal() == task.Done {
			continue
		}
		row := []kb.Btn{kb.B(render.Num(i+1)+".", cb.Encode(cb.Noop))}
		for _, pct := range v.Cfg.Options.Progress {
			label := render.Num(pct) + "٪"
			if pct >= 100 {
				label = "✅"
			}
			if tk.Progress == pct {
				label = "•" + label
			}
			row = append(row, kb.B(label, cb.Encode(cb.Checkin, "p", p.ID, fmt.Sprint(tk.ID), fmt.Sprint(pct))))
		}
		rows = append(rows, row)
	}
	rows = append(rows, []kb.Btn{kb.B(v.t("checkin.btn_finish"), cb.Encode(cb.Checkin, "fin", p.ID)), kb.B(v.t("checkin.btn_stuck"), cb.Encode(cb.Checkin, "stuck", p.ID))})
	return Msg{text, kb.Inline(rows...)}
}

// Evening shows per-task status buttons with the current choice marked.
func (v *V) Evening(t *team.Team, p *plan.Plan, multi bool) Msg {
	text := v.Header(t, multi) + v.t("evening.title", "date", render.Date(p.Date)) + "\n" + v.TaskList(p.Tasks, true)
	if p.Reported() {
		text += "\n" + v.t("evening.already_sent")
	}
	var rows [][]kb.Btn
	opts := []struct{ final, icon string }{{task.Done, "✅"}, {task.Partial, "◑"}, {task.NotDone, "❌"}}
	for i, tk := range p.Tasks {
		row := []kb.Btn{kb.B(render.Num(i+1)+".", cb.Encode(cb.Noop))}
		for _, o := range opts {
			label := o.icon
			if tk.EffectiveFinal() == o.final {
				label = "[" + o.icon + "]"
			}
			row = append(row, kb.B(label, cb.Encode(cb.Evening, "f", p.ID, fmt.Sprint(tk.ID), o.final)))
		}
		rows = append(rows, row)
	}
	rows = append(rows, []kb.Btn{kb.B(v.t("evening.btn_send"), cb.Encode(cb.Evening, "send", p.ID))})
	return Msg{text, kb.Inline(rows...)}
}

// EveningReasons asks why a task was not done.
func (v *V) EveningReasons(p *plan.Plan, taskID int) Msg {
	tk := p.Task(taskID)
	name := ""
	if tk != nil {
		name = tk.Text
	}
	var btns []kb.Btn
	for _, r := range v.Cfg.Options.FailReasons {
		btns = append(btns, kb.B(v.t("reasons."+r), cb.Encode(cb.Evening, "r", p.ID, fmt.Sprint(taskID), r)))
	}
	rows := kb.Grid(btns, 2)
	rows = append(rows, []kb.Btn{kb.B(v.t("common.back"), cb.Encode(cb.Evening, "back", p.ID))})
	return Msg{v.t("evening.reason_ask", "task", name), kb.Inline(rows...)}
}

func (v *V) countRows(rows []ports.PlanRow) (sent, leave, total int) {
	for _, r := range rows {
		total++
		switch {
		case r.OnFullLeave():
			leave++
		case r.Plan.Submitted():
			sent++
		}
	}
	return
}

// TeamPlan renders the "today's team plan" report for the group or the owner.
func (v *V) TeamPlan(dv ports.DayView, forOwner bool) Msg {
	t := dv.Team
	sent, leave, total := v.countRows(dv.Rows)
	large := len(dv.Rows) > v.Cfg.Limits.LargeTeam
	var b strings.Builder
	b.WriteString(v.t("report.plan_title", "team", t.Name, "date", render.DayMonth(dv.Date)) + "\n")
	b.WriteString(v.t("report.plan_counts", "sent", render.Num(sent), "total", render.Num(total-leave)))
	if leave > 0 {
		b.WriteString(" · " + v.t("report.plan_leave_count", "n", render.Num(leave)))
	}
	b.WriteString("\n")
	var missing, onLeave, blocked []string
	for _, r := range dv.Rows {
		name := r.Member.DisplayName
		switch {
		case r.OnFullLeave():
			onLeave = append(onLeave, name)
			continue
		case !r.Plan.Submitted():
			if r.Blocked {
				blocked = append(blocked, name)
			} else {
				missing = append(missing, name)
			}
			continue
		}
		suffix := ""
		if r.Plan.Status == plan.StatusLate {
			suffix = " " + v.t("plan.tag_late")
		}
		if r.Leave != nil && r.Leave.Half {
			suffix += " " + v.t("report.half_leave")
		}
		if large && !forOwner {
			b.WriteString("\n👤 " + name + " (" + render.Num(len(r.Plan.Tasks)) + ")" + suffix)
			continue
		}
		b.WriteString("\n👤 " + name + suffix + ":\n" + v.TaskList(r.Plan.Tasks, false) + "\n")
	}
	if len(onLeave) > 0 {
		b.WriteString("\n🏖 " + strings.Join(onLeave, "، "))
	}
	if len(missing) > 0 {
		if forOwner || t.ShowMissingInGroup {
			b.WriteString("\n" + v.t("report.plan_missing", "names", strings.Join(missing, "، ")))
		} else {
			b.WriteString("\n" + v.t("report.plan_missing_count", "n", render.Num(len(missing))))
		}
	}
	if forOwner && len(blocked) > 0 {
		b.WriteString("\n" + v.t("report.blocked", "names", strings.Join(blocked, "، ")))
	}
	var markup string
	if forOwner && dv.RemindGroupSetup {
		b.WriteString("\n\n" + v.t("report.group_hint"))
		markup = kb.Inline([]kb.Btn{kb.U(v.t("group.btn_add"), v.GroupLink(t.ID))})
	}
	return Msg{strings.TrimRight(b.String(), "\n"), markup}
}

// Summary renders the end-of-day summary.
func (v *V) Summary(dv ports.DayView, forOwner bool) Msg {
	t := dv.Team
	var all plan.Counts
	for _, r := range dv.Rows {
		if !r.OnFullLeave() {
			all = all.Add(r.Plan.Count())
		}
	}
	var b strings.Builder
	b.WriteString(v.t("report.summary_title", "team", t.Name, "date", render.DayMonth(dv.Date)) + "\n")
	if all.Total > 0 {
		b.WriteString(v.t("report.summary_counts", "done", render.Num(all.Done), "total", render.Num(all.Total), "pct", render.Percent(float64(all.Done)/float64(all.Total))) + "\n")
		b.WriteString(render.Bar(all.Rate(), 10) + "\n")
	}
	var parts []string
	var missing []string
	for _, r := range dv.Rows {
		name := r.Member.DisplayName
		switch {
		case r.OnFullLeave():
			parts = append(parts, name+" 🏖")
		case !r.Plan.HasTasks():
			// sent nothing in the morning: not part of the summary
		case !r.Plan.Reported():
			missing = append(missing, name)
		default:
			icons := ""
			for _, tk := range r.Plan.Tasks {
				icons += StatusIcon(tk.EffectiveFinal())
			}
			if r.Plan.ReportStatus == plan.ReportLate {
				icons += " ⏰"
			}
			parts = append(parts, name+" "+icons)
		}
	}
	if forOwner {
		return Msg{v.ownerSummary(dv, b.String()), kb.Inline([]kb.Btn{kb.B(v.t("owner.btn_note"), cb.Encode(cb.OwnerNote, "m", t.ID, dv.Date))})}
	}
	if len(dv.Rows) > v.Cfg.Limits.LargeTeam {
		var done, partial int
		for _, r := range dv.Rows {
			if r.Plan.Reported() {
				c := r.Plan.Count()
				if c.Total > 0 && c.Done == c.Total {
					done++
				} else {
					partial++
				}
			}
		}
		b.WriteString(v.t("report.summary_compact", "full", render.Num(done), "rest", render.Num(partial)))
	} else {
		b.WriteString(strings.Join(parts, " · "))
	}
	if len(missing) > 0 {
		if t.ShowMissingInGroup {
			b.WriteString("\n" + v.t("report.summary_missing", "names", strings.Join(missing, "، ")))
		} else {
			b.WriteString("\n" + v.t("report.summary_missing_count", "n", render.Num(len(missing))))
		}
	}
	if all.Total > 0 && all.Rate() >= 0.8 {
		b.WriteString("\n" + v.t("report.cheer"))
	}
	return Msg{strings.TrimRight(b.String(), "\n"), ""}
}

func (v *V) ownerSummary(dv ports.DayView, head string) string {
	var b strings.Builder
	b.WriteString(head)
	for _, r := range dv.Rows {
		name := r.Member.DisplayName
		switch {
		case r.OnFullLeave():
			b.WriteString("\n👤 " + name + ": 🏖")
			continue
		case !r.Plan.HasTasks():
			tag := v.t("report.no_plan")
			if r.Blocked {
				tag = v.t("report.blocked_short")
			}
			b.WriteString("\n👤 " + name + ": " + tag)
			continue
		}
		tag := ""
		switch r.Plan.ReportStatus {
		case plan.ReportNone:
			tag = " — " + v.t("report.no_report")
		case plan.ReportLate:
			tag = " ⏰"
		}
		if r.Plan.Stuck {
			tag += " 🚧"
		}
		b.WriteString("\n\n👤 " + name + tag + "\n")
		for i, tk := range r.Plan.Tasks {
			line := v.TaskLine(i+1, tk, true)
			if tk.EffectiveFinal() == task.NotDone && tk.Reason != "" {
				line += " — " + v.t("reasons."+tk.Reason)
			}
			b.WriteString(line + "\n")
		}
		if r.Plan.Note != "" {
			b.WriteString("💬 " + render.Truncate(r.Plan.Note, 300) + "\n")
		}
		if n := len(r.Plan.Attachments); n > 0 {
			b.WriteString(v.t("report.attachments", "n", render.Num(n)) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// RoutineText explains the daily routine to a new member.
func (v *V) RoutineText(t *team.Team) string {
	return v.t("join.routine", "morning", render.Time(t.Schedule.Morning), "deadline", render.Time(t.Schedule.Deadline), "evening", render.Time(t.Schedule.Evening))
}

// ScheduleText summarizes a schedule.
func (v *V) ScheduleText(s team.Schedule) string {
	var days []string
	for _, d := range orderWeek(s.WorkDays) {
		days = append(days, render.WeekdayName(d))
	}
	var checkins []string
	for _, c := range s.ActiveCheckins() {
		checkins = append(checkins, render.Time(c))
	}
	ck := strings.Join(checkins, "، ")
	if ck == "" {
		ck = v.t("settings.none")
	}
	return v.t("settings.schedule_summary",
		"days", strings.Join(days, "، "),
		"morning", render.Time(s.Morning), "deadline", render.Time(s.Deadline),
		"checkins", ck, "evening", render.Time(s.Evening), "summary", render.Time(s.Summary),
		"weekly", render.Time(s.Weekly))
}

// orderWeek sorts days Saturday-first.
func orderWeek(days []int) []int {
	var out []int
	for _, d := range []int{6, 0, 1, 2, 3, 4, 5} {
		for _, x := range days {
			if x == d {
				out = append(out, d)
				break
			}
		}
	}
	return out
}

// OrderWeek is exported for keyboards.
func OrderWeek(days []int) []int { return orderWeek(days) }
