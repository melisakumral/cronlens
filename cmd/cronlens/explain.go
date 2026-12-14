package main

import (
	"errors"
	"io"
	"strings"
	"time"

	"github.com/melisakumral/cronlens/internal/cron"
	"github.com/melisakumral/cronlens/internal/describe"
	"github.com/melisakumral/cronlens/internal/report"
)

func init() {
	register(command{
		name:    "explain",
		usage:   "explain [flags] <expr>... | -f crontab",
		summary: "describe schedules in plain English and flag bad dates",
		run:     runExplain,
	})
}

func runExplain(args []string, stdout, stderr io.Writer) error {
	var c common
	fs := newFlagSet("explain", stderr)
	c.bind(fs, true)
	strict := fs.Bool("strict", false, "exit with status 3 when a schedule never runs or does not parse")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	format, err := c.outFormat()
	if err != nil {
		return err
	}
	now, err := c.clock()
	if err != nil {
		return err
	}
	var rows []report.ExplainRow
	switch {
	case c.file != "":
		f, err := c.load()
		if err != nil {
			return err
		}
		for _, j := range f.Jobs {
			row := report.ExplainRow{ID: j.ID, Expr: j.Expr, Issues: []cron.Issue{}, Error: j.Err}
			if j.Schedule != nil {
				fill(&row, j.Schedule, now)
				row.Error = j.Err
			}
			rows = append(rows, row)
		}
	case len(pos) > 0:
		for _, expr := range expressions(pos) {
			row := report.ExplainRow{Expr: expr, Issues: []cron.Issue{}}
			if s, err := cron.Parse(expr); err != nil {
				row.Error = err.Error()
			} else {
				fill(&row, s, now)
			}
			rows = append(rows, row)
		}
	default:
		return errors.New("give one or more expressions or -f <crontab>")
	}
	if err := report.Explain(stdout, format, rows); err != nil {
		return err
	}
	if *strict {
		for _, r := range rows {
			if r.Error != "" || cron.Worst(r.Issues) == cron.SevError {
				return exitError{3}
			}
		}
	}
	return nil
}

func fill(row *report.ExplainRow, s *cron.Schedule, now time.Time) {
	row.Description = describe.Describe(s)
	row.Issues = cron.Lint(s)
	if next, ok := s.Next(now); ok {
		row.Next = &next
	}
}

// expressions accepts both quoted expressions ("0 3 * * 1") and the
// fields of a single expression passed unquoted (0 3 '*' '*' 1).
func expressions(args []string) []string {
	if len(args) == 5 && !strings.Contains(strings.Join(args, ""), " ") && !strings.HasPrefix(args[0], "@") {
		if _, err := cron.Parse(strings.Join(args, " ")); err == nil {
			return []string{strings.Join(args, " ")}
		}
	}
	return args
}
