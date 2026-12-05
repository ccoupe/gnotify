# gnotify

Go application for Linux and macOS machines — primarily Raspberry Pi's with HDMI
screens — using [go-gui](https://github.com/go-gui-org/go-gui) for the display
backend. Also buildable for embedded microcontrollers via TinyGo (future).

Version 1 of the notification concept was prototyped in Python across
`/Volumes/Projects/iot/notify`, `/Volumes/Projects/iot/dpymsg` (with several
variations such as `dpyluma.py`), and `/Volumes/Projects/iot/tblogin/`.

This project adds an HTTP REST server alongside MQTT, a bounded message queue
(5 entries, 5-minute expiry), and a display scheduler that cycles the queue with
go-gui rendering.

## Architecture

- **Transport adapters** (MQTT + REST) submit notifications into a shared
  thread-safe FIFO queue.
- **Message store** enforces the 5-entry / 5-minute / drop-oldest policy.
- **Display scheduler** wakes per-minute and on arrival, cycles through live
  entries in arrival order, and hands snapshots to the display backend.
- **Display backend** renders via go-gui (desktop) or a custom embedded driver
  (future TinyGo targets for ST7789/ILI9341 controllers).

## Building

```sh
make build          # build the desktop GUI binary (go-gui, default)
make build-linux    # cross-build Linux go-gui binaries for x86_64 and aarch64
make build-nogui    # build a headless binary that falls back to the console
make run            # build and run with the default config
make run-nogui      # build and run a headless binary
make test           # run unit tests
make install        # install to /usr/local/bin
make clean
```

The default `make build` links the go-gui window backend. Select
`backend = "gogui"` in the TOML configuration to open a window. Use
`make build-nogui` for a headless build; that binary has no go-gui backend, so a
`backend = "gogui"` config logs a warning and falls back to the console.
The native GUI event loop runs on the main thread; closing the window stops
the service, and Ctrl-C requests the window close.

`make build-linux` writes `bin/gnotify-linux-amd64` (x86_64) and
`bin/gnotify-linux-arm64` (aarch64). Use `make build-linux-amd64` or
`make build-linux-arm64` to build just one. These targets use Go 1.27 or newer
and do not need a C cross-compiler; the Linux host still needs a desktop
session (X11 or Wayland) to open the window.

## Logging

All components log via `log/slog`. Three flags control the logger; the logger is
configured before any component starts, so they apply everywhere. Defaults match
the previous behavior (info level, text format, stderr), so nothing changes
unless you opt in:

```sh
./bin/gnotify -c config.example.toml \
  -log-level debug   # debug, info (default), warn, or error
  -log-format json   # text (default) or json
  -log-file /var/log/gnotify.log   # path; empty (default) logs to stderr
```

An invalid `-log-level` or `-log-format` logs a warning and falls back to the
corresponding default rather than refusing to start. A log file is opened in
append mode so restarts do not clobber previous logs.

See `Makefile` for the full target list.

## Configuration

TOML configuration file. An example is `config.example.toml`.

### Fonts and notification layout

Set the font per machine, rather than scaling automatically with window size:

```toml
[display]
backend = "gogui"
width = 800
height = 600
font_name = ""      # empty = go-gui default; otherwise an installed font family
font_height = 102   # fixed font size in logical pixels, not physical pixels
```

The omitted font height defaults to 96. Actual line spacing comes from the font's
metrics, so this is not a guarantee of an exact glyph or line height. Restart the
service after changing configuration.

Text is centered in a **two-line viewport**, roughly eight wide characters across
and limited to the window width. Short one- or two-word messages use one word per
line. Longer messages wrap by measured word widths; overwide words split at rune
boundaries. More than two lines causes **two-line paging every second**. When
the queue is ready to switch, the display finishes the current pass and holds
its last page until the next message is ready. A short message also gets at
least one second unless it expires or is dropped. The font never shrinks to fit
the whole message. Blanking clears all text. When the queue has been empty for
`idle.delay_seconds` (default 120), a clock screensaver takes over: the date
(`DD/MM`) on the top line and the time (`HH:MM`, 24-hour by default) on the
bottom line, refreshed each second. It resumes notifications the moment one
arrives; set `[idle] enabled = false` to blank instead.

On small displays, tune both family and height on the actual hardware. A useful
starting test is `Wide words WWW narrow iii`, followed by a longer notification.
Larger displays normally use larger configured fonts; a two-inch display might
show only about four words at once, depending on their widths.

- **Linux:** `fc-list : family | sort -u` lists installed families when Fontconfig
  tools are available. `fc-match 'DejaVu Sans'` shows the likely system match;
  verify the result visually in gnotify because backend font catalogs can differ.
- **macOS:** use Font Book to inspect installed family names. Try an installed
  family such as Helvetica or Menlo, or leave the name empty for the default.
- Use the **family name**, not a `.ttf` filename. Missing families may fall back;
  the GUI logs a warning when the requested name is absent from the backend's
  available family list. Aliases can also trigger that warning.

Ansible equivalents are `gnotify_display_font_name` and
`gnotify_display_font_height`.

## Deployment

Machine-specific deployments use an Ansible playbook:

```sh
ansible-playbook gnotify-playbook.yml -i <inventory>
```

See `gnotify-playbook.yml` and the host task files under `ansible/`.

## Project documentation

- [`AGENTS.md`](AGENTS.md) — contributor and agent guidance.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — component boundaries, queue/scheduler behavior.
- [`docs/MQTT.md`](docs/MQTT.md) — legacy MQTT compatibility and protocol notes.
- [`docs/API.md`](docs/API.md) — REST and MQTT payload schema.
- [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — build, test, and deployment notes.

The historical Python projects are at `/Volumes/Projects/iot/` on the
development workstation (SMB mount of the Linux `~/Projects` tree). They are
behavioral references only, not dependencies.
