package analysis

import (
	"sort"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
)

// Pair summarises how often two jobs run at the same time.
type Pair struct {
	A        string        `json:"a"`
	B        string        `json:"b"`
	Count    int           `json:"count"`    // overlapping run pairs
	Total    time.Duration `json:"-"`        // summed overlap
	Minutes  float64       `json:"minutes"`  // Total in minutes, for JSON
	First    time.Time     `json:"first"`    // start of the first shared window
	FirstEnd time.Time     `json:"firstEnd"` // end of the first shared window
	Severity string        `json:"severity"` // high, medium or low
}

// Peak is the moment with the most jobs running at once.
type Peak struct {
	At   time.Time `json:"at"`
	Jobs []string  `json:"jobs"`
}

// Report is the result of an overlap analysis.
type Report struct {
	From  time.Time `json:"from"`
	To    time.Time `json:"to"`
	Pairs []Pair    `json:"pairs"`
	Peak  Peak      `json:"peak"`
}

// Overlaps finds every pair of jobs whose runs intersect in [from, to).
// Runs that start before the window but are still going are included.
func Overlaps(jobs []crontab.Job, from, to time.Time) Report {
	lead := from.Add(-maxDuration(jobs))
	byJob := map[string][]Run{}
	var ids []string
	for _, j := range jobs {
		runs := clip(JobRuns(j, lead, to), from, to)
		if len(runs) > 0 {
			byJob[j.ID] = runs
			ids = append(ids, j.ID)
		}
	}
	rep := Report{From: from, To: to, Pairs: []Pair{}}
	for i := 0; i < len(ids); i++ {
		for k := i + 1; k < len(ids); k++ {
			if p, ok := pairOverlap(byJob[ids[i]], byJob[ids[k]]); ok {
				p.A, p.B = ids[i], ids[k]
				rep.Pairs = append(rep.Pairs, p)
			}
		}
	}
	rank := map[string]int{"high": 3, "medium": 2, "low": 1}
	sort.SliceStable(rep.Pairs, func(a, b int) bool {
		pa, pb := rep.Pairs[a], rep.Pairs[b]
		if rank[pa.Severity] != rank[pb.Severity] {
			return rank[pa.Severity] > rank[pb.Severity]
		}
		if pa.Total != pb.Total {
			return pa.Total > pb.Total
		}
		return pa.First.Before(pb.First)
	})
	var all []Run
	for _, id := range ids {
		all = append(all, byJob[id]...)
	}
	rep.Peak = peak(all)
	return rep
}

// clip drops runs that end before from and trims nothing else: a run that
// started earlier still counts while it overlaps the window.
func clip(runs []Run, from, to time.Time) []Run {
	out := runs[:0]
	for _, r := range runs {
		if r.End.After(from) && r.Start.Before(to) {
			out = append(out, r)
		}
	}
	return out
}

// pairOverlap walks two start-sorted run lists with two pointers.
func pairOverlap(a, b []Run) (Pair, bool) {
	var p Pair
	i, k := 0, 0
	for i < len(a) && k < len(b) {
		s := later(a[i].Start, b[k].Start)
		e := earlier(a[i].End, b[k].End)
		if s.Before(e) {
			if p.Count == 0 {
				p.First, p.FirstEnd = s, e
			}
			p.Count++
			p.Total += e.Sub(s)
		}
		if a[i].End.Before(b[k].End) {
			i++
		} else {
			k++
		}
	}
	if p.Count == 0 {
		return p, false
	}
	p.Minutes = p.Total.Minutes()
	p.Severity = severity(p)
	return p, true
}

// severity grades a pair by its longest plausible shared window.
func severity(p Pair) string {
	avg := p.Total / time.Duration(p.Count)
	switch {
	case avg >= 15*time.Minute:
		return "high"
	case avg >= 3*time.Minute:
		return "medium"
	}
	return "low"
}

// peak sweeps start and end events to find the highest concurrency.
func peak(runs []Run) Peak {
	type event struct {
		at    time.Time
		delta int
		job   string
	}
	ev := make([]event, 0, 2*len(runs))
	for _, r := range runs {
		ev = append(ev, event{r.Start, 1, r.JobID}, event{r.End, -1, r.JobID})
	}
	sort.SliceStable(ev, func(a, b int) bool {
		if !ev[a].at.Equal(ev[b].at) {
			return ev[a].at.Before(ev[b].at)
		}
		return ev[a].delta < ev[b].delta // ends before starts at the same instant
	})
	active := map[string]int{}
	var best Peak
	cur, top := 0, 0
	for _, e := range ev {
		active[e.job] += e.delta
		if active[e.job] == 0 {
			delete(active, e.job)
		}
		cur += e.delta
		if cur > top {
			top = cur
			best = Peak{At: e.at, Jobs: keys(active)}
		}
	}
	if best.Jobs == nil {
		best.Jobs = []string{}
	}
	return best
}

func keys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
