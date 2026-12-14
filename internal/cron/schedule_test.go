package cron

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"":              "empty",
		"* * * *":       "expected 5 fields",
		"60 * * * *":    "outside 0-59",
		"* 24 * * *":    "outside 0-23",
		"* * 0 * *":     "outside 1-31",
		"* * * 13 *":    "outside 1-12",
		"* * * * 8":     "outside 0-7",
		"*/0 * * * *":   "positive",
		"5-1 * * * *":   "after end",
		"1,,2 * * * *":  "empty list",
		"* * * foo *":   "not a number",
		"@fortnightly":  "unknown macro",
		"*/61 * * * *":  "larger than the field range",
		"* * * * MON-X": "not a number",
	}
	for expr, want := range cases {
		_, err := Parse(expr)
		if err == nil {
			t.Errorf("Parse(%q): expected error", expr)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want it to mention %q", expr, err, want)
		}
	}
	if _, err := Parse("  "); !errors.Is(err, ErrEmpty) {
		t.Errorf("blank expression: got %v", err)
	}
	var pe *ParseError
	if _, err := Parse("* 99 * * *"); !errors.As(err, &pe) || pe.Field != Hour {
		t.Errorf("expected a ParseError on the hour field, got %v", err)
	}
}

func TestParseBits(t *testing.T) {
	s := MustParse("0,30 9-17/4 */10 JAN,jul mon-FRI")
	check := func(f Field, want ...int) {
		t.Helper()
		var bits uint64
		for _, v := range want {
			bits |= 1 << uint(v)
		}
		if s.Bits[f] != bits {
			t.Errorf("%s bits = %b, want %b", f, s.Bits[f], bits)
		}
	}
	check(Minute, 0, 30)
	check(Hour, 9, 13, 17)
	check(DayOfMonth, 1, 11, 21, 31)
	check(Month, 1, 7)
	check(DayOfWeek, 1, 2, 3, 4, 5)
	if !s.DomStar || s.DowStar {
		t.Errorf("star flags: dom=%v dow=%v", s.DomStar, s.DowStar)
	}
}

func TestSundayAlias(t *testing.T) {
	for _, expr := range []string{"0 0 * * 7", "0 0 * * 0", "0 0 * * sun", "0 0 * * 5-7"} {
		if !MustParse(expr).Has(DayOfWeek, 0) {
			t.Errorf("%q should include Sunday", expr)
		}
	}
}

func TestStepFromValue(t *testing.T) {
	s := MustParse("10/20 * * * *")
	for _, m := range []int{10, 30, 50} {
		if !s.Has(Minute, m) {
			t.Errorf("minute %d should be set", m)
		}
	}
	if s.Has(Minute, 0) {
		t.Error("minute 0 should not be set")
	}
}

func TestMacros(t *testing.T) {
	for macro, fields := range macros {
		s := MustParse(strings.ToUpper(macro))
		if strings.Join(s.Fields[:], " ") != fields {
			t.Errorf("%s expanded to %v", macro, s.Fields)
		}
		if s.Macro != macro {
			t.Errorf("%s: Macro = %q", macro, s.Macro)
		}
	}
	r := MustParse("@reboot")
	if !r.Reboot {
		t.Fatal("@reboot not flagged")
	}
	if _, ok := r.Next(at("2026-01-01 00:00")); ok {
		t.Error("@reboot must not have a clock time")
	}
}

func TestNext(t *testing.T) {
	cases := []struct{ expr, from, want string }{
		{"* * * * *", "2026-03-10 10:00", "2026-03-10 10:01"},
		{"0 3 * * 1", "2026-12-15 12:00", "2026-12-21 03:00"},
		{"0 3 * * 1", "2026-12-21 02:59", "2026-12-21 03:00"},
		{"*/15 * * * *", "2026-01-01 00:14", "2026-01-01 00:15"},
		{"30 2 1 * *", "2026-01-31 23:00", "2026-02-01 02:30"},
		{"0 0 1 1 *", "2026-06-01 00:00", "2027-01-01 00:00"},
		{"0 12 29 2 *", "2026-03-01 00:00", "2028-02-29 12:00"},
		{"0 0 31 * *", "2026-04-01 00:00", "2026-05-31 00:00"},
		{"59 23 31 12 *", "2026-12-31 23:58", "2026-12-31 23:59"},
		{"0 9 * * 1-5", "2026-12-18 09:00", "2026-12-21 09:00"},
		{"@daily", "2026-12-15 00:00", "2026-12-16 00:00"},
	}
	for _, c := range cases {
		got, ok := MustParse(c.expr).Next(at(c.from))
		if !ok || !got.Equal(at(c.want)) {
			t.Errorf("Next(%q, %s) = %v %v, want %s", c.expr, c.from, got, ok, c.want)
		}
	}
}

