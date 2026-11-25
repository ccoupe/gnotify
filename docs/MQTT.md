# MQTT compatibility notes

## Historical contract

The existing notifier projects use Homie-style MQTT paths. The current
`/Volumes/Projects/iot/dpymsg/pi5.json` configuration sets `homie_device` to
`pi5_notify`, producing the Version 1 display capability topic:

```text
homie/pi5_notify/display/text   plain text notification payload
```

Older notifier code also uses these command-oriented aliases:

```text
homie/<device>/display/text/set   plain text payload
homie/<device>/display/cmd/set    command/settings payload
```

The historical command handler recognizes these general forms:

```json
{"cmd": "on"}
{"cmd": "off"}
{"cmd": "update"}
{"settings": {"font": 1, "stroke": "white", "blank": 5, "background": "black"}}
```

The old implementation also advertises Homie metadata such as `$homie`, `$name`,
`$state`, `$mac`, `$localip`, `$nodes`, and display property metadata.
Reproducing that metadata in `gnotify` should be an explicit compatibility
feature, not an accidental requirement.

## Recommended adapter boundary

Keep MQTT-specific details in one adapter. Convert a text message or approved
JSON message into the internal notification object described in
`docs/ARCHITECTURE.md`. The rest of the application should not depend on Paho
callback objects or MQTT topic strings.

The Go MQTT client is `github.com/eclipse/paho.mqtt.golang`.

At minimum, the adapter should:

- subscribe after connection and resubscribe after reconnect;
- decode UTF-8 safely;
- reject malformed command JSON with a warning rather than crashing;
- distinguish text messages from control/settings commands;
- avoid duplicate delivery caused by reconnect or retained messages, if retained
  messages are not desired;
- make QoS and retained-message behavior explicit in configuration.

## Compatibility risks found in the historical code

- Topic names and directions vary between projects (`.../set`, `.../control`,
  and `.../control/set`).
- The current `/Volumes/Projects/iot/dpymsg/pi5.json` contains the misspelled
  `luma_arg` key. It still works because the code's default mechanism supplies
  the expected `luma_args` value.
- Device-specific JSON files contain local hostnames and assumptions.
- `pi5.json` uses `mqtt_client_name` and `homie_device` set to `pi5_notify`,
  which establishes the expected device-specific topic prefix.
- MQTT callback code starts threads for every message but has no shared queue
  policy.
- The old notifier has no REST service and no five-entry queue.
- `tblogin` subscribes to a broader set of application topics and should not be
  treated as the canonical notification protocol.

## Confirmed v1 compatibility policy

1. Preserve the two legacy display topics as input compatibility aliases.
2. Treat plain text on `display/text` (and the legacy `display/text/set`) as a
   notification.
3. Keep control commands separate from notification submission.
4. Make the device name, broker address, and other machine-specific
   topic/configuration values settable per machine.
5. Use drop-oldest behavior when the five-entry queue is full.
6. Keep the intranet deployment unauthenticated unless the threat model changes.
7. Do not retain any MQTT topic used by `gnotify`.
8. Treat MQTT as one-way input; do not require a response topic.
9. Add integration tests using a fake MQTT client rather than requiring a live
   broker.

The MQTT topic represents the Version 1 capability: submitting a notification to
a display. It is not a request for status or a response. The configured/default
topic is `homie/<device>/display/text`, with `<device>` set per machine; legacy
`/set` aliases remain supported. MQTT uses best-effort delivery (QoS 0), with no
retained messages. The MQTT notification payload should use the same schema as
the `POST /cmd` REST request.
