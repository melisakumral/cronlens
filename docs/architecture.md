# Architecture

cronlens is a single Go binary with no third-party dependencies. Each
package has one job, and the dependencies point one way: from the commands
down to the schedule parser.

```mermaid
flowchart TD
    CLI["cmd/cronlens<br/>explain · next · overlap · serve"]
    CT["internal/crontab<br/>lines, variables, annotations"]
    CR["internal/cron<br/>parse · next run · lint"]
    DE["internal/describe<br/>English sentences"]
    AN["internal/analysis<br/>runs · overlaps · heat · calendar"]
    RE["internal/report<br/>table · json · markdown"]
    SV["internal/server<br/>HTTP · SSE · token guard · embedded UI"]
    UI["ui/ (HTML, CSS, JS)<br/>overview · clock map · jobs · overlaps · calendar · about"]

    CLI --> CT --> CR
    CLI --> RE
    CLI --> SV
    RE --> AN
    SV --> AN --> CR
    SV --> DE --> CR
    SV -. "go:embed" .-> UI
```

## Schedules (`internal/cron`)

`Parse` turns a five-field expression or an `@` macro into a `Schedule`
that keeps both the parsed parts (for the sentence renderer) and a 64-bit
set per field (for matching). `Next` searches forward field by field: it
skips whole months, days and hours that cannot match, so even an
every-minute schedule over a year is cheap. The search gives up after nine
years, which covers the longest gap between two February 29ths; past that
point a schedule is considered impossible.

Day matching follows Vixie cron: if the day-of-month or day-of-week field
starts with `*`, both must match; if both are restricted, either one is
enough. `Lint` reports dates that never occur, leap-day-only schedules,
skipped short months, uneven `*/n` steps and the OR rule itself.

## Analysis (`internal/analysis`)

Jobs are expanded into runs `[start, start + duration)`. The duration comes
from a `# cronlens: duration=40m` annotation, or one minute by default.

- **Overlaps** walk every pair of run lists with two pointers. A run that
  started before the window still counts while it is running.
- **Peak** sweeps start and end events to find the moment with the most jobs
  running at once.
- **Hour heat** splits each run across the hours it covers, so a 55-minute
  backup at 02:30 heats both 02:00 and 03:00. This is the data behind the
  clock map.

## Server (`internal/server`)

```
browser ──GET /            (static, embedded)
        ──GET /api/state   ─┐
        ──GET /api/explain ─┼─ token guard (constant-time compare)
        ──GET /api/events  ─┘   SSE: state (on file change) + tick (clock)
```

The server polls the crontab's size and modification time. When either
changes it reloads the file and sends a `state` event; the page fetches
`/api/state` again. If a reload fails, the last good version stays on screen
with a banner. The listener refuses non-loopback addresses unless
`-allow-remote` is set.

## UI

Plain HTML, CSS and JavaScript with hash routing and no build step. The
clock map is SVG: 24 hour slices coloured on a blue to amber to red scale,
a ring of run ticks, inner lanes of duration arcs, and a hand that follows
the server clock. With `prefers-reduced-motion` the animations are turned
off and every element is drawn in its final state.
