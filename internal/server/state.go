package server

import (
	"time"

	"github.com/melisakumral/cronlens/internal/analysis"
	"github.com/melisakumral/cronlens/internal/cron"
	"github.com/melisakumral/cronlens/internal/crontab"
	"github.com/melisakumral/cronlens/internal/describe"
)

// nextRuns is how many upcoming runs each job lists.
const nextRuns = 20

// JobView is a job as the dashboard shows it.
type JobView struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Expr        string       `json:"expr"`
	Command     string       `json:"command"`
	Comment     string       `json:"comment,omitempty"`
	User        string       `json:"user,omitempty"`
	Line        int          `json:"line"`
	Minutes     float64      `json:"minutes"`
	Description string       `json:"description"`
	Issues      []cron.Issue `json:"issues"`
	Severity    string       `json:"severity"`
	Next        []time.Time  `json:"next"`
	RunsToday   int          `json:"runsToday"`
	Hours       [24]int      `json:"hours"`
	Week        [7][24]int   `json:"week"`
	Error       string       `json:"error,omitempty"`
}

// Summary holds the headline numbers.
type Summary struct {
	Jobs         int     `json:"jobs"`
	Valid        int     `json:"valid"`
	Invalid      int     `json:"invalid"`
	Errors       int     `json:"errors"`
	Warnings     int     `json:"warnings"`
	RunsToday    int     `json:"runsToday"`
	Overlaps     int     `json:"overlaps"`
	HighOverlaps int     `json:"highOverlaps"`
	BusiestHour  int     `json:"busiestHour"`
	BusiestLoad  float64 `json:"busiestLoad"`
}

// State is everything the dashboard renders, rebuilt on each request.
type State struct {
	Version   int                    `json:"version"`
	Generated time.Time              `json:"generated"`
	Day       string                 `json:"day"`
	Zone      string                 `json:"zone"`
	Offset    int                    `json:"offset"` // seconds east of UTC
	Source    string                 `json:"source"`
	Error     string                 `json:"error,omitempty"`
	Summary   Summary                `json:"summary"`
	Jobs      []JobView              `json:"jobs"`
	Vars      []crontab.Var          `json:"vars"`
	Hours     []analysis.Hour        `json:"hours"`
	Today     []analysis.Run         `json:"today"`
	Upcoming  []analysis.Run         `json:"upcoming"`
	Overlaps  analysis.Report        `json:"overlaps"`
	Calendar  []analysis.CalendarDay `json:"calendar"`
	CalStart  string                 `json:"calendarStart"`
}

// BuildState derives the dashboard state from a crontab at time now.
func BuildState(f *crontab.File, now time.Time) State {
	day := analysis.Day(now)
	zone, off := now.Zone()
	if name := now.Location().String(); name != "Local" && name != "" {
		zone = name
	}
	st := State{
		Generated: now,
		Day:       day.Format("2006-01-02"),
		Zone:      zone,
		Offset:    off,
		Source:    f.Path,
		Jobs:      []JobView{},
		Vars:      f.Vars,
	}
	if st.Vars == nil {
		st.Vars = []crontab.Var{}
	}
	tomorrow := day.AddDate(0, 0, 1)
	st.Hours = analysis.HourHeat(f.Jobs, day)
	st.Today = analysis.Runs(f.Jobs, day, tomorrow)
	if st.Today == nil {
		st.Today = []analysis.Run{}
	}
	st.Upcoming = analysis.Upcoming(f.Jobs, now, 12)
	if st.Upcoming == nil {
		st.Upcoming = []analysis.Run{}
	}
	st.Overlaps = analysis.Overlaps(f.Jobs, day, day.AddDate(0, 0, 7))

	// The calendar starts on the Monday of the current week and spans six weeks.
	start := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	st.CalStart = start.Format("2006-01-02")
	st.Calendar = analysis.Calendar(f.Jobs, start, 42)

	todayByJob := map[string]int{}
	for _, r := range st.Today {
		todayByJob[r.JobID]++
	}
	sum := &st.Summary
	for _, j := range f.Jobs {
		v := JobView{
			ID: j.ID, Name: j.Name, Expr: j.Expr, Command: j.Command, Comment: j.Comment,
			User: j.User, Line: j.Line, Minutes: j.Duration.Minutes(), Issues: []cron.Issue{},
			Next: []time.Time{}, Error: j.Err,
		}
		sum.Jobs++
		if j.Schedule != nil {
			v.Description = describe.Describe(j.Schedule)
			v.Issues = cron.Lint(j.Schedule)
		}
		if j.Valid() {
			sum.Valid++
			v.Next = j.Schedule.Times(now, nextRuns)
			v.RunsToday = todayByJob[j.ID]
			for _, r := range analysis.JobRuns(j, day, tomorrow) {
				v.Hours[r.Start.Hour()]++
			}
			v.Week = analysis.WeekGrid(j, day)
		} else {
			sum.Invalid++
			v.Issues = append(v.Issues, cron.Issue{Severity: cron.SevError, Code: "invalid", Message: j.Err})
		}
		v.Severity = string(cron.Worst(v.Issues))
		switch v.Severity {
		case string(cron.SevError):
			sum.Errors++
		case string(cron.SevWarn):
			sum.Warnings++
		}
		st.Jobs = append(st.Jobs, v)
	}
	sum.RunsToday = len(st.Today)
	sum.Overlaps = len(st.Overlaps.Pairs)
	for _, p := range st.Overlaps.Pairs {
		if p.Severity == "high" {
			sum.HighOverlaps++
		}
	}
	if top := analysis.BusiestHours(st.Hours, 1); len(top) == 1 {
		sum.BusiestHour, sum.BusiestLoad = top[0].Hour, top[0].Load
	}
	return st
}

// Explanation is the answer to an ad-hoc expression from the dashboard.
type Explanation struct {
	Expr        string       `json:"expr"`
	Description string       `json:"description,omitempty"`
	Issues      []cron.Issue `json:"issues"`
	Next        []time.Time  `json:"next"`
	Error       string       `json:"error,omitempty"`
}

// Explain describes one expression.
func Explain(expr string, now time.Time) Explanation {
	e := Explanation{Expr: expr, Issues: []cron.Issue{}, Next: []time.Time{}}
	s, err := cron.Parse(expr)
	if err != nil {
		e.Error = err.Error()
		return e
	}
	e.Description = describe.Describe(s)
	e.Issues = cron.Lint(s)
	e.Next = s.Times(now, nextRuns)
	return e
}
