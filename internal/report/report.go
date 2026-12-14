// Package report writes command results as an aligned table, JSON or
// Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/melisakumral/cronlens/internal/analysis"
	"github.com/melisakumral/cronlens/internal/cron"
)

// Format is an output format.
type Format string

// Supported formats.
const (
	Table    Format = "table"
	JSON     Format = "json"
	Markdown Format = "markdown"
)

// ParseFormat accepts table, json, markdown (or md).
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(s) {
	case "table", "":
		return Table, nil
	case "json":
		return JSON, nil
	case "markdown", "md":
		return Markdown, nil
	}
	return "", fmt.Errorf("unknown format %q (want table, json or markdown)", s)
}

// TimeLayout is used for times in table and Markdown output.
const TimeLayout = "2006-01-02 15:04 Mon"

// ExplainRow is one explained expression.
type ExplainRow struct {
	ID          string       `json:"id,omitempty"`
	Expr        string       `json:"expr"`
	Description string       `json:"description,omitempty"`
	Next        *time.Time   `json:"next,omitempty"`
	Issues      []cron.Issue `json:"issues"`
	Error       string       `json:"error,omitempty"`
}

// NextRow is one upcoming run.
type NextRow struct {
	Time time.Time `json:"time"`
	Job  string    `json:"job,omitempty"`
	Expr string    `json:"expr"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// table writes rows with a header using either tabwriter or Markdown.
func table(w io.Writer, f Format, header []string, rows [][]string) error {
	if f == Markdown {
		var b strings.Builder
		b.WriteString("| " + strings.Join(header, " | ") + " |\n|")
		for range header {
			b.WriteString("---|")
		}
		b.WriteString("\n")
		for _, r := range rows {
			cells := make([]string, len(r))
			for i, c := range r {
				cells[i] = mdEscape(c)
			}
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
		_, err := io.WriteString(w, b.String())
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range rows {
		_, _ = fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	return tw.Flush()
}

func mdEscape(s string) string {
	if s == "" {
		return " "
	}
	return strings.NewReplacer("|", `\|`, "*", `\*`, "\n", " ").Replace(s)
}

// Explain writes explained expressions.
func Explain(w io.Writer, f Format, rows []ExplainRow) error {
	if f == JSON {
		return writeJSON(w, rows)
	}
	withID := false
	for _, r := range rows {
		if r.ID != "" {
			withID = true
		}
	}
	header := []string{"EXPRESSION", "MEANING", "NEXT RUN", "NOTES"}
	if withID {
		header = append([]string{"JOB"}, header...)
	}
	var out [][]string
	for _, r := range rows {
		next := "-"
		if r.Next != nil {
			next = r.Next.Format(TimeLayout)
		}
		desc := r.Description
		notes := issueText(r.Issues)
		if r.Error != "" {
			desc, notes = "invalid", "error: "+r.Error
		}
		row := []string{r.Expr, desc, next, notes}
		if withID {
			row = append([]string{r.ID}, row...)
		}
		out = append(out, row)
	}
	return table(w, f, header, out)
}

func issueText(issues []cron.Issue) string {
	var parts []string
	for _, i := range issues {
		parts = append(parts, string(i.Severity)+": "+i.Message)
	}
	return strings.Join(parts, "; ")
}

// Next writes upcoming runs.
func Next(w io.Writer, f Format, rows []NextRow) error {
	if f == JSON {
		return writeJSON(w, rows)
	}
	header := []string{"#", "TIME", "JOB", "EXPRESSION"}
	var out [][]string
	for i, r := range rows {
		job := r.Job
		if job == "" {
			job = "-"
		}
		out = append(out, []string{fmt.Sprint(i + 1), r.Time.Format(TimeLayout), job, r.Expr})
	}
	return table(w, f, header, out)
}

// Overlap writes an overlap report followed by the busiest hours.
func Overlap(w io.Writer, f Format, rep analysis.Report, busiest []analysis.Hour) error {
	if f == JSON {
		return writeJSON(w, struct {
			analysis.Report
			Busiest []analysis.Hour `json:"busiest"`
		}{rep, busiest})
	}
	if f == Markdown {
		_, _ = fmt.Fprintf(w, "## Overlaps %s to %s\n\n", rep.From.Format(TimeLayout), rep.To.Format(TimeLayout))
	}
	if len(rep.Pairs) == 0 {
		_, _ = fmt.Fprintln(w, "No overlapping jobs in the window.")
	} else {
		var out [][]string
		for _, p := range rep.Pairs {
			out = append(out, []string{
				p.Severity, p.A, p.B, fmt.Sprint(p.Count), fmtMinutes(p.Minutes),
				p.First.Format(TimeLayout) + " - " + p.FirstEnd.Format("15:04"),
			})
		}
		if err := table(w, f, []string{"SEVERITY", "JOB A", "JOB B", "TIMES", "SHARED", "FIRST WINDOW"}, out); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintln(w)
	if len(rep.Peak.Jobs) > 1 {
		_, _ = fmt.Fprintf(w, "Peak: %d jobs at once at %s (%s)\n\n", len(rep.Peak.Jobs),
			rep.Peak.At.Format(TimeLayout), strings.Join(rep.Peak.Jobs, ", "))
	}
	if len(busiest) == 0 {
		return nil
	}
	if f == Markdown {
		_, _ = fmt.Fprintln(w, "### Busiest hours")
		_, _ = fmt.Fprintln(w)
	}
	var out [][]string
	for _, h := range busiest {
		out = append(out, []string{fmt.Sprintf("%02d:00", h.Hour), fmt.Sprint(h.Runs), fmtMinutes(h.Load), strings.Join(h.Jobs, ", ")})
	}
	return table(w, f, []string{"HOUR", "RUNS", "LOAD", "STARTING"}, out)
}

func fmtMinutes(m float64) string {
	if m >= 60 {
		return fmt.Sprintf("%dh%02dm", int(m)/60, int(m)%60)
	}
	return fmt.Sprintf("%dm", int(m))
}
