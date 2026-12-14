package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
)

var fixed = time.Date(2026, 12, 15, 2, 52, 0, 0, time.UTC)

func newTestServer(t *testing.T, path string) *Server {
	t.Helper()
	s, err := New(Config{
		Addr:     "127.0.0.1:0",
		Token:    "secret",
		Load:     func() (*crontab.File, error) { return crontab.ParseFile(path, crontab.Options{}) },
		Watch:    path,
		Poll:     20 * time.Millisecond,
		Tick:     50 * time.Millisecond,
		Now:      func() time.Time { return fixed },
		Location: time.UTC,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckBind(t *testing.T) {
	ok := []string{"127.0.0.1:7878", "[::1]:80", "localhost:1"}
	for _, a := range ok {
		if err := CheckBind(a, false); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{"0.0.0.0:7878", ":7878", "192.0.2.10:80", "example.com:80"} {
		if err := CheckBind(a, false); err == nil || !strings.Contains(err.Error(), "-allow-remote") {
			t.Errorf("%s should be refused, got %v", a, err)
		}
		if err := CheckBind(a, true); err != nil {
			t.Errorf("%s with allow-remote: %v", a, err)
		}
	}
	if err := CheckBind("nonsense", true); err == nil {
		t.Error("malformed address accepted")
	}
}

func TestNewRejectsRemoteAndGeneratesToken(t *testing.T) {
	load := func() (*crontab.File, error) { return &crontab.File{}, nil }
	if _, err := New(Config{Addr: "0.0.0.0:1", Load: load}); err == nil {
		t.Error("remote bind accepted without AllowRemote")
	}
	if _, err := New(Config{Addr: "127.0.0.1:1"}); err == nil {
		t.Error("missing loader accepted")
	}
	s, err := New(Config{Addr: "127.0.0.1:1", Load: load, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) != 32 {
		t.Errorf("token %q", s.Token())
	}
}

func TestTokenGuard(t *testing.T) {
	s := newTestServer(t, "../../testdata/crontab")
	h := s.Handler()
	cases := []struct {
		name   string
		setup  func(r *http.Request)
		target string
		want   int
	}{
		{"none", func(*http.Request) {}, "/api/state", 401},
		{"wrong", func(r *http.Request) { r.Header.Set(TokenHeader, "nope") }, "/api/state", 401},
		{"header", func(r *http.Request) { r.Header.Set(TokenHeader, "secret") }, "/api/state", 200},
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret") }, "/api/state", 200},
		{"query", func(*http.Request) {}, "/api/state?token=secret", 200},
		{"static is public", func(*http.Request) {}, "/", 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.target, nil)
		c.setup(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.want)
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: missing Cache-Control", c.name)
		}
	}
}

func get(t *testing.T, h http.Handler, target string, v any) int {
	t.Helper()
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set(TokenHeader, "secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if v != nil {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("%s: %v\n%s", target, err, w.Body.String())
		}
	}
	return w.Code
}

func TestStateEndpoint(t *testing.T) {
	s := newTestServer(t, "../../testdata/crontab")
	var st State
	if code := get(t, s.Handler(), "/api/state", &st); code != 200 {
		t.Fatalf("status %d", code)
	}
	if st.Summary.Jobs < 15 || st.Summary.Errors != 1 || st.Summary.HighOverlaps < 1 {
		t.Errorf("summary = %+v", st.Summary)
	}
	if st.Summary.BusiestHour != 3 || len(st.Hours) != 24 || len(st.Calendar) != 42 {
		t.Errorf("busiest=%d hours=%d calendar=%d", st.Summary.BusiestHour, len(st.Hours), len(st.Calendar))
	}
	if st.CalStart != "2026-12-14" || st.Day != "2026-12-15" || st.Zone != "UTC" {
		t.Errorf("calendar start %s day %s zone %s", st.CalStart, st.Day, st.Zone)
	}
	for _, j := range st.Jobs {
		if j.ID == "feb-reconcile" && (j.Severity != "error" || len(j.Next) != 0) {
			t.Errorf("feb-reconcile = %+v", j)
		}
		if j.ID == "db-backup" && (len(j.Next) != 20 || j.Description != "Every day at 03:00" || j.Hours[3] != 1) {
			t.Errorf("db-backup = %+v", j)
		}
	}
}

func TestExplainEndpoint(t *testing.T) {
	s := newTestServer(t, "../../testdata/crontab")
	var e Explanation
	get(t, s.Handler(), "/api/explain?expr=0+3+*+*+1", &e)
	if e.Description != "Every Monday at 03:00" || len(e.Next) != 20 || !e.Next[0].Equal(time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("explain = %+v", e)
	}
	get(t, s.Handler(), "/api/explain?expr=0+0+31+2+*", &e)
	if len(e.Issues) == 0 || e.Issues[0].Code != "never-runs" {
		t.Errorf("issues = %+v", e.Issues)
	}
	get(t, s.Handler(), "/api/explain?expr=99+*+*+*+*", &e)
	if e.Error == "" {
		t.Error("bad expression should report an error")
	}
	if code := get(t, s.Handler(), "/api/explain?expr=", nil); code != 400 {
		t.Errorf("empty expr status %d", code)
	}
}

func TestReloadOnChangeAndEvents(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crontab")
	if err := os.WriteFile(path, []byte("0 3 * * * /bin/a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, path)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serve: %v", err)
		}
	}()

	req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/api/events?token=secret", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	events := make(chan string, 32)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				events <- v
			}
		}
	}()
	waitFor := func(name string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case e := <-events:
				if e == name {
					return
				}
			case <-deadline:
				t.Fatalf("no %s event", name)
			}
		}
	}
	waitFor("state")
	waitFor("tick")

	time.Sleep(30 * time.Millisecond)
	if err := os.WriteFile(path, []byte("0 3 * * * /bin/a\n0 4 * * * /bin/b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor("state")
	if st := s.State(); len(st.Jobs) != 2 || st.Version < 2 {
		t.Errorf("after reload: %d jobs, version %d", len(st.Jobs), st.Version)
	}

	// A file that cannot be read keeps the last good version and reports why.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitFor("state")
	if st := s.State(); len(st.Jobs) != 2 || st.Error == "" {
		t.Errorf("after delete: %d jobs, error %q", len(st.Jobs), st.Error)
	}
}
