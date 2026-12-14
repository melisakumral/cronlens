// Package crontab reads crontab files into jobs with parsed schedules.
//
// Besides standard lines, a comment of the form
//
//	# cronlens: name=db-backup duration=40m
//
// directly above a job names it and declares how long it usually runs,
// which the overlap analysis uses. Other comments above a job become its
// description.
package crontab

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/melisakumral/cronlens/internal/cron"
)

// DefaultDuration is assumed for jobs without a duration annotation.
const DefaultDuration = time.Minute

// Job is one scheduled line of a crontab.
type Job struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Expr     string         `json:"expr"`
	Command  string         `json:"command"`
	Comment  string         `json:"comment,omitempty"`
	User     string         `json:"user,omitempty"`
	Line     int            `json:"line"`
	Duration time.Duration  `json:"-"`
	Schedule *cron.Schedule `json:"-"`
	Err      string         `json:"error,omitempty"`
}

// Valid reports whether the job has a usable schedule.
func (j Job) Valid() bool { return j.Schedule != nil && j.Err == "" }

// Var is an environment assignment such as MAILTO=ops@example.com.
type Var struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}

// File is a parsed crontab.
type File struct {
	Path string `json:"path,omitempty"`
	Vars []Var  `json:"vars"`
	Jobs []Job  `json:"jobs"`
}

// Options control parsing.
type Options struct {
	// System expects a user column after the schedule, as in /etc/crontab
	// and /etc/cron.d files.
	System bool
}

var envLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

const annotation = "cronlens:"

// Parse reads a crontab. Lines that fail to parse are kept as jobs with
// Err set so they can be reported; only read errors are returned.
func Parse(r io.Reader, opts Options) (*File, error) {
	f := &File{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var notes []string
	var meta map[string]string
	seen := map[string]int{}
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
			notes, meta = nil, nil
			continue
		case strings.HasPrefix(line, "#"):
			body := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			if rest, ok := strings.CutPrefix(body, annotation); ok {
				meta = parseMeta(rest)
			} else if body != "" {
				notes = append(notes, body)
			}
			continue
		}
		if m := envLine.FindStringSubmatch(line); m != nil {
			f.Vars = append(f.Vars, Var{m[1], strings.Trim(m[2], `"'`), n})
			notes, meta = nil, nil
			continue
		}
		job := parseJob(line, n, opts)
		job.Comment = strings.Join(notes, " ")
		job.Duration = DefaultDuration
		if v := meta["name"]; v != "" {
			job.Name = v
		}
		if v := meta["duration"]; v != "" {
			if d, err := time.ParseDuration(v); err == nil && d > 0 {
				job.Duration = d
			} else if job.Err == "" {
				job.Err = fmt.Sprintf("bad duration %q in annotation", v)
			}
		}
		if job.Name == "" {
			job.Name = nameFromCommand(job.Command, n)
		}
		job.ID = uniqueID(slug(job.Name), seen)
		f.Jobs = append(f.Jobs, job)
		notes, meta = nil, nil
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// ParseFile reads and parses the crontab at path.
func ParseFile(p string, opts Options) (*File, error) {
	fh, err := os.Open(p) // #nosec G304 -- the path is chosen by the operator
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	f, err := Parse(fh, opts)
	if err != nil {
		return nil, err
	}
	f.Path = p
	return f, nil
}

func parseJob(line string, n int, opts Options) Job {
	j := Job{Line: n}
	fields := strings.Fields(line)
	want := 5
	if strings.HasPrefix(fields[0], "@") {
		want = 1
	}
	need := want + 1
	if opts.System {
		need++
	}
	if len(fields) < need {
		j.Expr = strings.Join(fields[:min(want, len(fields))], " ")
		j.Err = fmt.Sprintf("expected a schedule and a command, got %d fields", len(fields))
		return j
	}
	j.Expr = strings.Join(fields[:want], " ")
	rest := fields[want:]
	if opts.System {
		j.User, rest = rest[0], rest[1:]
	}
	// Keep the command's original spacing.
	j.Command = strings.TrimSpace(skipFields(line, len(fields)-len(rest)))
	s, err := cron.Parse(j.Expr)
	if err != nil {
		j.Err = err.Error()
		return j
	}
	j.Schedule = s
	return j
}

func parseMeta(s string) map[string]string {
	out := map[string]string{}
	for _, kv := range strings.Fields(s) {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			out[strings.ToLower(k)] = v
		}
	}
	return out
}

func nameFromCommand(cmd string, line int) string {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return "line-" + strconv.Itoa(line)
	}
	base := path.Base(fields[0])
	if base == "." || base == "/" {
		return "line-" + strconv.Itoa(line)
	}
	return base
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "job"
	}
	return out
}

func uniqueID(base string, seen map[string]int) string {
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return base + "-" + strconv.Itoa(seen[base])
}

// skipFields returns s after its first k whitespace-separated fields.
func skipFields(s string, k int) string {
	s = strings.TrimLeft(s, " \t")
	for ; k > 0; k-- {
		i := strings.IndexAny(s, " \t")
		if i < 0 {
			return ""
		}
		s = strings.TrimLeft(s[i:], " \t")
	}
	return s
}
