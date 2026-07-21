# 🏠 Smart Home

End-to-end home automation system: from the microcontroller to production deployment.

**ESP32 → MQTT → Go Backend → PostgreSQL → React Frontend → VPS (Oracle Cloud)**

---

## Overview

Personal demo project covering the entire stack of a real IoT system:
embedded firmware, MQTT communication, REST + WebSocket API in Go,
persistence in PostgreSQL, and a React dashboard — all hosted on a VPS
on Oracle Cloud Free Tier.

The user accesses the dashboard from the browser (or phone), clicks a toggle,
and a physical LED/relay connected to the ESP32 turns on or off in real time.

---

## Architecture

```
┌───────────┐       ┌──────────────┐       ┌──────────────┐
│  Frontend │◄─WS──►│   Backend    │◄─────►│  PostgreSQL   │
│  (React)  │─HTTP─►│   (Go/Gin)   │       │  (Docker)     │
└───────────┘       └──────┬───────┘       └──────────────┘
                           │
                      MQTT pub/sub
                           │
                    ┌──────┴───────┐
                    │  Mosquitto   │
                    │  (Broker)    │
                    └──────┬───────┘
                           │
                      MQTT pub/sub
                           │
                    ┌──────┴───────┐
                    │    ESP32     │
                    │  (Firmware)  │
                    │   + Relay    │
                    │   + LED      │
                    └──────────────┘
```

**Complete flow:**

1. User clicks the toggle on the frontend
2. Frontend makes a POST to the backend API
3. Backend publishes an MQTT message on the device's topic
4. Mosquitto routes the message to the ESP32
5. ESP32 triggers the relay (turns LED on/off)
6. ESP32 publishes the updated state back via MQTT
7. Backend receives the confirmation, saves it to PostgreSQL
8. Backend notifies the frontend via WebSocket
9. Dashboard updates in real time

---

## Tech Stack

| Layer | Technology | Rationale |
|--------|-----------|---------------|
| Firmware | Arduino/C++ | Mature ecosystem for ESP32, stable MQTT libraries |
| Broker | Mosquitto | Market standard for MQTT, lightweight, easy to configure |
| Backend | Go + Gin | Performance, single binary, great for concurrency (MQTT + WS + HTTP) |
| Database | PostgreSQL | Robust, free, works well on a low-resource VPS |
| Frontend | React + Vite | Fast to prototype, hot reload, optimized build |
| Infra | Oracle Cloud Free Tier | Permanently free VM (ARM 1 OCPU, 6GB RAM) |
| CI/CD | GitHub Actions | Integrated with the repo, free for public repos |
| Proxy | Nginx | Reverse proxy + serves static files + SSL termination |
| SSL | Let's Encrypt (Certbot) | Free, automatic HTTPS |

---

## Monorepo Structure

```
smarthome/
├── .github/
│   └── workflows/
│       ├── backend.yml          # Lint + build + test for Go
│       ├── frontend.yml         # Lint + build for React
│       └── firmware.yml         # Firmware lint (arduino-cli)
│
├── apps/
│   ├── backend/
│   │   ├── cmd/
│   │   │   └── server/
│   │   │       └── main.go      # Entrypoint
│   │   ├── internal/
│   │   │   ├── config/          # Env vars, configuration
│   │   │   ├── database/        # PostgreSQL connection + queries
│   │   │   ├── handler/         # HTTP handlers (Gin)
│   │   │   ├── mqtt/            # MQTT client + listener
│   │   │   ├── model/           # Structs (DeviceState, etc.)
│   │   │   └── websocket/       # Hub + WS broadcast
│   │   ├── go.mod
│   │   ├── go.sum
│   │   └── Makefile
│   │
│   ├── frontend/
│   │   ├── src/
│   │   │   ├── components/
│   │   │   │   ├── DeviceCard.tsx
│   │   │   │   ├── Dashboard.tsx
│   │   │   │   └── StatusIndicator.tsx
│   │   │   ├── hooks/
│   │   │   │   └── useWebSocket.ts
│   │   │   ├── services/
│   │   │   │   └── api.ts       # HTTP calls
│   │   │   ├── types/
│   │   │   │   └── device.ts
│   │   │   ├── App.tsx
│   │   │   └── main.tsx
│   │   ├── package.json
│   │   ├── tsconfig.json
│   │   ├── vite.config.ts
│   │   └── tailwind.config.js
│   │
│   └── firmware/
│       ├── src/
│       │   └── main.cpp         # ESP32 code
│       ├── include/
│       │   └── config.h         # Wi-Fi SSID, broker IP, topics
│       └── platformio.ini       # PlatformIO config (build, board, libs)
│
├── docs/
│   ├── architecture.md          # Technical decisions and ADRs
│   ├── api.md                   # Documented endpoints
│   ├── mqtt-topics.md           # MQTT topics and payloads
│   └── deployment.md            # VPS deployment guide
│
├── docker-compose.yml           # Local dev: Postgres + Mosquitto
├── .env.example                 # Environment variable template
├── Makefile                     # Monorepo root commands
├── .gitignore
└── README.md
```

