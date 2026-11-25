# Contributing to `gnotify`

## Project purpose

`gnotify` is the Go rewrite of several notification/display experiments:

- `/Volumes/Projects/iot/notify` — the original Raspberry Pi/Luma MQTT notifier.
- `/Volumes/Projects/iot/dpymsg` — a refactoring with interchangeable Luma and Tk display devices.
- `/Volumes/Projects/iot/tblogin` — a larger Tkinter front panel that embeds the notification window and consumes related MQTT topics.

The current repository contains project documentation and an initial Go skeleton.
Do not assume that the full implementation described below already exists.

## Intended behavior

The target service should:

1. Accept notifications over MQTT and an HTTP REST API.
2. Queue at most five incoming messages.
3. Expire/purge messages five minutes after arrival.
4. Have a display worker copy the oldest queued entry and pass it to a display
   implementation.
5. Let the display implementation handle line wrapping and scrolling.
6. Re-evaluate the queue about once per minute. If there is no newer message,
   repeat the current message, for a maximum of five minutes/updates.
7. Run on Raspberry Pi display hosts, Linux, and macOS using go-gui. Embedded
   microcontroller targets (ESP32, Raspberry Pi Pico) via TinyGo are a future
   phase.

These are requirements from the root `README.md`, not an existing implementation
contract. See `docs/ARCHITECTURE.md` and `docs/MQTT.md` for the current design
notes and unresolved decisions.

## Source-of-truth and compatibility

- New implementation code belongs in this repository; do not edit the historical
  projects to make `gnotify` work.
- Treat the old projects as behavioral references only. They contain known bugs,
  inconsistent names, and deployment-specific paths.
- Preserve compatibility with the existing Homie-style display topics unless a
  deliberate migration is documented.
- Never commit credentials, local IP addresses that are not intended to be
  public, device-specific secrets, or generated build output.

## Before changing code

1. Read `README.md`, this file, and the relevant document under `docs/`.
2. Inspect existing code and tests before selecting an API or dependency.
3. Check `git status --short --branch`; avoid overwriting unrelated work.
4. Keep changes small and independently testable.
5. If a requirement is ambiguous, record the assumption in the change
   description and ask the maintainer rather than silently inventing protocol
   behavior.

## Development conventions

- Use the Go standard library for queueing, timing, and HTTP unless a dependency
  has a clear benefit.
- The GUI framework is [go-gui](https://github.com/go-gui-org/go-gui)
  (`github.com/go-gui-org/go-gui`).
- The MQTT client is `github.com/eclipse/paho.mqtt.golang`.
- Keep transport, queue/scheduling, and display rendering separate. MQTT/HTTP
  callbacks must not directly manipulate a GUI or hardware device.
- Use thread-safe channels/mutexes for the message queue and make
  shutdown/cancellation explicit (context.Context).
- Validate message length, encoding, and malformed JSON at the transport
  boundary.
- Use structured logging (`log/slog`); do not log credentials or full sensitive
  payloads. The logger is configured in `main` from `-log-level`,
  `-log-format`, and `-log-file` flags (defaults: info, text, stderr) and must
  be set before the component loggers are created.
- Make time-dependent behavior injectable or otherwise testable. Avoid tests
  that sleep for five minutes.
- Provide unit tests for queue expiry, overflow policy, repeat timing,
  malformed payloads, and display selection.
- Build and install via `Makefile`; complex deploys use Ansible playbooks.

## Useful historical commands

The old projects were installed from the NFS-mounted `~/Projects` tree.
Historical examples include:

```sh
# Old Luma/Tk notifier installation (device-specific)
make install
sudo systemctl enable --now notify-luma.service

# Old tblogin installation (device-specific user systemd service)
make install
systemctl --user enable --now tblogin.service
```

Do not copy these commands into a new deployment guide without verifying the new
service names, paths, and user.

## Review checklist

- Does the change preserve the five-message/five-minute requirements?
- Are queue ordering and expiry behavior explicit and tested?
- Can MQTT and REST submit concurrently without races?
- Can a display backend be replaced or mocked?
- Does shutdown stop timers, MQTT loops, HTTP servers, and hardware cleanly?
- Are configuration and deployment instructions updated?
- Are protocol changes documented in `docs/MQTT.md` and, when applicable, a REST
  API document?

## Confirmed project decisions

- Legacy MQTT display topics remain supported.
- Machine-specific broker, device, and topic settings must be configurable.
- The queue holds five entries; when full, adding a new entry drops the oldest.
- Every entry expires five minutes after arrival, including while waiting.
- An empty queue is handed to an idle provider. The built-in provider is a
  digital-clock screensaver that appears after a configurable idle delay
  (default 120 seconds), showing DD/MM over a 24-hour HH:MM. The provider is
  behind an `IdleProvider` abstraction; disabling it restores blank-on-empty.
- Target display/platform direction is go-gui on Linux, macOS, and Raspberry Pi
  (`pi0note1`), with Linux Mint (`nopi`) and macOS (`mini2`) test
  environments. Embedded microcontroller targets (ESP32, Raspberry Pi Pico) via
  TinyGo are a future phase.
- The deployment is trusted intranet-only and currently needs no credentials.
- Notifications are normally short, at ten words or fewer.

## Confirmed API/configuration decisions

- The REST entry point is `POST /cmd` with a JSON body and only an OK response.
- REST and MQTT are one-way submission mechanisms and should use the same
  notification payload schema.
- MQTT topics used by `gnotify` must never be retained.
- MQTT uses best-effort delivery (QoS 0).
- The MQTT topic represents the Version 1 display-notification capability; the
  default form is `homie/<device>/display/text`, with device/topic details
  configurable per machine.
- TOML is preferred for machine-specific configuration.

## Remaining decisions

See the **Open decisions** section in `docs/ARCHITECTURE.md`. In particular,
confirm the MQTT QoS/retained behavior, canonical configurable topic naming, and
the final REST response/error contract.
