package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/cronlens/internal/analysis"
	"github.com/melisakumral/cronlens/internal/cron"
)

var t0 = time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{"": Table, "TABLE": Table, "json": JSON, "md": Markdown, "markdown": Markdown} {
		if got, err := ParseFormat(in); err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("xml should be rejected")
	}
}

func explainRows() []ExplainRow {
	return []ExplainRow{
		{Expr: "0 3 * * 1", Description: "Every Monday at 03:00", Next: &t0, Issues: []cron.Issue{}},
		{Expr: "0 0 31 2 *", Description: "On the 31st", Issues: []cron.Issue{{Severity: cron.SevError, Code: "never-runs", Message: "never runs"}}},
		{Expr: "61 * * * *", Error: "minute out of range"},
	}
}

func TestExplainTable(t *testing.T) {
	var b bytes.Buffer
	if err := Explain(&b, Table, explainRows()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"EXPRESSION", "Every Monday at 03:00", "2026-12-21 03:00 Mon", "error: never runs", "invalid", "error: minute out of range"} {
		if !strings.Contains(out, want) {
			t.Errorf("table output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "JOB") {
		t.Error("JOB column should only appear when rows have ids")
	}
}

func TestExplainMarkdownAndJSON(t *testing.T) {
	rows := explainRows()
	rows[0].ID = "weekly|report"
	var b bytes.Buffer
	if err := Explain(&b, Markdown, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), "| JOB | EXPRESSION |") || !strings.Contains(b.String(), `weekly\|report`) ||
		!strings.Contains(b.String(), `0 3 \* \* 1`) {
		t.Errorf("markdown:\n%s", b.String())
	}
	b.Reset()
	if err := Explain(&b, JSON, rows); err != nil {
		t.Fatal(err)
	}
	var back []ExplainRow
	if err := json.Unmarshal(b.Bytes(), &back); err != nil || len(back) != 3 || back[2].Error == "" {
		t.Errorf("json round trip: %v %+v", err, back)
	}
}

func TestNext(t *testing.T) {
	rows := []NextRow{{Time: t0, Expr: "0 3 * * 1"}, {Time: t0.AddDate(0, 0, 7), Job: "db", Expr: "0 3 * * 1"}}
	var b bytes.Buffer
	if err := Next(&b, Table, rows); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[2], "2026-12-28 03:00 Mon") || !strings.Contains(lines[1], " - ") {
		t.Errorf("next table:\n%s", b.String())
	}
}

func TestOverlap(t *testing.T) {
	rep := analysis.Report{
		From: t0, To: t0.Add(24 * time.Hour),
		Pairs: []analysis.Pair{{A: "db", B: "files", Count: 1, Minutes: 85, First: t0, FirstEnd: t0.Add(85 * time.Minute), Severity: "high"}},
		Peak:  analysis.Peak{At: t0, Jobs: []string{"db", "files", "rotate"}},
	}
	busy := []analysis.Hour{{Hour: 3, Runs: 4, Load: 75, Jobs: []string{"db"}}}
	for _, f := range []Format{Table, Markdown} {
		var b bytes.Buffer
		if err := Overlap(&b, f, rep, busy); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"high", "1h25m", "Peak: 3 jobs", "03:00", "1h15m"} {
			if !strings.Contains(b.String(), want) {
				t.Errorf("%s output missing %q:\n%s", f, want, b.String())
			}
		}
	}
	var b bytes.Buffer
	if err := Overlap(&b, JSON, rep, busy); err != nil || !strings.Contains(b.String(), `"busiest"`) {
		t.Errorf("json: %v %s", err, b.String())
	}
	b.Reset()
	_ = Overlap(&b, Table, analysis.Report{}, nil)
	if !strings.Contains(b.String(), "No overlapping jobs") {
		t.Errorf("empty report: %s", b.String())
	}
}
