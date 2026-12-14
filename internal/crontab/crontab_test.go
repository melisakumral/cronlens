package crontab

import (
	"strings"
	"testing"
	"time"
)

const sample = `
SHELL=/bin/bash
MAILTO="ops@example.com"

# Nightly dump
# cronlens: name=db-backup duration=40m
0 3 * * * /opt/backup/pg_dump.sh   --all

# first comment

*/15 * * * * /usr/local/bin/cache-purge
@daily   find /tmp -delete
61 * * * * broken
0 3 * *
# cronlens: duration=forever
0 1 * * * /opt/x.sh
0 4 * * * /opt/x.sh
`

func TestParse(t *testing.T) {
	f, err := Parse(strings.NewReader(sample), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Vars) != 2 || f.Vars[1].Value != "ops@example.com" {
		t.Errorf("vars = %+v", f.Vars)
	}
	if len(f.Jobs) != 7 {
		t.Fatalf("got %d jobs", len(f.Jobs))
	}
	db := f.Jobs[0]
	if db.ID != "db-backup" || db.Duration != 40*time.Minute || db.Comment != "Nightly dump" ||
		db.Line != 7 || db.Command != "/opt/backup/pg_dump.sh   --all" || !db.Valid() {
		t.Errorf("db job = %+v", db)
	}
	purge := f.Jobs[1]
	if purge.Comment != "" { // a blank line separates it from the comment
		t.Errorf("comment leaked: %q", purge.Comment)
	}
	if purge.ID != "cache-purge" || purge.Duration != DefaultDuration {
		t.Errorf("purge job = %+v", purge)
	}
	if daily := f.Jobs[2]; daily.Expr != "@daily" || daily.Command != "find /tmp -delete" || daily.ID != "find" {
		t.Errorf("macro job = %+v", daily)
	}
	if bad := f.Jobs[3]; bad.Valid() || !strings.Contains(bad.Err, "outside 0-59") {
		t.Errorf("bad job = %+v", bad)
	}
	if short := f.Jobs[4]; short.Valid() || !strings.Contains(short.Err, "expected a schedule") {
		t.Errorf("short job = %+v", short)
	}
	if dur := f.Jobs[5]; !strings.Contains(dur.Err, "bad duration") {
		t.Errorf("duration error missing: %+v", dur)
	}
	if f.Jobs[5].ID != "x-sh" || f.Jobs[6].ID != "x-sh-2" {
		t.Errorf("ids not unique: %s %s", f.Jobs[5].ID, f.Jobs[6].ID)
	}
}

func TestSystemCrontab(t *testing.T) {
	f, err := Parse(strings.NewReader("17 * * * * root cd / && run-parts /etc/cron.hourly\n0 0 * * * root\n"), Options{System: true})
	if err != nil {
		t.Fatal(err)
	}
	j := f.Jobs[0]
	if j.User != "root" || j.Command != "cd / && run-parts /etc/cron.hourly" {
		t.Errorf("system job = %+v", j)
	}
	if f.Jobs[1].Valid() {
		t.Error("a system line without a command must be rejected")
	}
}

func TestCommandSharingFieldText(t *testing.T) {
	f, _ := Parse(strings.NewReader("1 1 1 1 1 1\n"), Options{})
	if f.Jobs[0].Command != "1" {
		t.Errorf("command = %q", f.Jobs[0].Command)
	}
}

func TestParseFileDemo(t *testing.T) {
	f, err := ParseFile("../../testdata/crontab", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Path == "" || len(f.Jobs) < 15 {
		t.Fatalf("demo crontab has %d jobs", len(f.Jobs))
	}
	for _, j := range f.Jobs {
		if j.Err != "" {
			t.Errorf("demo job %s: %s", j.ID, j.Err)
		}
	}
	if _, err := ParseFile("does-not-exist", Options{}); err == nil {
		t.Error("missing file must fail")
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{"DB Backup!": "db-backup", "pg_dump.sh": "pg-dump-sh", "---": "job", "a  b": "a-b"}
	for in, want := range cases {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	if nameFromCommand("", 9) != "line-9" || nameFromCommand("/", 3) != "line-3" {
		t.Error("fallback names wrong")
	}
}
