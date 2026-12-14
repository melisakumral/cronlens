package main

import (
	"errors"
	"io"
	"time"

	"github.com/melisakumral/cronlens/internal/analysis"
	"github.com/melisakumral/cronlens/internal/report"
)

func init() {
	register(command{
		name:    "overlap",
		usage:   "overlap [flags] -f crontab",
		summary: "find jobs that run at the same time and the busiest hours",
		run:     runOverlap,
	})
}

func runOverlap(args []string, stdout, stderr io.Writer) error {
	var c common
	fs := newFlagSet("overlap", stderr)
	c.bind(fs, true)
	window := fs.Duration("window", 7*24*time.Hour, "how far ahead to look")
	top := fs.Int("top", 5, "number of busiest hours to list (0 to hide)")
	failOn := fs.String("fail-on", "", "exit with status 4 if a pair reaches this severity (low, medium, high)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if c.file == "" && len(pos) == 1 {
		c.file = pos[0]
	}
	if c.file == "" {
		return errors.New("-f <crontab> is required")
	}
	if *window <= 0 || *window > 366*24*time.Hour {
		return errors.New("-window must be between 1m and 8784h")
	}
	rank := map[string]int{"": 0, "low": 1, "medium": 2, "high": 3}
	threshold, ok := rank[*failOn]
	if !ok {
		return errors.New("-fail-on must be low, medium or high")
	}
	format, err := c.outFormat()
	if err != nil {
		return err
	}
	now, err := c.clock()
	if err != nil {
		return err
	}
	f, err := c.load()
	if err != nil {
		return err
	}
	from := now.Truncate(time.Minute)
	rep := analysis.Overlaps(f.Jobs, from, from.Add(*window))
	var busiest []analysis.Hour
	if *top > 0 {
		days := int((*window + 24*time.Hour - 1) / (24 * time.Hour))
		busiest = analysis.BusiestHours(analysis.HeatOver(f.Jobs, from, days), *top)
	}
	if err := report.Overlap(stdout, format, rep, busiest); err != nil {
		return err
	}
	if threshold > 0 {
		for _, p := range rep.Pairs {
			if rank[p.Severity] >= threshold {
				return exitError{4}
			}
		}
	}
	return nil
}
