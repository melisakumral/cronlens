package analysis

import (
	"sort"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
)

// Hour is the activity in one hour of the day.
type Hour struct {
	Hour int      `json:"hour"`
	Runs int      `json:"runs"` // runs starting in this hour
	Load float64  `json:"load"` // job-minutes spent running in this hour
	Jobs []string `json:"jobs"` // jobs starting in this hour
}

// Day returns the local midnight of the day containing t.
func Day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// HourHeat measures each hour of the day starting at midnight of day.
// Load counts the minutes each run spends inside the hour, so a long
// backup heats every hour it spans, including runs carried over from the
// previous evening.
func HourHeat(jobs []crontab.Job, day time.Time) []Hour {
	start := Day(day)
	end := start.AddDate(0, 0, 1)
	hours := make([]Hour, 24)
	sets := make([]map[string]bool, 24)
	for h := range hours {
		hours[h].Hour = h
		hours[h].Jobs = []string{}
		sets[h] = map[string]bool{}
	}
	for _, r := range Runs(jobs, start.Add(-maxDuration(jobs)), end) {
		if !r.Start.Before(start) {
			h := r.Start.Hour()
			hours[h].Runs++
			if !sets[h][r.JobID] {
				sets[h][r.JobID] = true
				hours[h].Jobs = append(hours[h].Jobs, r.JobID)
			}
		}
		for h := 0; h < 24; h++ {
			hs := time.Date(start.Year(), start.Month(), start.Day(), h, 0, 0, 0, start.Location())
			he := hs.Add(time.Hour)
			s, e := later(r.Start, hs), earlier(r.End, he)
			if s.Before(e) {
				hours[h].Load += e.Sub(s).Minutes()
			}
		}
	}
	return hours
}

// WeekGrid counts the runs of one job per weekday (0 = Sunday) and hour
// over the seven days starting at from.
func WeekGrid(j crontab.Job, from time.Time) [7][24]int {
	var g [7][24]int
	start := Day(from)
	for _, r := range JobRuns(j, start, start.AddDate(0, 0, 7)) {
		g[r.Start.Weekday()][r.Start.Hour()]++
	}
	return g
}

// CalendarDay is the activity on one date.
type CalendarDay struct {
	Date string         `json:"date"` // YYYY-MM-DD
	Runs int            `json:"runs"`
	Jobs map[string]int `json:"jobs"` // runs per job
}

// Calendar returns the runs per day for days days starting at from.
func Calendar(jobs []crontab.Job, from time.Time, days int) []CalendarDay {
	start := Day(from)
	out := make([]CalendarDay, days)
	index := map[string]int{}
	for i := range out {
		d := start.AddDate(0, 0, i)
		out[i] = CalendarDay{Date: d.Format("2006-01-02"), Jobs: map[string]int{}}
		index[out[i].Date] = i
	}
	for _, r := range Runs(jobs, start, start.AddDate(0, 0, days)) {
		i := index[r.Start.Format("2006-01-02")]
		out[i].Runs++
		out[i].Jobs[r.JobID]++
	}
	return out
}

// BusiestHours returns the n hours with the highest load, busiest first.
func BusiestHours(hours []Hour, n int) []Hour {
	sorted := append([]Hour(nil), hours...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].Load > sorted[b].Load })
	if len(sorted) > n {
		sorted = sorted[:n]
	}
	return sorted
}

// HeatOver sums HourHeat over days consecutive days starting at from.
func HeatOver(jobs []crontab.Job, from time.Time, days int) []Hour {
	total := HourHeat(jobs, from)
	for i := 1; i < days; i++ {
		for h, v := range HourHeat(jobs, Day(from).AddDate(0, 0, i)) {
			total[h].Runs += v.Runs
			total[h].Load += v.Load
			for _, id := range v.Jobs {
				if !contains(total[h].Jobs, id) {
					total[h].Jobs = append(total[h].Jobs, id)
				}
			}
		}
	}
	return total
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
