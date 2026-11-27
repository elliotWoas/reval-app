// Package render formats numbers, Jalali dates, progress bars and splits long messages.
package render

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ptime "github.com/yaa110/go-persian-calendar"

	"taskbot/internal/domain/team"
	"taskbot/internal/platform/digits"
)

// Num formats an integer with Persian digits.
func Num(n int) string { return digits.ToPersian(strconv.Itoa(n)) }

// Fa converts every ASCII digit in s to Persian.
func Fa(s string) string { return digits.ToPersian(s) }

// Percent formats a 0..1 rate as a Persian percent number without the sign.
func Percent(rate float64) string { return Num(int(math.Round(rate * 100))) }

// Bar draws a text progress bar, e.g. ▰▰▰▰▰▰▰▱▱▱.
func Bar(rate float64, width int) string {
	if rate < 0 {
		rate = 0
	}
	if rate > 1 {
		rate = 1
	}
	full := int(math.Round(rate * float64(width)))
	return strings.Repeat("▰", full) + strings.Repeat("▱", width-full)
}

// Delta formats a rate change in percent points with an arrow (▲/▼), or "" when prev is unknown.
func Delta(cur float64, prev *float64) string {
	if prev == nil {
		return ""
	}
	d := int(math.Round((cur - *prev) * 100))
	switch {
	case d > 0:
		return "▲ " + Num(d) + "٪"
	case d < 0:
		return "▼ " + Num(-d) + "٪"
	}
	return "= ۰٪"
}

// Time formats a time of day with Persian digits (9:05 → ۹:۰۵).
func Time(t team.TimeOfDay) string { return Fa(t.String()) }

func jalali(date string) (ptime.Time, bool) {
	t, err := time.Parse(team.DateLayout, date)
	if err != nil {
		return ptime.Time{}, false
	}
	return ptime.New(t), true
}

// Date formats YYYY-MM-DD as "چهارشنبه ۲۷ آبان".
func Date(date string) string {
	p, ok := jalali(date)
	if !ok {
		return date
	}
	return fmt.Sprintf("%s %s %s", p.Weekday().String(), Num(p.Day()), p.Month().String())
}

// DayMonth formats YYYY-MM-DD as "۲۷ آبان".
func DayMonth(date string) string {
	p, ok := jalali(date)
	if !ok {
		return date
	}
	return fmt.Sprintf("%s %s", Num(p.Day()), p.Month().String())
}

// Weekday returns the Persian weekday name of a date.
func Weekday(date string) string {
	p, ok := jalali(date)
	if !ok {
		return date
	}
	return p.Weekday().String()
}

// WeekdayName returns the Persian name of a Go weekday (0=Sunday).
func WeekdayName(d int) string {
	// 2024-01-06 is a Saturday; offset to reach the requested weekday.
	base := time.Date(2024, 1, 6, 12, 0, 0, 0, time.UTC)
	off := (d - int(time.Saturday) + 7) % 7
	return ptime.New(base.AddDate(0, 0, off)).Weekday().String()
}

// Split cuts text into chunks of at most max runes, preferring line breaks.
func Split(text string, max int) []string {
	if utf8.RuneCountInString(text) <= max {
		return []string{text}
	}
	var out []string
	var cur strings.Builder
	curLen := 0
	flush := func() {
		if curLen > 0 {
			out = append(out, strings.TrimRight(cur.String(), "\n"))
			cur.Reset()
			curLen = 0
		}
	}
	for _, line := range strings.SplitAfter(text, "\n") {
		n := utf8.RuneCountInString(line)
		if curLen+n > max {
			flush()
		}
		for n > max { // a single very long line
			r := []rune(line)
			out = append(out, string(r[:max]))
			line = string(r[max:])
			n = utf8.RuneCountInString(line)
		}
		cur.WriteString(line)
		curLen += n
	}
	flush()
	return out
}

// Truncate shortens s to max runes with an ellipsis.
func Truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max-1]) + "…"
}