---

## Prerequisites

**Software:**
- Go 1.22+
- Bun 1.1+ (frontend package manager + script runner)
- Docker + Docker Compose
- PlatformIO CLI (for firmware) or Arduino IDE
- mosquitto-clients (for manual testing)

**Hardware (for phase 4+):**
- ESP32 dev board
- 5V 1-channel relay module
- LED + 330Ω resistor
- Jumpers + breadboard

---

## Quick Start

### 1. Clone and configure

```bash
git clone https://github.com/your-username/smarthome.git
cd smarthome
cp .env.example .env
# Edit .env with your settings
```

### 2. Start local infrastructure

```bash
docker compose up -d
```

This starts:
- **PostgreSQL** on port 5432
- **Mosquitto** on port 1883 (MQTT) and 9001 (WebSocket)

### 3. Start the backend

```bash
cd apps/backend
go mod download
make run
# API running at http://localhost:8080
```

### 4. Start the frontend

```bash
cd apps/frontend
bun install
bun run dev
# Dashboard at http://localhost:5173
```

### 5. Test without hardware (simulation via MQTT)

```bash
# In another terminal — simulate the ESP32 publishing state
mosquitto_pub -h localhost -t "casa/demo/luz/state" -m '{"device":"luz","state":"on"}'

# Watch the dashboard update in real time
```

### 6. Flash the firmware (once the hardware arrives)

```bash
cd apps/firmware
# With PlatformIO:
pio run --target upload --upload-port /dev/ttyUSB0
pio device monitor
```

---

## Environment Variables

```env
# .env.example

# PostgreSQL
DB_HOST=localhost
DB_PORT=5432
DB_USER=smarthome
DB_PASSWORD=smarthome_dev
DB_NAME=smarthome

# MQTT
MQTT_BROKER=localhost
MQTT_PORT=1883
MQTT_CLIENT_ID=smarthome-backend

# Backend
API_PORT=8080
CORS_ORIGIN=http://localhost:5173

# Firmware (in config.h, not here)
# WIFI_SSID, WIFI_PASSWORD, MQTT_BROKER_IP
```

---

## Docker Compose (Local Dev)

```yaml
# docker-compose.yml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: smarthome
      POSTGRES_PASSWORD: smarthome_dev
      POSTGRES_DB: smarthome
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data

  mosquitto:
    image: eclipse-mosquitto:2
    ports:
      - "1883:1883"
      - "9001:9001"
    volumes:
      - ./mosquitto.conf:/mosquitto/config/mosquitto.conf

volumes:
  pgdata:
```

```conf
# mosquitto.conf
listener 1883
allow_anonymous true

listener 9001
protocol websockets
```

---

## Database Schema

```sql
CREATE TABLE device_states (
    id          SERIAL PRIMARY KEY,
    room        VARCHAR(50)  NOT NULL DEFAULT 'demo',
    device      VARCHAR(100) NOT NULL,
    state       VARCHAR(10)  NOT NULL CHECK (state IN ('on', 'off')),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_device_states_device ON device_states (device);
CREATE INDEX idx_device_states_updated ON device_states (updated_at DESC);
```

---

## MQTT Topics

| Topic | Direction | Payload | Description |
|--------|---------|---------|-----------|
| `casa/{room}/{device}/cmd` | Backend → ESP32 | `on` or `off` | Command to trigger the device |
| `casa/{room}/{device}/state` | ESP32 → Backend | `{"device":"luz","state":"on"}` | State confirmation |

**Example:**
- Backend publishes `on` to `casa/demo/luz/cmd`
- ESP32 receives it, triggers the relay, publishes `{"device":"luz","state":"on"}` to `casa/demo/luz/state`
- Backend receives the confirmation, saves it to the DB, notifies via WebSocket

---

## API Endpoints

| Method | Route | Description |
|--------|------|-----------|
| `GET` | `/api/devices` | List all devices and their current states |
| `GET` | `/api/devices/:id` | State of a specific device |
| `POST` | `/api/devices/:id/toggle` | Toggle state (on→off, off→on) |
| `GET` | `/api/health` | Health check |
| `GET` | `/ws` | WebSocket — receive real-time updates |

**Example response (GET /api/devices):**

```json
[
  {
    "id": 1,
    "room": "demo",
    "device": "luz",
    "state": "on",
    "updated_at": "2026-08-05T14:30:00Z"
  }
]
```

