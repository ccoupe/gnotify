# Development and deployment notes

## Current repository state

The repository contains an initial Go skeleton and documentation. The first
implementation milestone should include:

- `internal/store/store.go` — thread-safe five-entry FIFO store with independent
  TTL and drop-oldest overflow.
- `internal/scheduler/scheduler.go` — one-minute display scheduler with
  repeat-until-expiry, blank-on-empty, and an idle-provider (screensaver)
  hook.
- `internal/idle/idle.go` — `IdleProvider` implementations; the built-in clock
  screensaver shows DD/MM over HH:MM after a configurable idle delay.
- `internal/httpapi/httpapi.go` — HTTP adapter for `POST /cmd`, returning `OK`.
- `internal/mqtt/mqtt.go` — shared JSON payload parsing and QoS 0 subscriptions
  via `github.com/eclipse/paho.mqtt.golang`.
- `internal/config/config.go` — TOML configuration loading.
- `internal/display/display.go` — `Display` interface.
- `internal/display/console.go` — console/fake display backend for testing.
- `internal/display/gogui.go` — go-gui desktop display backend.
- `tests/` — queue expiry, overflow, scheduler, idle screensaver, and
  blank-screen tests.

The go-gui display backend requires Go 1.26+ and builds with native backends
(Metal on macOS, X11/Wayland on Linux). Embedded microcontroller targets via
TinyGo (ESP32, Raspberry Pi Pico with ST7789/ILI9341 drivers) are a future
phase.

## Dependencies

- **go-gui** — `github.com/go-gui-org/go-gui` (cloned locally at
  `/Volumes/ssd1/go-gui`, also available via `go get`).
- **Paho MQTT** — `github.com/eclipse/paho.mqtt.golang`.
- **TOML** — `github.com/pelletier/go-toml/v2` (or similar).
- **Go** — 1.26+ (the go-gui minimum).
- **TinyGo** — for embedded builds (future phase).

## Build system

A `Makefile` handles building, testing, and installing:

```sh
make build          # build the desktop binary
make run            # run with the default config
make test           # run unit tests
make install        # install to /usr/local/bin
make clean
```

For complex deployments across multiple hosts, use the Ansible playbook
(`gnotify-playbook.yml`).

## Suggested implementation order

1. Specify the machine-configurable MQTT/REST settings and final payload schema
   in `docs/MQTT.md`; the REST entry point is `POST /cmd` with JSON.
2. Add TOML configuration loading.
3. Add a small internal notification model and thread-safe FIFO/expiry store
   with drop-oldest behavior.
4. Add deterministic scheduler tests using an injectable clock.
5. Add a fake display backend and test rendering calls without hardware.
6. Add the go-gui display backend for desktop testing.
7. Add MQTT and REST adapters around the core.
8. Add a command-line/headless mode for local testing.
9. Add deployment configuration only after the runtime paths and service user are
   known.
10. (Future) Add TinyGo build targets and embedded LCD drivers.

## Local quality checks

Run the tests with:

```sh
go test ./...
go vet ./...
```

Build the binary with:

```sh
make build
```

Run the application with:

```sh
./bin/gnotify -c config.example.toml
# optional logging flags: -log-level debug|info|warn|error (default info),
# -log-format text|json (default text), -log-file <path> (default stderr)
```

Then submit a notification from another terminal:

```sh
curl -X POST http://127.0.0.1:8080/cmd \
  -H 'Content-Type: application/json' \
  -d '{"text":"Hello display"}'
```

The console display backend requires no external dependencies. The go-gui
backend requires a desktop environment (or a headless X server on Linux).

## Deployment

Machine-specific deployments use an Ansible playbook:

```sh
ansible-playbook gnotify-playbook.yml -i <inventory>
```

The playbook should:

- Install the Go runtime (if not present).
- Build the `gnotify` binary.
- Install the binary to `/usr/local/bin`.
- Install a per-host TOML configuration file.
- Create and enable a systemd service (Linux hosts).
- Handle upgrade/rollback.

## Deployment cautions from the old projects

- The historical Makefiles copy files into `/usr/local/lib/...`, create virtual
  environments there, and install host-specific JSON based on `hostname`.
- Service files differ between system and user systemd
  (`notify-luma.service` versus `tblogin.service`).
- Some launch scripts hard-code `/home/ccoupe/tb-env`,
  `/home/pi/.Xauthority`, or `DISPLAY=:0.0`.
- These paths are not portable and must not be copied into `gnotify` unchanged.
- A future deployment guide should state the service account, config path,
  display environment, permissions for SPI/I2C/GPIO, MQTT credentials, and
  upgrade/rollback procedure.

## Documentation maintenance

Update these documents when behavior changes:

- `README.md`: user-facing project overview and quick start.
- `AGENTS.md`: contributor rules and project invariants.
- `docs/ARCHITECTURE.md`: component boundaries and queue/scheduler semantics.
- `docs/MQTT.md`: topic, payload, QoS, retention, and compatibility details.
- `docs/API.md`: REST and MQTT payload schema.
- This file: supported platforms, commands, dependencies, and deployment.
