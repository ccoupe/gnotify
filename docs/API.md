# gnotify API

## REST

`POST /cmd`

Request content type: `application/json`.

The initial notification payload is:

```json
{"text": "Dinner is ready"}
```

The same payload schema is used by MQTT. The endpoint is intentionally one-way
and returns only:

```text
OK
```

Successful requests return HTTP 200. Malformed requests return HTTP 400. The
service is intended for a trusted intranet and currently has no authentication.

## MQTT

The Version 1 display capability uses a configurable topic of the form:

```text
homie/<device>/display/text
```

For example:

```text
homie/pi5_notify/display/text
```

Payloads use the same JSON object as REST. Delivery is QoS 0, topics are not
retained, and there is no response topic. Legacy `/set` topic aliases may be
configured for compatibility.

The Go MQTT client is `github.com/eclipse/paho.mqtt.golang`.
