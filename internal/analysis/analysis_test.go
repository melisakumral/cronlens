package analysis

import (
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/cronlens/internal/cron"
	"github.com/melisakumral/cronlens/internal/crontab"
)

func job(id, expr string, d time.Duration) crontab.Job {
	return crontab.Job{ID: id, Name: id, Expr: expr, Schedule: cron.MustParse(expr), Duration: d}
}

var day = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) // a Tuesday

func TestRunsAndUpcoming(t *testing.T) {
	jobs := []crontab.Job{
		job("a", "0 3 * * *", 10*time.Minute),
		job("b", "*/30 * * * *", time.Minute),
		{ID: "broken", Err: "bad"},
	}
	runs := Runs(jobs, day, day.AddDate(0, 0, 1))
	if len(runs) != 49 {
		t.Fatalf("got %d runs", len(runs))
	}
	for i := 1; i < len(runs); i++ {
		if runs[i].Start.Before(runs[i-1].Start) {
			t.Fatal("runs not sorted")
		}
	}
	up := Upcoming(jobs, day.Add(140*time.Minute), 3)
	if len(up) != 3 || up[0].JobID != "b" || up[1].Start.Hour() != 3 {
		t.Errorf("upcoming = %+v", up)
	}
	if !runs[0].End.Equal(runs[0].Start.Add(time.Minute)) {
		t.Error("run end should add the job duration")
	}
}

func TestOverlaps(t *testing.T) {
	jobs := []crontab.Job{
		job("db-backup", "0 3 * * *", 40*time.Minute),
		job("files-backup", "30 2 * * *", 55*time.Minute),
		job("log-rotate", "0 3 * * *", 6*time.Minute),
		job("report", "0 8 * * *", 5*time.Minute),
	}
	rep := Overlaps(jobs, day, day.AddDate(0, 0, 1))
	if len(rep.Pairs) != 3 {
		t.Fatalf("pairs = %+v", rep.Pairs)
	}
	top := rep.Pairs[0]
	if top.A != "db-backup" || top.B != "files-backup" || top.Minutes != 25 || top.Severity != "high" {
		t.Errorf("top pair = %+v", top)
	}
	if !top.First.Equal(day.Add(3*time.Hour)) || !top.FirstEnd.Equal(day.Add(3*time.Hour+25*time.Minute)) {
		t.Errorf("first window %v-%v", top.First, top.FirstEnd)
	}
	for _, p := range rep.Pairs {
		if p.A == "report" || p.B == "report" {
			t.Error("the 08:00 report overlaps nothing")
		}
	}
	if len(rep.Peak.Jobs) != 3 || !rep.Peak.At.Equal(day.Add(3*time.Hour)) {
		t.Errorf("peak = %+v", rep.Peak)
	}
}

func TestOverlapCarriesOverMidnight(t *testing.T) {
	jobs := []crontab.Job{
		job("late", "30 23 * * *", 90*time.Minute),
		job("early", "30 0 * * *", time.Minute),
	}
	rep := Overlaps(jobs, day, day.Add(2*time.Hour))
	if len(rep.Pairs) != 1 || rep.Pairs[0].Severity != "low" {
		t.Errorf("a run started yesterday should still overlap: %+v", rep.Pairs)
	}
}

func TestBackToBackIsNotOverlap(t *testing.T) {
	jobs := []crontab.Job{
		job("first", "0 1 * * *", 30*time.Minute),
		job("second", "30 1 * * *", 30*time.Minute),
	}
	rep := Overlaps(jobs, day, day.AddDate(0, 0, 1))
	if len(rep.Pairs) != 0 || len(rep.Peak.Jobs) != 1 {
		t.Errorf("touching runs must not overlap: %+v", rep)
	}
	if empty := Overlaps(nil, day, day.Add(time.Hour)); empty.Pairs == nil || empty.Peak.Jobs == nil {
		t.Error("empty report should use empty slices for JSON")
	}
}

func TestHourHeat(t *testing.T) {
	jobs := []crontab.Job{
		job("backup", "30 2 * * *", 55*time.Minute),
		job("purge", "*/15 * * * *", 2*time.Minute),
		job("prev", "0 23 * * *", 120*time.Minute),
	}
	h := HourHeat(jobs, day.Add(13*time.Hour))
	if len(h) != 24 {
		t.Fatal("expected 24 hours")
	}
	if h[2].Runs != 5 || h[2].Load != 30+8 {
		t.Errorf("02:00 = %+v", h[2])
	}
	if h[3].Load != 25+8 || h[3].Runs != 4 {
		t.Errorf("03:00 = %+v", h[3])
	}
	if h[0].Load != 60+8 { // carried over from 23:00 the evening before
		t.Errorf("00:00 = %+v", h[0])
	}
	if strings.Join(h[2].Jobs, ",") != "purge,backup" {
		t.Errorf("02:00 jobs = %v", h[2].Jobs)
	}
	top := BusiestHours(h, 2)
	if len(top) != 2 || top[0].Hour != 0 {
		t.Errorf("busiest = %+v", top)
	}
}

func TestWeekGridAndCalendar(t *testing.T) {
	j := job("weekly", "0 8 * * MON", time.Minute)
	g := WeekGrid(j, day)
	if g[1][8] != 1 || g[2][8] != 0 {
		t.Errorf("grid = %v", g[1])
	}
	cal := Calendar([]crontab.Job{j, job("first", "0 6 1 * *", time.Minute)}, day, 21)
	if len(cal) != 21 || cal[0].Date != "2026-12-15" {
		t.Fatalf("calendar = %+v", cal[0])
	}
	var mondays, firsts int
	for _, d := range cal {
		mondays += d.Jobs["weekly"]
		firsts += d.Jobs["first"]
	}
	if mondays != 3 || firsts != 1 {
		t.Errorf("mondays=%d firsts=%d", mondays, firsts)
	}
	if cal[17].Date != "2027-01-01" || cal[17].Runs != 1 {
		t.Errorf("new year = %+v", cal[17])
	}
}

func TestHeatOver(t *testing.T) {
	jobs := []crontab.Job{job("weekly", "0 8 * * MON", 30*time.Minute), job("daily", "0 8 * * *", 10*time.Minute)}
	h := HeatOver(jobs, day, 7)
	if h[8].Runs != 8 || h[8].Load != 30+70 || len(h[8].Jobs) != 2 {
		t.Errorf("08:00 over a week = %+v", h[8])
	}
}
