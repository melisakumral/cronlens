package cron

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// searchYears bounds the search for the next run. Eight years covers the
// longest gap between two February 29ths (for example 2096 to 2104).
const searchYears = 9

// macros maps the @-shortcuts to their five-field equivalents.
var macros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// Schedule is a parsed cron expression.
type Schedule struct {
	Expr   string    // expression as written
	Macro  string    // the @-shortcut, if one was used
	Fields [5]string // field text after macro expansion
	Parts  [5][]Part // parsed elements of each field
	Bits   [5]uint64 // selected values of each field
	Reboot bool      // @reboot: runs at startup only, never on a clock

	// DomStar and DowStar record whether the day fields began with "*".
	// Vixie cron matches a day when both fields match if either one is a
	// star, and when either field matches if both are restricted.
	DomStar bool
	DowStar bool
}

// ErrEmpty is returned for a blank expression.
var ErrEmpty = errors.New("empty expression")

// Parse parses a five-field expression or an @-macro.
func Parse(expr string) (*Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, ErrEmpty
	}
	s := &Schedule{Expr: expr}
	text := expr
	if strings.HasPrefix(expr, "@") {
		name := strings.ToLower(expr)
		if name == "@reboot" {
			s.Macro, s.Reboot = name, true
			return s, nil
		}
		exp, ok := macros[name]
		if !ok {
			return nil, fmt.Errorf("unknown macro %q", expr)
		}
		s.Macro, text = name, exp
	}
	fields := strings.Fields(text)
	if len(fields) != 5 {
		return nil, fmt.Errorf("expected 5 fields, got %d", len(fields))
	}
	for i, ft := range fields {
		parts, bits, err := parseField(Field(i), ft)
		if err != nil {
			return nil, err
		}
		s.Fields[i], s.Parts[i], s.Bits[i] = ft, parts, bits
	}
	s.DomStar = strings.HasPrefix(fields[DayOfMonth], "*")
	s.DowStar = strings.HasPrefix(fields[DayOfWeek], "*")
	return s, nil
}

// MustParse is like Parse but panics on error. It is meant for tests and
// package-level constants.
func MustParse(expr string) *Schedule {
	s, err := Parse(expr)
	if err != nil {
		panic(err)
	}
	return s
}

// Has reports whether value v is selected in field f.
func (s *Schedule) Has(f Field, v int) bool {
	if f == DayOfWeek && v == 7 {
		v = 0
	}
	return s.Bits[f]&(1<<uint(v)) != 0
}

// DayMatches reports whether the schedule runs on the date of t, applying
// the day-of-month / day-of-week rule.
func (s *Schedule) DayMatches(t time.Time) bool {
	dom := s.Has(DayOfMonth, t.Day())
	dow := s.Has(DayOfWeek, int(t.Weekday()))
	if s.DomStar || s.DowStar {
		return dom && dow
	}
	return dom || dow
}

// Matches reports whether the schedule fires at the minute containing t.
func (s *Schedule) Matches(t time.Time) bool {
	if s.Reboot {
		return false
	}
	return s.Has(Month, int(t.Month())) && s.DayMatches(t) &&
		s.Has(Hour, t.Hour()) && s.Has(Minute, t.Minute())
}

// Next returns the first run strictly after the given time, in the
// location of that time. The boolean is false when the schedule never
// fires (an impossible date or @reboot).
func (s *Schedule) Next(after time.Time) (time.Time, bool) {
	if s.Reboot {
		return time.Time{}, false
	}
	loc := after.Location()
	t := time.Date(after.Year(), after.Month(), after.Day(), after.Hour(), after.Minute(), 0, 0, loc).Add(time.Minute)
	limit := t.AddDate(searchYears, 0, 0)
	for t.Before(limit) {
		y, mo, d := t.Date()
		switch {
		case !s.Has(Month, int(mo)):
			t = time.Date(y, mo+1, 1, 0, 0, 0, 0, loc)
		case !s.DayMatches(t):
			t = time.Date(y, mo, d+1, 0, 0, 0, 0, loc)
		case !s.Has(Hour, t.Hour()):
			nt := time.Date(y, mo, d, t.Hour()+1, 0, 0, 0, loc)
			if !nt.After(t) { // daylight-saving fold
				nt = t.Add(time.Hour)
			}
			t = nt
		case !s.Has(Minute, t.Minute()):
			t = t.Add(time.Minute)
		default:
			return t, true
		}
	}
	return time.Time{}, false
}

// Times returns up to n runs after the given time.
func (s *Schedule) Times(after time.Time, n int) []time.Time {
	out := make([]time.Time, 0, n)
	t := after
	for len(out) < n {
		next, ok := s.Next(t)
		if !ok {
			break
		}
		out = append(out, next)
		t = next
	}
	return out
}

// Between returns the runs in [from, to), stopping after limit runs.
func (s *Schedule) Between(from, to time.Time, limit int) []time.Time {
	var out []time.Time
	t := from.Add(-time.Nanosecond)
	for len(out) < limit {
		next, ok := s.Next(t)
		if !ok || !next.Before(to) {
			break
		}
		out = append(out, next)
		t = next
	}
	return out
}
