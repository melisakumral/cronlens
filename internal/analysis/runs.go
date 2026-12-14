// Package analysis expands crontab jobs into concrete runs and derives
// overlaps, busy hours and calendars from them.
package analysis

import (
	"sort"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
)

// MaxRunsPerJob caps the runs expanded for one job in a window, so an
// every-minute job over a long window stays cheap.
const MaxRunsPerJob = 50000

// Run is one execution of a job, from its start to its expected end.
type Run struct {
	JobID string    `json:"job"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Runs expands the valid jobs into runs that start in [from, to), sorted
// by start time.
func Runs(jobs []crontab.Job, from, to time.Time) []Run {
	var out []Run
	for _, j := range jobs {
		out = append(out, JobRuns(j, from, to)...)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start.Before(out[b].Start) })
	return out
}

// JobRuns expands a single job.
func JobRuns(j crontab.Job, from, to time.Time) []Run {
	if !j.Valid() {
		return nil
	}
	starts := j.Schedule.Between(from, to, MaxRunsPerJob)
	out := make([]Run, len(starts))
	for i, s := range starts {
		out[i] = Run{JobID: j.ID, Start: s, End: s.Add(j.Duration)}
	}
	return out
}

// Upcoming returns the next n runs across all jobs after now.
func Upcoming(jobs []crontab.Job, now time.Time, n int) []Run {
	var all []Run
	for _, j := range jobs {
		if !j.Valid() {
			continue
		}
		for _, s := range j.Schedule.Times(now, n) {
			all = append(all, Run{JobID: j.ID, Start: s, End: s.Add(j.Duration)})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Start.Before(all[b].Start) })
	if len(all) > n {
		all = all[:n]
	}
	return all
}

// maxDuration is the longest declared duration among valid jobs.
func maxDuration(jobs []crontab.Job) time.Duration {
	var d time.Duration
	for _, j := range jobs {
		if j.Valid() && j.Duration > d {
			d = j.Duration
		}
	}
	return d
}
