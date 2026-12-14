// Package describe renders cron schedules as plain English sentences.
package describe

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/melisakumral/cronlens/internal/cron"
)

var macroText = map[string]string{
	"@reboot":   "At system startup",
	"@hourly":   "Every hour, on the hour",
	"@daily":    "Every day at 00:00",
	"@midnight": "Every day at 00:00",
	"@weekly":   "Every Sunday at 00:00",
	"@monthly":  "On the 1st of every month at 00:00",
	"@yearly":   "Every year on January 1 at 00:00",
	"@annually": "Every year on January 1 at 00:00",
}

// maxClockTimes is the most explicit HH:MM times listed before falling
// back to a minute/hour phrase.
const maxClockTimes = 6

// Describe returns a sentence such as "Every Monday at 03:00".
func Describe(s *cron.Schedule) string {
	if t, ok := macroText[s.Macro]; ok {
		return t
	}
	day := dayPhrase(s)
	month := monthPhrase(s)
	if d, ok := calendarDate(s); ok {
		day, month = d, ""
	}
	if times, ok := clockTimes(s); ok {
		lead := "Every day"
		if day != "" {
			lead = capitalize(day)
		}
		return lead + " at " + join(times) + month
	}
	out := capitalize(timePhrase(s))
	if day != "" {
		out += ", " + day
	}
	return out + month
}

// clockTimes lists explicit times when both minute and hour are a small
// set of single values.
func clockTimes(s *cron.Schedule) ([]string, bool) {
	mins, ok1 := singles(s.Parts[cron.Minute])
	hours, ok2 := singles(s.Parts[cron.Hour])
	if !ok1 || !ok2 || len(mins)*len(hours) > maxClockTimes {
		return nil, false
	}
	var out []string
	for _, h := range hours {
		for _, m := range mins {
			out = append(out, fmt.Sprintf("%02d:%02d", h, m))
		}
	}
	return out, true
}

func singles(parts []cron.Part) ([]int, bool) {
	var vals []int
	for _, p := range parts {
		if !p.Single() {
			return nil, false
		}
		vals = append(vals, p.Start)
	}
	return vals, true
}

func timePhrase(s *cron.Schedule) string {
	mp := minutePhrase(s.Parts[cron.Minute])
	hr := hourPhrase(s.Parts[cron.Hour])
	if _, single := singles(s.Parts[cron.Minute]); single && hr == "" {
		return mp + " past every hour"
	}
	if hr == "" {
		return mp
	}
	return mp + " " + hr
}

func minutePhrase(parts []cron.Part) string {
	if vals, ok := singles(parts); ok {
		if len(vals) == 1 {
			return "at minute " + strconv.Itoa(vals[0])
		}
		return "at minutes " + join(ints(vals))
	}
	var out []string
	for _, p := range parts {
		out = append(out, partPhrase(p, "minute", "minutes", strconv.Itoa))
	}
	return join(out)
}

func hourPhrase(parts []cron.Part) string {
	if len(parts) == 1 && parts[0].Star && parts[0].Step == 1 {
		return ""
	}
	if vals, ok := singles(parts); ok {
		var hs []string
		for _, v := range vals {
			hs = append(hs, fmt.Sprintf("%02d:00", v))
		}
		if len(hs) == 1 {
			return "during the " + hs[0] + " hour"
		}
		return "during the " + join(hs) + " hours"
	}
	var out []string
	for _, p := range parts {
		switch {
		case p.Single():
			out = append(out, fmt.Sprintf("during the %02d:00 hour", p.Start))
		case p.Star:
			out = append(out, fmt.Sprintf("every %d hours", p.Step))
		case p.Step == 1:
			out = append(out, fmt.Sprintf("between %02d:00 and %02d:59", p.Start, p.End))
		default:
			out = append(out, fmt.Sprintf("every %d hours between %02d:00 and %02d:59", p.Step, p.Start, p.End))
		}
	}
	return join(out)
}

// partPhrase describes one element of a minute-like field.
func partPhrase(p cron.Part, one, many string, name func(int) string) string {
	switch {
	case p.Single():
		return "at " + one + " " + name(p.Start)
	case p.Star && p.Step == 1:
		return "every " + one
	case p.Star:
		return fmt.Sprintf("every %d %s", p.Step, many)
	case p.Step == 1:
		return fmt.Sprintf("every %s from %s through %s", one, name(p.Start), name(p.End))
	default:
		return fmt.Sprintf("every %d %s from %s through %s", p.Step, many, name(p.Start), name(p.End))
	}
}

