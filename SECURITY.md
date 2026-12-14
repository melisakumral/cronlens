# Security policy

## Supported versions

Only the latest release receives fixes.

## Reporting a vulnerability

Please open a private security advisory on GitHub
(Security tab, "Report a vulnerability") instead of a public issue. Include
the version, the steps to reproduce and the impact you observed. You will get
a reply within a week.

## Design notes

- `cronlens serve` listens on 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is given.
- Every API request needs the access token (header `X-Cronlens-Token`,
  `Authorization: Bearer`, or the `token` query parameter used by the event
  stream). Tokens are compared in constant time. A random 128-bit token is
  generated when none is given.
- The dashboard is read-only: it never runs or edits crontab entries.
- Responses carry `Cache-Control: no-cache`, a restrictive
  Content-Security-Policy and `X-Frame-Options: DENY`.
