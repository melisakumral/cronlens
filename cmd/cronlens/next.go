package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/melisakumral/cronlens/internal/analysis"
	"github.com/melisakumral/cronlens/internal/cron"
	"github.com/melisakumral/cronlens/internal/crontab"
	"github.com/melisakumral/cronlens/internal/report"
)

func init() {
	register(command{
		name:    "next",
		usage:   "next [flags] <expr> | -f crontab [-job id]",
		summary: "list the next run times (20 by default)",
		run:     runNext,
	})
}

func runNext(args []string, stdout, stderr io.Writer) error {
	var c common
	fs := newFlagSet("next", stderr)
	c.bind(fs, true)
	n := fs.Int("n", 20, "number of runs to list")
	jobID := fs.String("job", "", "with -f, only this job")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *n < 1 || *n > 10000 {
		return errors.New("-n must be between 1 and 10000")
	}
	format, err := c.outFormat()
	if err != nil {
		return err
	}
	now, err := c.clock()
	if err != nil {
		return err
	}
	var rows []report.NextRow
	if c.file != "" {
		f, err := c.load()
		if err != nil {
			return err
		}
		jobs, err := selectJobs(f.Jobs, *jobID)
		if err != nil {
			return err
		}
		expr := map[string]string{}
		for _, j := range jobs {
			expr[j.ID] = j.Expr
		}
		for _, r := range analysis.Upcoming(jobs, now, *n) {
			rows = append(rows, report.NextRow{Time: r.Start, Job: r.JobID, Expr: expr[r.JobID]})
		}
	} else {
		exprs := expressions(pos)
		if len(exprs) != 1 {
			return errors.New("give exactly one expression (quote it) or -f <crontab>")
		}
		s, err := cron.Parse(exprs[0])
		if err != nil {
			return err
		}
		for _, t := range s.Times(now, *n) {
			rows = append(rows, report.NextRow{Time: t, Expr: s.Expr})
		}
	}
	if len(rows) == 0 && format == report.Table {
		_, _ = fmt.Fprintln(stdout, "No upcoming runs: the schedule never fires.")
		return nil
	}
	return report.Next(stdout, format, rows)
}

func selectJobs(jobs []crontab.Job, id string) ([]crontab.Job, error) {
	if id == "" {
		return jobs, nil
	}
	var ids []string
	for _, j := range jobs {
		if j.ID == id {
			return []crontab.Job{j}, nil
		}
		ids = append(ids, j.ID)
	}
	return nil, fmt.Errorf("no job %q (have: %s)", id, strings.Join(ids, ", "))
}
