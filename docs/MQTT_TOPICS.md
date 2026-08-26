# MQTT Topics

Topic schema, payload formats, QoS, and direction for every message in the system.
The broker is Mosquitto: anonymous on `localhost:1883` in dev
([mosquitto.conf](../mosquitto.conf)), authenticated in production
([DEPLOYMENT.md](DEPLOYMENT.md)).

---

## Topic schema

```
home/{room}/{device}/cmd     commands   → consumed by the ESP32
home/{room}/{device}/state   confirmations → consumed by the backend
```

- `{room}` — logical room, e.g. `demo`, `sala`, `quarto` (≤ 50 chars, no `/`).
- `{device}` — device name, e.g. `light`, `ventilador` (≤ 100 chars, no `/`).
- Both values come from the firmware's `config.h` (`ROOM`, `DEVICE_ID`) and must
  match what the backend stores — the topic itself is the device's address.

The backend subscribes once to the wildcard **`home/+/+/state`** (`+` matches
exactly one level), so **new devices need zero backend changes**: flash a new
ESP32 with a different `ROOM`/`DEVICE_ID` and it shows up on the dashboard at its
first confirmation.

---

## Topics in detail

### `home/{room}/{device}/cmd`

| | |
|---|---|
| Direction | Backend → ESP32 |
| Published by | Go backend (toggle handler) |
| Subscribed by | The one ESP32 whose config matches the topic (QoS 1) |
| Payload | Plain text: `on` or `off` (no JSON) |
| QoS | **1** (at-least-once) — a relay command must survive a flaky link |
| Retained | **No** — a command is an event, not state; a device booting later must not replay a stale command |

Example:

```bash
mosquitto_pub -h localhost -t "home/demo/light/cmd" -m "on"
```

The firmware ignores any payload that isn't exactly `on` or `off` — never guess
with hardware.

### `home/{room}/{device}/state`

| | |
|---|---|
| Direction | ESP32 → Backend |
| Published by | Firmware, after actually switching the GPIO (also right after every MQTT connect) |
| Subscribed by | Go backend via `home/+/+/state` (QoS 1) |
| Payload | JSON: `{"device":"light","state":"on"}` — `state` ∈ {`on`, `off`} |
| QoS | **0** on publish (PubSubClient only publishes at QoS 0; the QoS 1 subscription can't raise it — effective delivery is at-most-once) |
| Retained | **Yes** — the broker keeps the last confirmation, so a restarting backend receives the current state of every device immediately |

The backend takes `room`/`device` from the **topic** (authoritative — it's what
the broker routed) and only `state` from the payload; a payload `device` that
contradicts the topic is logged as a firmware misconfiguration.

> QoS 0 on state is a deliberate library trade-off (see ADR-007). If a single
> confirmation is lost, the next state change or firmware reconnect republishes
> it, and the retained flag repairs backend restarts.

---

## Message flow (full toggle)

```
1. POST /api/devices/1/toggle
2. backend  → pub  home/demo/light/cmd    "off"          (QoS 1)
3. esp32    ← sub  home/demo/light/cmd                    → digitalWrite(RELAY, LOW)
4. esp32    → pub  home/demo/light/state  {"device":"light","state":"off"}  (retained)
5. backend  ← sub  home/+/+/state                       → UPDATE db → WS broadcast
```

---

## Client identities

| Client | MQTT client id | Configured in |
|--------|----------------|---------------|
| Go backend | `smarthome-backend` | `MQTT_CLIENT_ID` env var |
| ESP32 | `esp32-{ROOM}-{DEVICE_ID}` (e.g. `esp32-demo-light`) | derived in `main.cpp` |

Client ids must be unique per broker — two clients sharing an id continuously
disconnect each other (the broker drops the older session).

---

## Simulating hardware (no ESP32 needed)

The state topic doesn't care who publishes. Fake a device from the CLI:

```bash
make sim-on    # = mosquitto_pub -h localhost -t "home/demo/light/state" -m '{"device":"light","state":"on"}'
make sim-off   # same, state off
```

Watch everything the broker routes (debugging):

```bash
mosquitto_sub -h localhost -t "home/#" -v
```

`#` matches any number of levels — subscribe to it while clicking the dashboard
and you'll see the cmd/state pairs flow in real time.
