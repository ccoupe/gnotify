# `gnotify` architecture notes

## Status

This document describes the intended design inferred from the root README and the
historical projects. It is not a claim that these components have been
implemented.

## Historical behavior

### `notify`

The original `/Volumes/Projects/iot/notify` program is a Raspberry Pi/Luma OLED
notifier. It subscribes to Homie-style topics:

- `homie/<device>/display/cmd/set`
- `homie/<device>/display/text/set`

Command payloads are JSON-like objects supporting `on`, `off`, `demo`, `update`,
and display settings. Text is a plain string. It wraps text to the device width,
scrolls every second when needed, and hides the display after five minutes
without a new message. It has no HTTP API and no bounded message queue.

### `dpymsg`

`/Volumes/Projects/iot/dpymsg` separates the display implementation into
`LumaMessageDevice` and `TkMessageDevice`. Both expose operations such as
`display_text`, `set_font`, `set_stroke`, `set_background`, and `set_timeout`.
MQTT handling remains outside the device class. The project is deployed as a
systemd service under `/usr/local/lib/mqttnotify` and uses per-host JSON
configuration.

### `tblogin`

`/Volumes/Projects/iot/tblogin` is a Tkinter front panel. It subscribes to
several TrumpyBear topics and also contains a notification window. Its
notification UI is useful evidence that a display backend may need to coexist
with a larger GUI, but it should not be made a dependency of `gnotify`.

## Proposed component boundaries

```text
MQTT adapter ─┐
               ├─> message validation ─> bounded message store ─> display scheduler ─> display backend
REST adapter ──┘                                                       │
                                                                       └─> status/metrics logging
```

### Transport adapters

- Convert incoming protocol payloads into one internal notification object.
- Validate required fields and reject malformed requests without killing the
  worker.
- Never render text or touch GUI/hardware from a network callback.
- Report accepted/rejected/expired messages through logs and, eventually,
  metrics.

### Message store

The store should be the only owner of queue ordering and expiry. A notification
should carry at least:

- a unique ID;
- text;
- arrival time using a monotonic clock for age calculations;
- optional source/priority/metadata, if approved by the protocol decision;
- expiry time (arrival + five minutes).

The confirmed policy is FIFO, maximum depth five, independent expiry five minutes
after arrival, and drop-oldest overflow. Displayed messages remain in the
store for cycling until expiry or overflow. If expiry leaves the queue empty,
the display is handed to the idle provider. The idle provider is a small
abstraction so the empty-queue screen can be a digital-clock screensaver
instead of a permanently blank screen.

### Idle provider (screensaver)

While the queue is empty the scheduler drives an `IdleProvider` instead of
blanking unconditionally. The built-in provider is a digital clock that stays
blank until the queue has been empty for a configurable delay (default 120
seconds), then shows the date and time: `DD/MM` on the top line and `HH:MM`
(24-hour by default) on the bottom line, refreshed once a second. The delay
restarts whenever a notification resumes the queue, so the clock does not flash
between short messages. Disabling the provider (`[idle] enabled = false`) keeps
the original blank-on-empty behavior. The provider is behind an interface, so a
future screensaver (for example a weather or status display) can replace the
clock without touching the scheduler.

### Display scheduler

The scheduler should wake when a message arrives and approximately once per
minute thereafter. It should:

- select the next live entry in arrival order, wrapping after the last entry;
- hand a copy/snapshot to the display backend;
- avoid blocking the network adapters;
- cancel and restart display timers safely;
- hand the display to the idle provider when there are no live entries.

When the queue is empty the scheduler begins an idle period and lets the idle
provider decide what to show. The provider reports its content each idle tick; a
blank result clears the display, non-blank content is shown. A new arrival ends
the idle period so the provider's delay starts again on the next empty queue.
The provider's content is re-painted only when it actually changes, so a steady
minute-precision clock is not redrawn every tick.

The store retains at most five messages total, including the one currently
displayed. Each scheduler wake (new arrival or one-minute tick) advances to the
entry after the last displayed entry in arrival order, wrapping to the oldest
live entry at the end. With one live entry, that message repeats. If the last
displayed entry expired or was dropped on overflow, cycling resumes at the
oldest live entry. Arrival signals may coalesce; retained entries remain
available for later ticks. If a switch would interrupt the current paging pass
of an entry that is still live and retained, the scheduler asks the display to
hold the final page at the end of the pass. On completion, the scheduler selects
again from the live queue rather than keeping a potentially expired next entry.
Expiry and overflow can still interrupt paging.

Displaying or cycling never changes an entry's original arrival-plus-five-
minutes expiry. Expired entries are purged before selection. An empty store is
handed to the idle provider (blank until the screensaver delay elapses, then the
clock). Messages are normally ten words or fewer.

### Display backend

Define a small Go interface, independent of go-gui or any hardware driver:

```go
type Display interface {
    Show(text string)
    Blank()
    Close()
}
```

