package views

import (
	"sort"
	"strings"

	"taskbot/internal/domain/stats"
	"taskbot/internal/render"
	"taskbot/internal/usecase/ports"
)

func prevRate(p *stats.Weekly) *float64 {
	if p == nil || p.Counts.Total == 0 {
		return nil
	}
	r := p.Rate
	return &r
}

func (v *V) weekHead(w ports.WeekView) string {
	return v.t("weekly.title", "from", render.DayMonth(w.WeekStart), "to", render.DayMonth(w.WeekEnd), "team", w.Team.Name)
}

func (v *V) rateLine(s stats.Weekly, prev *stats.Weekly) string {
	line := v.t("weekly.rate", "bar", render.Bar(s.Rate, 10), "pct", render.Percent(s.Rate))
	if d := render.Delta(s.Rate, prevRate(prev)); d != "" {
		line += " (" + v.t("weekly.vs_prev", "delta", d) + ")"
	}
	return line
}

func (v *V) countsLine(s stats.Weekly) string {
	c := s.Counts
	return v.t("weekly.counts", "total", render.Num(c.Total), "done", render.Num(c.Done), "partial", render.Num(c.Partial), "notdone", render.Num(c.NotDone+c.Unknown))
}

// WeeklyGroup is the team-wide report with positive highlights only.
func (v *V) WeeklyGroup(w ports.WeekView) Msg {
	s := w.TeamWeek
	lines := []string{v.weekHead(w), v.rateLine(s, w.PrevTeam), v.countsLine(s),
		v.t("weekly.punctuality", "pct", render.Percent(s.Punctuality))}
	if s.MostPunctual != "" {
		lines = append(lines, v.t("weekly.most_punctual", "name", s.MostPunctual, "n", render.Num(s.MostPunctualDays)))
	}
	if s.BestDay != "" {
		lines = append(lines, v.t("weekly.best_day", "day", render.Weekday(s.BestDay), "pct", render.Percent(s.BestDayRate)))
	}
	return Msg{strings.Join(lines, "\n"), ""}
}

// WeeklyOwner adds per-member numbers, top fail reasons and stuck tasks.
func (v *V) WeeklyOwner(w ports.WeekView) Msg {
	s := w.TeamWeek
	var b strings.Builder
	b.WriteString(v.weekHead(w) + "\n" + v.rateLine(s, w.PrevTeam) + "\n" + v.countsLine(s) + "\n" +
		v.t("weekly.punctuality", "pct", render.Percent(s.Punctuality)) + "\n")
	ms := append([]ports.MemberWeek(nil), w.Members...)
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].This.Rate > ms[j].This.Rate })
	for _, mw := range ms {
		x := mw.This
		if x.ActiveDays == 0 {
			b.WriteString("\n👤 " + x.Name + ": " + v.t("weekly.all_leave", "n", render.Num(x.LeaveDays)))
			continue
		}
		line := "\n👤 " + x.Name + ": " + render.Bar(x.Rate, 5) + " " + render.Percent(x.Rate) + "٪"
		if d := render.Delta(x.Rate, prevRate(mw.Prev)); d != "" {
			line += " " + d
		}
		line += " · " + v.t("weekly.member_punct", "n", render.Num(x.PunctualDays), "of", render.Num(x.ActiveDays))
		if x.Streak > 1 {
			line += " · 🔥" + render.Num(x.Streak)
		}
		if x.LeaveDays > 0 {
			line += " · 🏖" + render.Num(x.LeaveDays)
		}
		b.WriteString(line)
	}
	if s.TopReason != "" {
		b.WriteString("\n\n" + v.t("weekly.top_reason", "reason", v.t("reasons."+s.TopReason)))
	}
	if len(s.Stuck) > 0 {
		b.WriteString("\n" + v.t("weekly.stuck", "tasks", strings.Join(limit(s.Stuck, 8), "، ")))
	}
	return Msg{b.String(), ""}
}

// WeeklyMember is a member's own numbers.
func (v *V) WeeklyMember(w ports.WeekView, mw ports.MemberWeek) Msg {
	x := mw.This
	lines := []string{v.t("weekly.my_title", "from", render.DayMonth(w.WeekStart), "to", render.DayMonth(w.WeekEnd), "team", w.Team.Name)}
	if x.ActiveDays == 0 {
		lines = append(lines, v.t("weekly.all_leave", "n", render.Num(x.LeaveDays)))
		return Msg{strings.Join(lines, "\n"), ""}
	}
	lines = append(lines, v.rateLine(x, mw.Prev), v.countsLine(x),
		v.t("weekly.member_punct", "n", render.Num(x.PunctualDays), "of", render.Num(x.ActiveDays)))
	if x.Streak > 1 {
		lines = append(lines, v.t("weekly.streak", "n", render.Num(x.Streak)))
	}
	if x.LeaveDays > 0 {
		lines = append(lines, v.t("weekly.leave_days", "n", render.Num(x.LeaveDays)))
	}
	return Msg{strings.Join(lines, "\n"), ""}
}

func limit(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
