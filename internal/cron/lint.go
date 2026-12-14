package cron

import (
	"fmt"
	"strings"
	"time"
)

// Severity ranks a lint finding.
type Severity string

// Lint severities, from most to least serious.
const (
	SevError Severity = "error"
	SevWarn  Severity = "warn"
	SevInfo  Severity = "info"
)

// Issue is a problem or notable property of a schedule.
type Issue struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Message  string   `json:"message"`
}

// daysIn holds the longest length of each month (February counts its leap day).
var daysIn = [13]int{0, 31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// MonthName returns the English name of month m (1-12).
func MonthName(m int) string { return time.Month(m).String() }

// Lint inspects a schedule for dates that never occur, leap-year-only
// runs, skipped short months, uneven steps and the day OR rule.
func Lint(s *Schedule) []Issue {
	if s.Reboot {
		return []Issue{{SevInfo, "reboot", "runs once at system startup and has no clock schedule"}}
	}
	out := []Issue{}
	out = append(out, lintDays(s)...)
	out = append(out, lintSteps(s)...)
	if !s.DomStar && !s.DowStar {
		out = append(out, Issue{SevInfo, "dom-or-dow",
			fmt.Sprintf("runs when the day of month (%s) OR the weekday (%s) matches, not only when both do",
				s.Fields[DayOfMonth], s.Fields[DayOfWeek])})
	}
	if s.Bits[Minute] == 1<<60-1 && s.Bits[Hour] == 1<<24-1 {
		out = append(out, Issue{SevInfo, "every-minute", "runs every minute of the selected days"})
	}
	return out
}

// lintDays checks the day-of-month against the selected months. It only
// applies when the weekday field is a star; otherwise the weekday alone can
// trigger a run every week.
func lintDays(s *Schedule) []Issue {
	if s.DomStar || !s.DowStar {
		return nil
	}
	var reachable, leapOnly bool
	var short []string
	for m := 1; m <= 12; m++ {
		if !s.Has(Month, m) {
			continue
		}
		hit, missed := false, false
		for d := 1; d <= 31; d++ {
			if !s.Has(DayOfMonth, d) {
				continue
			}
			if d <= daysIn[m] {
				if m == 2 && d == 29 {
					leapOnly = true
					continue
				}
				hit = true
			} else {
				missed = true
			}
		}
		if hit {
			reachable = true
		}
		if missed || (m == 2 && s.Has(DayOfMonth, 29)) {
			short = append(short, MonthName(m))
		}
	}
	switch {
	case !reachable && !leapOnly:
		return []Issue{{SevError, "never-runs", fmt.Sprintf(
			"never runs: day %s does not exist in %s", s.Fields[DayOfMonth], monthList(s))}}
	case !reachable && leapOnly:
		return []Issue{{SevWarn, "leap-year-only", "runs only on February 29, once every four years"}}
	case len(short) > 0:
		return []Issue{{SevWarn, "skips-short-months", fmt.Sprintf(
			"day %s is skipped in %s", s.Fields[DayOfMonth], strings.Join(short, ", "))}}
	}
	return nil
}

func monthList(s *Schedule) string {
	if s.Bits[Month] == 0x1ffe {
		return "any month"
	}
	var names []string
	for m := 1; m <= 12; m++ {
		if s.Has(Month, m) {
			names = append(names, MonthName(m))
		}
	}
	return strings.Join(names, ", ")
}

// lintSteps flags "*/n" steps that do not divide the field evenly, which
// produce a short gap where the cycle restarts.
func lintSteps(s *Schedule) []Issue {
	out := []Issue{}
	for _, c := range []struct {
		f    Field
		size int
		unit string
	}{{Minute, 60, "hour"}, {Hour, 24, "day"}} {
		for _, p := range s.Parts[c.f] {
			if !p.Star || p.Step == 1 || c.size%p.Step == 0 {
				continue
			}
			last := (c.size - 1) / p.Step * p.Step
			out = append(out, Issue{SevWarn, "uneven-step", fmt.Sprintf(
				"*/%d in the %s field restarts every %s: the gap after %d is %d, not %d",
				p.Step, c.f, c.unit, last, c.size-last, p.Step)})
		}
	}
	return out
}

// Worst returns the most serious severity in issues, or "" if none.
func Worst(issues []Issue) Severity {
	var w Severity
	for _, i := range issues {
		switch {
		case i.Severity == SevError:
			return SevError
		case i.Severity == SevWarn:
			w = SevWarn
		case w == "":
			w = SevInfo
		}
	}
	return w
}
