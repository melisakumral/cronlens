# Contributing

Thanks for taking the time to improve cronlens.

## Development

cronlens uses only the Go standard library. You need Go 1.25 or newer and,
for linting, golangci-lint v2.

```sh
make fmt vet lint test   # or the individual go commands
make demo                # dashboard with the demo crontab, token "demo"
```

The dashboard lives in `internal/server/ui` as plain HTML, CSS and
JavaScript. There is no build step: edit, rebuild the binary, reload.

## Guidelines

- Keep commits small and focused; use Conventional Commit messages
  (`feat(cron): ...`, `fix(ui): ...`, `test(analysis): ...`).
- Add a test with every behaviour change. Schedule semantics follow Vixie
  cron; if you change them, add the case to `internal/cron/schedule_test.go`.
- New findings go in `internal/cron/lint.go` with a stable `code`.
- Do not add third-party dependencies.