---

## GitHub Actions

Three separate workflows with path filters (only runs when the relevant folder changes):

### Backend (`backend.yml`)

Trigger: push/PR that changes `apps/backend/**`

```yaml
name: Backend CI

on:
  push:
    paths: ['apps/backend/**']
  pull_request:
    paths: ['apps/backend/**']

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: '1.22'

      - name: Download dependencies
        working-directory: apps/backend
        run: go mod download

      - name: Lint
        uses: golangci/golangci-lint-action@v6
        with:
          working-directory: apps/backend

      - name: Build
        working-directory: apps/backend
        run: go build -o bin/server ./cmd/server

      - name: Test
        working-directory: apps/backend
        run: go test ./... -v -cover
```

### Frontend (`frontend.yml`)

Trigger: push/PR that changes `apps/frontend/**`

```yaml
name: Frontend CI

on:
  push:
    paths: ['apps/frontend/**']
  pull_request:
    paths: ['apps/frontend/**']

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-node@v4
        with:
          node-version: '20'

      - name: Install dependencies
        working-directory: apps/frontend
        run: npm ci

      - name: Lint
        working-directory: apps/frontend
        run: npm run lint

      - name: Type check
        working-directory: apps/frontend
        run: npx tsc --noEmit

      - name: Build
        working-directory: apps/frontend
        run: npm run build
```

### Firmware (`firmware.yml`)

Trigger: push/PR that changes `apps/firmware/**`

```yaml
name: Firmware CI

on:
  push:
    paths: ['apps/firmware/**']
  pull_request:
    paths: ['apps/firmware/**']

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/cache@v4
        with:
          path: ~/.platformio
          key: pio-${{ hashFiles('apps/firmware/platformio.ini') }}

      - name: Install PlatformIO
        run: pip install platformio

      - name: Build firmware
        working-directory: apps/firmware
        run: pio run
```

---

## Makefile (Monorepo Root)

```makefile
.PHONY: dev infra stop backend frontend firmware test lint clean

# Start local infra (Postgres + Mosquitto)
infra:
	docker compose up -d

# Stop infra
stop:
	docker compose down

# Run backend
backend:
	cd apps/backend && go run ./cmd/server

# Run frontend
frontend:
	cd apps/frontend && npm run dev

# Flash firmware to the ESP32
firmware:
	cd apps/firmware && pio run --target upload

# Serial monitor for the ESP32
monitor:
	cd apps/firmware && pio device monitor

# Run everything (infra + backend + frontend) — needs tmux or 3 open terminals
dev: infra
	@echo "Infra running. Open 2 terminals and run:"
	@echo "  make backend"
	@echo "  make frontend"

# Simulate the ESP32 via MQTT (toggle light)
sim-on:
	mosquitto_pub -h localhost -t "casa/demo/luz/state" -m '{"device":"luz","state":"on"}'

sim-off:
	mosquitto_pub -h localhost -t "casa/demo/luz/state" -m '{"device":"luz","state":"off"}'

# Tests
test:
	cd apps/backend && go test ./... -v -cover

# Lint
lint:
	cd apps/backend && golangci-lint run
	cd apps/frontend && npm run lint

# Clean builds
clean:
	rm -rf apps/backend/bin
	rm -rf apps/frontend/dist
	cd apps/firmware && pio run --target clean
```

---

## Deployment (Summary)

Full guide in `docs/deployment.md`. Summary:

1. **VPS:** Oracle Cloud Free Tier — Ubuntu 22.04, 1 OCPU ARM, 6GB RAM
2. **Security List:** Ports 22, 80, 443, 1883, 8080
3. **Setup:** Go + Node + Docker + Nginx + Mosquitto + Certbot
4. **Backend:** Build locally → `scp` the binary → systemd service
5. **Frontend:** `npm run build` → copy `/dist` → Nginx serves the static files
6. **Nginx:** Reverse proxy (`/` → frontend, `/api` → Go :8080, `/ws` → WebSocket)
7. **SSL:** Certbot + Let's Encrypt → automatic HTTPS
8. **Firmware:** Change the broker to the VPS domain, reflash

---

## Roadmap

- [x] Documentation and technical decisions
- [ ] Monorepo + CI setup (GitHub Actions)
- [ ] Local Docker Compose (Postgres + Mosquitto)
- [ ] Go backend (MQTT listener + REST API + WebSocket)
- [ ] React frontend (Dashboard + toggles + real-time)
- [ ] Hardware assembly (ESP32 + relay + LED)
- [ ] Firmware (Wi-Fi + MQTT + GPIO)
- [ ] Local end-to-end test
- [ ] Deploy to VPS (Oracle Cloud)
- [ ] Domain + SSL
- [ ] Production test (toggle from phone over 4G)