func dayPhrase(s *cron.Schedule) string {
	domAll := s.Bits[cron.DayOfMonth] == allDays
	dowAll := s.Bits[cron.DayOfWeek] == allWeek
	dom, dow := domPhrase(s), dowPhrase(s)
	switch {
	case !s.DomStar && !s.DowStar:
		return dom + " or " + strings.TrimPrefix(dow, "on ")
	case domAll && dowAll:
		return ""
	case domAll:
		return dow
	case dowAll:
		return dom
	default: // a stepped star in one field, a restriction in the other
		return dom + ", only when it is a " + strings.TrimPrefix(strings.TrimPrefix(dow, "every "), "on ")
	}
}

const (
	allDays = uint64(1<<32 - 2) // bits 1..31
	allWeek = uint64(1<<7 - 1)  // bits 0..6
)

func domPhrase(s *cron.Schedule) string {
	parts := s.Parts[cron.DayOfMonth]
	if len(parts) == 1 && parts[0].Star && parts[0].Step > 1 {
		return fmt.Sprintf("every %d days of the month starting on the 1st", parts[0].Step)
	}
	if len(parts) == 1 && !parts[0].Single() && parts[0].Step == 1 {
		return fmt.Sprintf("on the %s through the %s of the month", Ordinal(parts[0].Start), Ordinal(parts[0].End))
	}
	var days []string
	for d := 1; d <= 31; d++ {
		if s.Has(cron.DayOfMonth, d) {
			days = append(days, Ordinal(d))
		}
	}
	if len(days) > 8 {
		return fmt.Sprintf("on %d days of the month (%s ... %s)", len(days), days[0], days[len(days)-1])
	}
	return "on the " + join(days) + " of the month"
}

func dowPhrase(s *cron.Schedule) string {
	var days []int
	for d := 0; d < 7; d++ {
		if s.Has(cron.DayOfWeek, d) {
			days = append(days, d)
		}
	}
	switch s.Bits[cron.DayOfWeek] {
	case 0b0111110:
		return "every weekday (Monday through Friday)"
	case 0b1000001:
		return "every Saturday and Sunday"
	}
	// Present Monday first so that "Sunday" lists read naturally.
	if len(days) > 0 && days[0] == 0 {
		days = append(days[1:], 0)
	}
	if len(days) >= 3 && contiguous(days) {
		return "every day from " + weekday(days[0]) + " through " + weekday(days[len(days)-1])
	}
	var names []string
	for _, d := range days {
		names = append(names, weekday(d))
	}
	return "every " + join(names)
}

func contiguous(days []int) bool {
	for i := 1; i < len(days); i++ {
		if (days[i-1]+1)%7 != days[i] {
			return false
		}
	}
	return true
}

func weekday(d int) string { return time.Weekday(d % 7).String() }

// calendarDate phrases a single month with explicit days as a date, such
// as "on February 29", which also makes impossible dates easy to spot.
func calendarDate(s *cron.Schedule) (string, bool) {
	days, ok := singles(s.Parts[cron.DayOfMonth])
	months, ok2 := singles(s.Parts[cron.Month])
	if !ok || !ok2 || len(months) != 1 || !s.DowStar || len(days) > 3 {
		return "", false
	}
	return "on " + cron.MonthName(months[0]) + " " + join(ints(days)), true
}

func monthPhrase(s *cron.Schedule) string {
	if s.Bits[cron.Month] == 0x1ffe {
		return ""
	}
	var ms []int
	for m := 1; m <= 12; m++ {
		if s.Has(cron.Month, m) {
			ms = append(ms, m)
		}
	}
	if len(ms) >= 3 && ms[len(ms)-1]-ms[0] == len(ms)-1 {
		return ", " + cron.MonthName(ms[0]) + " through " + cron.MonthName(ms[len(ms)-1])
	}
	var names []string
	for _, m := range ms {
		names = append(names, cron.MonthName(m))
	}
	return ", only in " + join(names)
}

// Ordinal formats n as "1st", "2nd", "3rd", "4th", ...
func Ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

func ints(v []int) []string {
	out := make([]string, len(v))
	for i, n := range v {
		out[i] = strconv.Itoa(n)
	}
	return out
}

// join renders a list as "a", "a and b" or "a, b and c".
func join(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
