package render

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestJalali(t *testing.T) {
	if got := Date("2026-11-18"); got != "چهارشنبه ۲۷ آبان" {
		t.Fatalf("got %q", got)
	}
	if got := WeekdayName(6); got != "شنبه" {
		t.Fatalf("saturday = %q", got)
	}
	if got := WeekdayName(5); got != "جمعه" {
		t.Fatalf("friday = %q", got)
	}
}

func TestBarAndNum(t *testing.T) {
	if got := Bar(0.74, 10); got != "▰▰▰▰▰▰▰▱▱▱" {
		t.Fatalf("bar %q", got)
	}
	if Num(23) != "۲۳" || Percent(0.744) != "۷۴" {
		t.Fatal("digits")
	}
	p := 0.68
	if d := Delta(0.74, &p); d != "▲ ۶٪" {
		t.Fatalf("delta %q", d)
	}
}

func TestSplit(t *testing.T) {
	text := strings.Repeat("سطر طولانی تست\n", 500)
	parts := Split(text, 4000)
	if len(parts) < 2 {
		t.Fatal("not split")
	}
	total := 0
	for _, p := range parts {
		n := utf8.RuneCountInString(p)
		if n > 4000 {
			t.Fatalf("part too long: %d", n)
		}
		total += n
	}
	if total < utf8.RuneCountInString(text)-len(parts) {
		t.Fatal("lost text")
	}
}
