package cron

import (
	"strings"
	"testing"
)

func codes(issues []Issue) string {
	var c []string
	for _, i := range issues {
		c = append(c, i.Code)
	}
	return strings.Join(c, ",")
}

func TestLint(t *testing.T) {
	cases := map[string]string{
		"0 3 * * 1":         "",
		"0 0 31 2 *":        "never-runs",
		"0 0 30 2 *":        "never-runs",
		"0 0 31 4,6,9,11 *": "never-runs",
		"0 12 29 2 *":       "leap-year-only",
		"0 0 31 * *":        "skips-short-months",
		"0 0 31 2 1":        "dom-or-dow", // the weekday rescues the date
		"*/7 * * * *":       "uneven-step",
		"0 */5 * * *":       "uneven-step",
		"*/15 */6 * * *":    "",
		"* * * * *":         "every-minute",
		"@reboot":           "reboot",
		"0 9 1 * 5":         "dom-or-dow",
		"0 0 */31 2 *":      "",
	}
	for expr, want := range cases {
		if got := codes(Lint(MustParse(expr))); got != want {
			t.Errorf("Lint(%q) = %q, want %q", expr, got, want)
		}
	}
}

func TestLintMessages(t *testing.T) {
	is := Lint(MustParse("0 0 31 2 *"))
	if !strings.Contains(is[0].Message, "February") || is[0].Severity != SevError {
		t.Errorf("unexpected issue %+v", is[0])
	}
	is = Lint(MustParse("*/7 * * * *"))
	if !strings.Contains(is[0].Message, "after 56 is 4") {
		t.Errorf("gap not explained: %s", is[0].Message)
	}
	is = Lint(MustParse("0 0 31 * *"))
	if !strings.Contains(is[0].Message, "April") || strings.Contains(is[0].Message, "January") {
		t.Errorf("short months wrong: %s", is[0].Message)
	}
}

func TestWorst(t *testing.T) {
	if Worst(nil) != "" {
		t.Error("no issues should have no severity")
	}
	if w := Worst([]Issue{{Severity: SevInfo}, {Severity: SevWarn}}); w != SevWarn {
		t.Errorf("got %s", w)
	}
	if w := Worst([]Issue{{Severity: SevWarn}, {Severity: SevError}, {Severity: SevInfo}}); w != SevError {
		t.Errorf("got %s", w)
	}
	if w := Worst([]Issue{{Severity: SevInfo}}); w != SevInfo {
		t.Errorf("got %s", w)
	}
}
