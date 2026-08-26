# Setup

Everything needed to run the system locally, with or without hardware.
Production setup lives in [`DEPLOYMENT.md`](DEPLOYMENT.md).

---

## Platforms

Verified on **Linux** and on **macOS** (Apple Silicon). Every container image
used here publishes an arm64 variant, so `docker compose up` works on both.

**Windows needs WSL.** The root `Makefile` and the `mosquitto_pub` simulation
commands assume a POSIX shell. The Go backend and the frontend build natively on
Windows; the convenience wrappers around them do not.

## Prerequisites

**Software**

- Go 1.22+
- Bun 1.1+ (frontend package manager and script runner)
- Docker and Docker Compose
- PlatformIO CLI, or the Arduino IDE, only if you are flashing firmware
- `mosquitto-clients`, for publishing test messages by hand

**Hardware**, only for the physical half:

- ESP32 dev board
- 5V single-channel relay module
- LED and a 330Ω resistor
- Jumpers and a breadboard

---

## Quick start

### 1. Clone and configure

```bash
git clone https://github.com/otaviotemoteo/smart_house_.git
cd smart_house_
cp .env.example .env
```

The defaults in `.env.example` match `docker-compose.yml`, so local development
works without editing anything.

### 2. Start the local infrastructure

```bash
docker compose up -d
```

This brings up PostgreSQL on 5432 and Mosquitto on 1883 (MQTT) and 9001 (MQTT
over WebSocket).

### 3. Start the backend

```bash
cd apps/backend
go mod download
make run
```

The API listens on `http://localhost:8080`. On first boot the server applies
`internal/database/schema.sql` itself, only if the `device_states` table does
not exist yet, so there is no separate migration step.

### 4. Start the frontend

```bash
cd apps/frontend
bun install
bun run dev
```

The dashboard is at `http://localhost:5173`.

### 5. Run it without hardware

Mosquitto does not care whether the publisher is an ESP32 or your laptop, so the
whole system can be exercised end to end with one command:

```bash
mosquitto_pub -h localhost -t "home/demo/light/state" -m '{"device":"light","state":"on"}'
```

The backend stores the state, broadcasts it over the WebSocket, and the card in
the dashboard flips without a reload. `make sim-on` and `make sim-off` are the
same thing with less typing. Full details in [`MQTT_TOPICS.md`](MQTT_TOPICS.md).

### 6. Flash the firmware

```bash
cd apps/firmware
cp include/config.h.example include/config.h   # Wi-Fi, broker, pins, identity
pio run --target upload --upload-port /dev/ttyUSB0
pio device monitor
```

---

## Environment variables

Read by the backend at startup. Every one has a default matching
`docker-compose.yml`, so an unset environment is a working development
environment.

| Variable | Default | What it is |
|---|---|---|
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `smarthome` | PostgreSQL user |
| `DB_PASSWORD` | `smarthome_dev` | PostgreSQL password |
| `DB_NAME` | `smarthome` | Database name |
| `MQTT_BROKER` | `localhost` | Mosquitto host |
| `MQTT_PORT` | `1883` | Mosquitto port |
| `MQTT_CLIENT_ID` | `smarthome-backend` | Broker client id, must be unique per connection |
| `API_PORT` | `8080` | Port the HTTP and WebSocket server binds to |
| `CORS_ORIGIN` | `http://localhost:5173` | The single origin allowed to call the API and open the WebSocket |

`TAILSCALE_IP` and `MQTT_BIND_INTERFACE` also appear in `.env.example`. The
backend does not read either one: they are there so the access-control setup in
[`DEPLOYMENT.md`](DEPLOYMENT.md) §4 has somewhere to record its values.

Firmware settings are not environment variables. They live in
`apps/firmware/include/config.h`, copied from `config.h.example` and never
committed.

---

## Makefile targets

From the repository root:

| Target | What it does |
|---|---|
| `make infra` | `docker compose up -d`: Postgres and Mosquitto |
| `make stop` | `docker compose down` |
| `make backend` | Runs the Go server |
| `make frontend` | Runs the Vite dev server |
| `make dev` | Starts the infrastructure, then tells you the two commands to run |
| `make firmware` | Builds and uploads the firmware to a connected ESP32 |
| `make monitor` | Opens the ESP32 serial monitor |
| `make sim-on` / `make sim-off` | Publishes a state message as if the hardware had |
| `make test` | `go test ./... -v -cover` |
| `make lint` | golangci-lint on the backend, eslint on the frontend |
| `make clean` | Removes the backend binary, the frontend build and the PlatformIO objects |

---

## Continuous integration

Three workflows in `.github/workflows/`, each with a path filter, so a firmware
commit does not run the frontend build and vice versa.

| Workflow | Triggers on | Runs |
|---|---|---|
| `backend.yml` | `apps/backend/**` | `go mod download`, golangci-lint, `go build`, `go test -cover` |
| `frontend.yml` | `apps/frontend/**` | `bun install`, eslint, `tsc --noEmit`, `bun run build` |
| `firmware.yml` | `apps/firmware/**` | PlatformIO install (cached), `pio run` |

---

## Troubleshooting

**The dashboard says Offline.** That is the WebSocket, not the API. The hook
reconnects with a backoff of 1s, 2s, 4s, 8s, capped at 10s, so a backend that
just restarted takes a few seconds to show Online again. If it never does, check
that `CORS_ORIGIN` matches the origin you are loading the page from: the
WebSocket upgrade checks it too.

**A card is stuck on "waiting for device".** That state is honest, not broken.
The API answered 202 and published the command, and the card is waiting for the
hardware to confirm on the state topic. Either the ESP32 is not connected to the
broker, or nothing is publishing that topic. `mosquitto_sub -h localhost -t
'home/#' -v` shows whether the command went out and whether anything answered.

**The backend exits at startup.** Connection to Postgres is retried on a loop
during boot, so this usually means the credentials are wrong rather than that
the database is slow. Compare `.env` against the `POSTGRES_*` values in
`docker-compose.yml`.

**The ESP32 connects to Wi-Fi but not to the broker.** The status LED blinks
while disconnected and reconnect attempts are paced at one every five seconds,
so the serial monitor will show the loop rather than a crash. Check that
`MQTT_CLIENT_ID` in `config.h` is not the same as one used by another device:
brokers close the older connection when an id is reused, and two devices sharing
one id will kick each other off forever.
