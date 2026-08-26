# API Reference

Base URL (local dev): `http://localhost:8080`
Base URL (production): `https://your-domain.com` (Nginx proxies `/api` and `/ws` to the Go backend — see [DEPLOYMENT.md](DEPLOYMENT.md)).

All responses are JSON (`Content-Type: application/json`). CORS is restricted to the
origin configured in `CORS_ORIGIN` (default `http://localhost:5173`).

---

## GET /api/health

Liveness + database reachability. Use it for uptime monitors and the deploy smoke test.

```bash
curl http://localhost:8080/api/health
```

**200 OK** — server up, database answering:

```json
{ "status": "ok" }
```

**503 Service Unavailable** — server up, database down (the backend keeps serving
while Postgres recovers; see the error strategy in [ARCHITECTURE.md](ARCHITECTURE.md)):

```json
{ "status": "degraded", "database": "down" }
```

---

## GET /api/devices

Every device with its current confirmed state, ordered by room then device.
A device appears here after its **first state confirmation** arrives via MQTT
(from the ESP32, or from `make sim-on` during development).

```bash
curl http://localhost:8080/api/devices
```

**200 OK:**

```json
[
  {
    "id": 1,
    "room": "demo",
    "device": "light",
    "state": "on",
    "updated_at": "2026-08-05T14:30:00Z"
  }
]
```

Returns `[]` (never `null`) when no device has reported yet.

---

## GET /api/devices/:id

One device by its numeric id.

```bash
curl http://localhost:8080/api/devices/1
```

**200 OK:**

```json
{
  "id": 1,
  "room": "demo",
  "device": "light",
  "state": "on",
  "updated_at": "2026-08-05T14:30:00Z"
}
```

**400 Bad Request** — non-numeric id:

```json
{ "error": "id must be an integer" }
```

**404 Not Found:**

```json
{ "error": "device not found" }
```

---

## POST /api/devices/:id/toggle

Publishes the **inverted** state of the device as an MQTT command on
`home/{room}/{device}/cmd` and returns immediately.

```bash
curl -X POST http://localhost:8080/api/devices/1/toggle
```

**202 Accepted** — the command was published; the device has *not* confirmed yet:

```json
{
  "id": 1,
  "room": "demo",
  "device": "light",
  "command": "off"
}
```

> **Why 202 and not 200?** The flow is fire-and-forget: the stored state only
> changes when the device confirms on the state topic, and that confirmation is
> pushed to clients over the WebSocket. `command` is what was *sent*, not the
> current state. If the device is offline, the state simply never changes.

**400 / 404** — same as `GET /api/devices/:id`.

**502 Bad Gateway** — MQTT broker unreachable:

```json
{ "error": "mqtt broker unavailable" }
```

---

## GET /ws

WebSocket endpoint (`ws://localhost:8080/ws`, `wss://your-domain.com/ws` in
production). No subprotocol, no authentication (demo scope). Browser `Origin`
headers are checked against `CORS_ORIGIN`.

The server never expects client messages. It pushes one JSON message per
confirmed state change — the exact `DeviceState` shape returned by the REST API:

```json
{
  "id": 1,
  "room": "demo",
  "device": "light",
  "state": "off",
  "updated_at": "2026-08-05T14:31:07Z"
}
```

Quick test with [wscat](https://github.com/websockets/wscat) (`npm i -g wscat`):

```bash
wscat -c ws://localhost:8080/ws
# in another terminal:
make sim-on   # → the wscat session prints the DeviceState JSON
```

The server pings every ~54s and drops clients that stop answering (60s read
deadline). The frontend reconnects automatically with exponential backoff
(1s → 2s → 4s → 8s → capped at 10s).

---

## Typical client flow

1. `GET /api/devices` → render the full snapshot.
2. Open `/ws` → merge every pushed `DeviceState` into the snapshot by `id`.
3. On user toggle → `POST /api/devices/:id/toggle` → optimistic UI → the real
   state arrives via the WebSocket when the hardware confirms.
