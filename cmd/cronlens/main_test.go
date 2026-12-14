package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const demo = "../../testdata/crontab"

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsageAndVersion(t *testing.T) {
	code, out, _ := runCLI(t)
	if code != 0 || !strings.Contains(out, "explain") || !strings.Contains(out, "serve") {
		t.Errorf("usage: %d %s", code, out)
	}
	if code, out, _ := runCLI(t, "version"); code != 0 || !strings.HasPrefix(out, "cronlens ") {
		t.Errorf("version: %d %s", code, out)
	}
	if code, _, errs := runCLI(t, "bogus"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Errorf("unknown command: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "explain", "-h"); code != 0 {
		t.Errorf("-h exit %d", code)
	}
}

func TestExplain(t *testing.T) {
	code, out, _ := runCLI(t, "explain", "-now", "2026-12-15T12:00", "-tz", "UTC", "0 3 * * 1")
	if code != 0 || !strings.Contains(out, "Every Monday at 03:00") || !strings.Contains(out, "2026-12-21 03:00 Mon") {
		t.Errorf("explain: %d\n%s", code, out)
	}
	// Unquoted fields are joined back into one expression.
	if _, out, _ := runCLI(t, "explain", "0", "3", "*", "*", "1"); !strings.Contains(out, "Every Monday") {
		t.Errorf("unquoted fields: %s", out)
	}
	code, out, _ = runCLI(t, "explain", "-f", demo, "-format", "json", "-strict")
	if code != 3 {
		t.Errorf("strict should fail on the impossible date, got %d", code)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) < 15 {
		t.Fatalf("json rows: %v (%d)", err, len(rows))
	}
	if code, _, errs := runCLI(t, "explain"); code != 1 || !strings.Contains(errs, "give one or more") {
		t.Errorf("no args: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "explain", "-format", "xml", "@daily"); code != 1 {
		t.Errorf("bad format accepted")
	}
	if code, _, _ := runCLI(t, "explain", "-tz", "Mars/Olympus", "@daily"); code != 1 {
		t.Errorf("bad zone accepted")
	}
}

func TestNext(t *testing.T) {
	code, out, _ := runCLI(t, "next", "*/15 * * * *", "-n", "3", "-now", "2026-12-15T10:07", "-tz", "UTC")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 4 || !strings.Contains(lines[1], "10:15") || !strings.Contains(lines[3], "10:45") {
		t.Errorf("next: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "next", "-f", demo, "-job", "weekly-report", "-n", "2", "-now", "2026-12-15T00:00", "-tz", "UTC", "-format", "markdown")
	if code != 0 || !strings.Contains(out, "2026-12-21 08:00 Mon") || !strings.Contains(out, "2026-12-28 08:00 Mon") {
		t.Errorf("next job: %d\n%s", code, out)
	}
	if _, out, _ := runCLI(t, "next", "0 0 31 2 *"); !strings.Contains(out, "never fires") {
		t.Errorf("impossible: %s", out)
	}
	if code, _, errs := runCLI(t, "next", "-f", demo, "-job", "nope"); code != 1 || !strings.Contains(errs, "no job") {
		t.Errorf("missing job: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "next", "-n", "0", "@daily"); code != 1 {
		t.Error("-n 0 accepted")
	}
}

func TestOverlap(t *testing.T) {
	code, out, _ := runCLI(t, "overlap", demo, "-now", "2026-12-15T00:00", "-tz", "UTC", "-window", "24h")
	if code != 0 || !strings.Contains(out, "db-backup") || !strings.Contains(out, "files-backup") || !strings.Contains(out, "Peak:") {
		t.Errorf("overlap: %d\n%s", code, out)
	}
	if strings.Index(out, "high") > strings.Index(out, "medium") {
		t.Error("high severity should be listed first")
	}
	if code, _, _ := runCLI(t, "overlap", demo, "-fail-on", "high"); code != 4 {
		t.Errorf("fail-on high: %d", code)
	}
	if code, _, _ := runCLI(t, "overlap"); code != 1 {
		t.Error("missing file accepted")
	}
	if code, _, _ := runCLI(t, "overlap", demo, "-fail-on", "huge"); code != 1 {
		t.Error("bad fail-on accepted")
	}
}

func TestStdin(t *testing.T) {
	c := common{file: "-", stdin: strings.NewReader("0 5 * * * /bin/x\n")}
	f, err := c.load()
	if err != nil || len(f.Jobs) != 1 {
		t.Fatalf("stdin load: %v", err)
	}
}

func TestParseArgs(t *testing.T) {
	fs := newFlagSet("x", io.Discard)
	n := fs.Int("n", 1, "")
	pos, err := parseArgs(fs, []string{"a", "-n", "5", "b", "--", "-c"})
	if err != nil || *n != 5 || strings.Join(pos, ",") != "a,b,-c" {
		t.Errorf("pos=%v n=%d err=%v", pos, *n, err)
	}
}

func TestServe(t *testing.T) {
	if code, _, errs := runCLI(t, "serve", "-f", demo, "-addr", "0.0.0.0:0"); code != 1 || !strings.Contains(errs, "allow-remote") {
		t.Errorf("remote bind: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "serve"); code != 1 {
		t.Error("serve without a file accepted")
	}

	ctx, cancel := context.WithCancel(context.Background())
	addrc := make(chan string, 1)
	serveCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	serveListening = func(a string) { addrc <- a }
	defer func() { serveListening = func(string) {} }()
	done := make(chan int, 1)
	var out bytes.Buffer
	go func() {
		done <- run([]string{"serve", "-f", demo, "-addr", "127.0.0.1:0", "-token", "t0k", "-log-level", "error"}, &out, io.Discard)
	}()
	addr := <-addrc
	resp, err := http.Get("http://" + addr + "/api/state?token=t0k")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("state status %d", resp.StatusCode)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("serve exit %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop")
	}
	if !strings.Contains(out.String(), "?token=t0k#/overview") {
		t.Errorf("url not printed: %s", out.String())
	}
}
