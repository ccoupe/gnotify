# Changelog

## Unreleased

### Idle clock screensaver

An empty queue now hands off to an `IdleProvider` instead of blanking
unconditionally. The built-in provider is a digital clock that stays blank until
the queue has been empty for a configurable delay (default **120 s**), then shows
the date and time: `DD/MM` on the top line and `HH:MM` (24-hour by default) on
the bottom line, refreshed each second. Any arrival ends the idle period and
restarts the delay, so the clock does not flash between short messages.
Disabling the provider restores blank-on-empty.

- `internal/idle/` — new `IdleProvider` clock with `Begin`/`End`/`Content` and a
  test suite (delay, end/reset, custom formats).
- `internal/scheduler/` — added the `IdleProvider` interface plus
  `WithIdleProvider`/`WithIdleTick` options; empty queue drives the provider via
  a dedicated idle ticker (default 1 s) that does not disturb a live display.
- `internal/config/` — new `[idle]` section: `enabled` (default on, via `*bool`
  so `enabled = false` is honored), `delay_seconds` (default 120),
  `date_format` (`02/01`), `time_format` (`15:04`).
- Wired through `main.go`; example config and Ansible template updated.

### Configurable logging

The logger is now configured from command-line flags (defaults match prior
behavior, so nothing changes unless opted in). The default logger is set before
the component loggers are created, so `component=scheduler`/`mqtt`/`http`
inherit it.

```sh
-log-level  debug|info|warn|error   # default info
-log-format text|json               # default text
-log-file  <path>                   # default stderr
```

- `main.go` — `setupLogging` + `parseLogLevel`/`openLogWriter`/`newSlogHandler`
  helpers; log files open in append mode. Invalid level/format warn and fall
  back to the default rather than exiting.
- `main_test.go` — coverage for level parsing, handler format/level, and
  stderr/append output.

### Build fix: go-gui window

`make build` now compiles with `-tags gogui` by default, so a
`backend = "gogui"` config opens a window instead of silently printing to the
console. New `build-nogui`/`run-nogui` targets build the headless console
binary. The headless `main_nogogui.go` stub now logs a clear `WARN` (with the
rebuild command) instead of falling back to the console silently.

## Notes and open items

- `time_format` defaults to 24-hour `15:04`; set `time_format = "03:04"` for a
  12-hour clock. (The `hh:mm` request was read as 24-hour to avoid an ambiguous
  AM/PM display; it is configurable.)
- `delay_seconds = 0` in config is coerced to the 120 s default; use a small
  positive value (e.g. `1`) for an immediate clock.
- A future follow-up could expose logging under a `[log]` TOML section as an
  alternative to the flags.
- The window only renders in a GUI session; run over SSH with a forwarded display,
  or use `make run-nogui` on a headless host.