Wrapping, font selection, and scrolling belong in the backend implementation. A
fake backend should be sufficient for scheduler tests. The desktop backend uses
go-gui (`github.com/go-gui-org/go-gui`). A future embedded backend will drive
ST7789/ILI9341 LCD controllers via TinyGo.

The desktop renderer uses machine-specific `display.font_name` and
`display.font_height` from TOML. Height is a fixed go-gui font size in logical
pixels; actual line spacing is measured from the font. It does not auto-scale
with window size or shrink to fit a message. An empty family uses the framework
default; an omitted/zero height defaults to 96. Negative/non-finite heights are
configuration errors.

Following `tblogin/login.py`, text occupies a centered two-line viewport with a
width of roughly eight wide characters (twice the measured width of `MWTH`),
capped by the window width. Messages of one or two words use one word per line;
longer messages wrap greedily at word boundaries using measured rendered widths.
Overwide words split at Unicode rune boundaries rather than disappearing beyond
the viewport; a single glyph wider than the viewport is still clipped. Whitespace
is normalized. Only two lines are visible at once, regardless of window height.

Pages advance by two lines, with a fresh one-second timer for each page,
including a single-page message. At the end of a pass, the GUI wraps to page
one unless the scheduler requested a switch; then it holds the final page
rather than repainting page one just before the switch. New text cancels the
previous page's timer and starts at page one. Repeating the same text does not
reset an active pass, but resumes paging if the display was holding the final
page. Empty text clears the viewport. Paging stops on explicit shutdown and
when the native window closes.

## Reliability and lifecycle

- MQTT reconnect behavior must not duplicate messages unexpectedly.
- REST requests should return a useful result even when the display is
  disconnected; accepted messages remain a queue concern, not a rendering
  guarantee.
- A clean shutdown (via `context.Context` cancellation) must stop the HTTP
  server, MQTT network loop, scheduler timers, and display resources.
- Use monotonic time (`time.Now()` in Go uses a monotonic clock component) for
  TTL and scheduling; wall-clock timestamps are for logs/API responses only.

## Open decisions

The remaining decisions before full implementation are:

1. Which embedded microcontroller targets (ESP32, Raspberry Pi Pico, etc.) and
   which LCD controllers (ST7789, ILI9341) are needed for TinyGo builds?
2. What exact go-gui window configuration and sizing is needed per display
   host?

The initial REST contract is `POST /cmd` with JSON, using the same notification
payload schema as MQTT. TOML is the preferred configuration format.

## Portability boundary explained

The **portability boundary** is the line between code that should behave
identically everywhere and code that must know about a particular operating
system or display runtime.

Recommended boundary:

- **Portable core:** notification model, validation, five-entry queue,
  drop-oldest policy, five-minute expiry, scheduler, REST `/cmd` handling, MQTT
  message conversion, and tests. This code should not import go-gui, GPIO, or
  hardware-specific modules.
- **Platform adapters:** HTTP/MQTT runtime glue, TOML configuration loading, and
  process/lifecycle integration for each host.
- **Display adapters:** go-gui rendering on desktop hosts (`nopi`, `mini2`,
  `pi0note1`); a custom TinyGo driver for embedded targets (future). These
  adapters implement the same small `Display` interface.

This does not mean every machine must run the exact same display stack. It means
the queue and notification behavior can be tested on `nopi` and `mini2` without
hardware, while the display backend is selected at compile time or via
configuration.

## Confirmed platform and policy decisions

- Legacy MQTT topics remain supported.
- Machine-specific MQTT/display settings must be configurable; do not hard-code
  one node's values.
- Queue overflow drops the oldest entry.
- Each entry expires five minutes after arrival, including while waiting in the
  queue.
- An empty/expired queue is handed to an idle provider. The built-in provider
  is a digital-clock screensaver that appears after a configurable idle delay
  (default 120 seconds), rendering DD/MM over a 24-hour HH:MM. The behavior is
  behind an `IdleProvider` abstraction so other idle content can replace it.
  later.
- Target display technology is go-gui on desktop platforms; embedded
  microcontroller targets via TinyGo are a future phase.
- Initial named environments are `pi0note1` (Raspberry Pi Zero 2 W), `nopi`
  (Linux Mint test node), and `mini2` (macOS test node). Platform capability
  detection/configuration should be explicit.
- The network is trusted intranet-only; no MQTT credentials or REST
  authentication are currently required.
- The REST endpoint is `POST /cmd` with a JSON request body and only an OK
  response; it is one-way, like MQTT.
- REST and MQTT are one-way submission mechanisms and should use the same
  notification payload schema.
- MQTT topics used by `gnotify` must never be retained.
- The MQTT topic represents the Version 1 display-notification capability; the
  default form is `homie/<device>/display/text`, with device/topic details
  configurable per machine.
- MQTT uses best-effort delivery (QoS 0) and no topics are retained.
- TOML is preferred for machine-specific configuration.
