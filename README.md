<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="cronlens" width="300">
  </picture>
</p>

<p align="center">Read cron schedules as sentences, see which jobs collide, and catch dates that never come.</p>

<p align="center">
  <a href="https://github.com/melisakumral/cronlens/actions/workflows/ci.yml"><img src="https://github.com/melisakumral/cronlens/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/melisakumral/cronlens/actions/workflows/codeql.yml"><img src="https://github.com/melisakumral/cronlens/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <img src="https://img.shields.io/badge/go-1.25-00ADD8" alt="Go 1.25">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

## What it does

Servers run routine work with cron: a database dump every night, a report
every Monday, log rotation, cache purges. Each schedule is written as five
terse fields such as `0 3 * * 1`, so it is hard to tell what runs when, and
easy to miss that three heavy jobs all start at 03:00.

cronlens reads a crontab and:

- turns every schedule into English: `0 3 * * 1` becomes "Every Monday at 03:00";
- computes the next runs (20 by default) in any time zone;
- finds jobs whose runs overlap, ranks the pairs by severity and reports the
  peak concurrency and busiest hours;
- flags schedules that can never fire (`0 0 31 2 *`, February 31), run only
  in leap years, skip short months, or use `*/n` steps that do not divide the
  hour evenly;
- serves a local dashboard with a 24-hour clock map that warms from blue to
  red where job time piles up.

It understands the standard five fields, names (`JAN`, `MON`), lists, ranges
and steps, the `@yearly`, `@monthly`, `@weekly`, `@daily`, `@hourly` and
`@reboot` macros, system crontabs with a user column, and the Vixie cron day
rule: when both day of month and day of week are restricted, a day matches if
**either** does.

## Architecture

```mermaid
flowchart LR
    F[(crontab)] --> CT[crontab<br/>parser]
    CT --> CR[cron<br/>parse, next, lint]
    CR --> DE[describe<br/>sentences]
    CR --> AN[analysis<br/>runs, overlaps, heat]
    AN --> RE[report<br/>table, json, markdown]
    AN --> SV[server<br/>API, SSE, token]
    DE --> SV
    SV --> UI[embedded dashboard]
    RE --> CLI[explain, next, overlap]
```

Standard library only; the dashboard is embedded with `go:embed`. See
[docs/architecture.md](docs/architecture.md) for details.

## Screenshots

| Overview | Clock map |
|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Clock map](docs/screenshots/clock-map.png) |
| **Jobs** | **Job detail** |
| ![Jobs](docs/screenshots/jobs.png) | ![Job detail](docs/screenshots/job-detail.png) |
| **Overlaps** | **Calendar** |
| ![Overlaps](docs/screenshots/overlaps.png) | ![Calendar](docs/screenshots/calendar.png) |

The About page explains the syntax and the day rule: ![About](docs/screenshots/about.png)

## Install

```sh
go install github.com/melisakumral/cronlens/cmd/cronlens@latest
```

Or download a binary for Linux, macOS or Windows (amd64 and arm64) from the
[releases page](https://github.com/melisakumral/cronlens/releases). To build
from a checkout: `make build` (output in `bin/`).

## Usage

```
cronlens explain [flags] <expr>... | -f crontab   describe schedules and flag bad dates
cronlens next    [flags] <expr> | -f crontab      list the next run times
cronlens overlap [flags] -f crontab               find colliding jobs and busy hours
cronlens serve   [flags] -f crontab               open the dashboard on 127.0.0.1
```

Common flags: `-format table|json|markdown`, `-tz Europe/Istanbul`,
`-now 2026-12-15T09:00` (pretend time), `-system` (user column), and
`-f -` to read standard input.

### explain

```console
$ cronlens explain "0 3 * * 1" "*/7 0-5 * * *" "0 0 31 2 *"
EXPRESSION     MEANING                                  NEXT RUN              NOTES
0 3 * * 1      Every Monday at 03:00                    2026-12-21 03:00 Mon
*/7 0-5 * * *  Every 7 minutes between 00:00 and 05:59  2026-12-16 00:00 Wed  warn: */7 in the minute field restarts every hour: the gap after 56 is 4, not 7
0 0 31 2 *     On February 31 at 00:00                  -                     error: never runs: day 31 does not exist in February
```

`-strict` exits with status 3 when a schedule never runs or does not parse,
which makes it usable as a CI check on a crontab in a repository.

### next

```console
$ cronlens next -n 3 "0 9 1 * 5"
#  TIME                  JOB  EXPRESSION
1  2026-12-18 09:00 Fri  -    0 9 1 * 5
2  2026-12-25 09:00 Fri  -    0 9 1 * 5
3  2027-01-01 09:00 Fri  -    0 9 1 * 5
```

With `-f crontab` it merges the upcoming runs of all jobs; `-job <id>`
narrows it to one.

### overlap

```console
$ cronlens overlap -f testdata/crontab -window 24h -top 3
SEVERITY  JOB A         JOB B           TIMES  SHARED  FIRST WINDOW
high      db-backup     files-backup    1      25m     2026-12-15 03:00 Tue - 03:25
medium    db-backup     feed-sync       6      18m     2026-12-15 03:00 Tue - 03:03
medium    db-backup     metrics-rollup  1      8m      2026-12-15 03:00 Tue - 03:08
...

Peak: 6 jobs at once at 2026-12-15 03:00 Tue (cache-purge, db-backup, feed-sync, files-backup, log-rotate, metrics-rollup)

HOUR   RUNS  LOAD   STARTING
03:00  16    1h54m  db-backup, log-rotate, cache-purge, feed-sync, metrics-rollup
02:00  15    1h13m  cache-purge, feed-sync, metrics-rollup, files-backup
00:00  15    47m    cache-purge, tmp-cleanup, feed-sync, metrics-rollup
```

Overlaps use each job's expected duration. Declare it, and a name, in a
comment directly above the job:

```
# Nightly PostgreSQL dump
# cronlens: name=db-backup duration=40m
0 3 * * * /opt/backup/pg_dump.sh --target s3://backups.example.com/db
```

Jobs without a duration count as one minute. `-fail-on medium` exits with
status 4 when a pair reaches that severity.

### serve

```console
$ cronlens serve -f testdata/crontab
cronlens dashboard: http://127.0.0.1:7878/?token=4f0c...#/overview
```

The dashboard has six pages: Overview, Clock map, Jobs (with an expression
playground and a detail page per job), Overlaps, Calendar and About. It
reloads live over server-sent events whenever the crontab file changes.

Container demo, published on the host loopback only:

```sh
CRONLENS_TOKEN=change-me docker compose -f deploy/docker-compose.yml up --build
```

## Security note

cronlens only reads crontab files; it never runs or edits jobs. The
dashboard listens on 127.0.0.1 by default and refuses any other address
unless `-allow-remote` is passed. Every API call needs the access token
(random 128-bit by default, or `-token` / `CRONLENS_TOKEN`), compared in
constant time. See [SECURITY.md](SECURITY.md).

## Development

```sh
make fmt vet lint test
make demo   # dashboard with testdata/crontab and token "demo"
```

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, Copyright (c) 2026 Melisa. See [LICENSE](LICENSE).