// Day-of-month and day-of-week combine with OR when both are restricted.
func TestDayOrSemantics(t *testing.T) {
	s := MustParse("0 9 1 * 5") // the 1st of the month OR any Friday
	got := s.Times(at("2026-12-15 00:00"), 4)
	want := []string{"2026-12-18 09:00", "2026-12-25 09:00", "2027-01-01 09:00", "2027-01-08 09:00"}
	for i, w := range want {
		if !got[i].Equal(at(w)) {
			t.Errorf("run %d = %v, want %s", i, got[i], w)
		}
	}
	if !s.DayMatches(at("2027-02-01 00:00")) { // a Monday, but the 1st
		t.Error("the 1st of the month must match even when it is not a Friday")
	}
	// With a star day-of-month, the weekday alone decides.
	if s := MustParse("0 9 * * 5"); s.DayMatches(at("2027-01-01 00:00").AddDate(0, 0, 1)) {
		t.Error("Saturday should not match a Friday-only schedule")
	}
	// A stepped star still counts as a star (Vixie behaviour): AND.
	s = MustParse("0 0 */2 * 1")
	if s.DayMatches(at("2026-12-15 00:00")) { // the 15th is odd but a Tuesday
		t.Error("*/2 with Monday must require both to match")
	}
	if !s.DayMatches(at("2026-12-21 00:00")) { // 21st, Monday
		t.Error("the 21st is an odd day and a Monday")
	}
}

func TestNeverFires(t *testing.T) {
	for _, expr := range []string{"0 0 31 2 *", "0 0 30 2 *", "0 0 31 4,6,9,11 *"} {
		if _, ok := MustParse(expr).Next(at("2026-01-01 00:00")); ok {
			t.Errorf("%q should never fire", expr)
		}
	}
}

func TestBetween(t *testing.T) {
	s := MustParse("0 */6 * * *")
	runs := s.Between(at("2026-01-01 00:00"), at("2026-01-02 00:00"), 100)
	if len(runs) != 4 || !runs[0].Equal(at("2026-01-01 00:00")) {
		t.Fatalf("got %v", runs)
	}
	if got := s.Between(at("2026-01-01 00:00"), at("2026-02-01 00:00"), 10); len(got) != 10 {
		t.Errorf("limit not applied: %d runs", len(got))
	}
}

func TestMatchesAndLocation(t *testing.T) {
	loc := time.FixedZone("X", 3*3600)
	s := MustParse("0 3 * * *")
	n, _ := s.Next(time.Date(2026, 5, 1, 1, 0, 0, 0, loc))
	if n.Location() != loc || n.Hour() != 3 {
		t.Errorf("next run %v should be 03:00 in the caller's zone", n)
	}
	if !s.Matches(n) || s.Matches(n.Add(time.Minute)) {
		t.Error("Matches disagrees with Next")
	}
}

func TestDaylightSavingDoesNotLoop(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no tzdata")
	}
	s := MustParse("30 2 * * *")
	// 2026-03-29 02:30 does not exist in Berlin; the search must move on.
	n, ok := s.Next(time.Date(2026, 3, 28, 12, 0, 0, 0, loc))
	if !ok || n.Before(time.Date(2026, 3, 29, 0, 0, 0, 0, loc)) {
		t.Errorf("unexpected run %v", n)
	}
	runs := s.Times(time.Date(2026, 10, 24, 0, 0, 0, 0, loc), 3)
	if len(runs) != 3 {
		t.Errorf("expected 3 runs across the autumn change, got %v", runs)
	}
}
