package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
	"github.com/melisakumral/cronlens/internal/report"
)

// common holds the flags shared by the analysis commands.
type common struct {
	file   string
	format string
	tz     string
	now    string
	system bool
	stdin  io.Reader
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func (c *common) bind(fs *flag.FlagSet, withFormat bool) {
	fs.StringVar(&c.file, "f", "", "crontab file to read (- for standard input)")
	fs.StringVar(&c.tz, "tz", "", "time zone for run times, e.g. Europe/Istanbul (default: local)")
	fs.StringVar(&c.now, "now", "", "pretend the current time is this (2006-01-02T15:04)")
	fs.BoolVar(&c.system, "system", false, "the crontab has a user column (/etc/crontab style)")
	if withFormat {
		fs.StringVar(&c.format, "format", "table", "output format: table, json or markdown")
	}
}

func (c *common) location() (*time.Location, error) {
	if c.tz == "" {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(c.tz)
	if err != nil {
		return nil, fmt.Errorf("time zone: %w", err)
	}
	return loc, nil
}

// clock returns the reference time in the selected zone.
func (c *common) clock() (time.Time, error) {
	loc, err := c.location()
	if err != nil {
		return time.Time{}, err
	}
	if c.now == "" {
		return time.Now().In(loc), nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, c.now, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot read -now %q (want 2006-01-02T15:04)", c.now)
}

func (c *common) outFormat() (report.Format, error) { return report.ParseFormat(c.format) }

func (c *common) load() (*crontab.File, error) {
	opts := crontab.Options{System: c.system}
	if c.file == "-" {
		in := c.stdin
		if in == nil {
			in = os.Stdin
		}
		return crontab.Parse(in, opts)
	}
	return crontab.ParseFile(c.file, opts)
}

// parseArgs parses flags that may appear before, between or after the
// positional arguments, which flag.Parse alone does not allow. A lone "--"
// ends flag parsing.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}
