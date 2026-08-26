# Architecture and Technical Decisions

Smart Home — Architecture documentation, ADRs, and rationale.

---

## 1. Design Principles

This project was built with four principles in mind:

**Learning over convenience.** Every technical choice prioritizes learning something new and relevant to the job market. Go instead of Node (which I already know well), a VPS instead of Vercel (to learn real infra), MQTT instead of HTTP polling (the standard IoT protocol).

**Operational simplicity.** The entire system runs on a single VPS with Docker. No Kubernetes, no distributed microservices, no complex orchestration. One Go binary, one Postgres container, one Mosquitto, one Nginx. If the VM restarts, everything comes back up via systemd.

**Real end-to-end.** This isn't a tutorial that stops at "works on localhost." The project goes from physical hardware to HTTPS in production, controllable from a phone over 4G. Each layer is functional and testable in isolation.

**Documentation as a product.** Documentation isn't an afterthought. It's part of the deliverable and the portfolio. If someone clones the repo, they should be able to run everything just by following the README.

---

## 2. System Overview

### 2.1. Layers

```
┌─────────────────────────────────────────────────┐
│                  PRESENTATION                    │
│         React + Vite + Tailwind + WS             │
├─────────────────────────────────────────────────┤
│                    GATEWAY                       │
│              Nginx (reverse proxy)               │
│         / → frontend  /api → Go  /ws → Go        │
├─────────────────────────────────────────────────┤
│                  APPLICATION                     │
│              Go + Gin + gorilla/ws               │
│     HTTP handlers + MQTT listener + WS hub       │
├──────────────────────┬──────────────────────────┤
│    PERSISTENCE       │      MESSAGING           │
│    PostgreSQL        │     Mosquitto (MQTT)     │
├──────────────────────┴──────────────────────────┤
│                   HARDWARE                       │
│          ESP32 + Relay + LED/Load               │
└─────────────────────────────────────────────────┘
```

### 2.2. Detailed Data Flow

**Command (user → device):**

```
Browser → POST /api/devices/:id/toggle
       → Handler validates the request
       → Handler publishes MQTT to home/{room}/{device}/cmd
       → Mosquitto routes to the ESP32
       → ESP32 triggers GPIO → relay on/off
       → ESP32 publishes state to home/{room}/{device}/state
       → Backend MQTT listener receives confirmation
       → Saves new state to PostgreSQL
       → Broadcasts via WebSocket to all clients
       → Dashboard updates in real time
```

**Query (user reads state):**

```
Browser → GET /api/devices
       → Handler queries PostgreSQL (latest state of each device)
       → Returns JSON with current states
```

**Real-time (push to the browser):**

```
Browser opens a WebSocket connection at /ws
       → Backend keeps the connection in the WS Hub
       → Any state change → Hub broadcasts to everyone
       → Frontend receives the WS message → updates UI without a reload
```

### 2.3. Sequence Diagram (Full Toggle)

```
User         Frontend     Backend      Mosquitto     ESP32       PostgreSQL
  │             │            │             │            │             │
  │──click──►   │            │             │            │             │
  │             │──POST──►   │             │            │             │
  │             │            │──pub cmd──► │            │             │
  │             │            │             │──cmd──►    │             │
  │             │            │             │            │──GPIO──►    │
  │             │            │             │            │  (relay)    │
  │             │            │             │◄──state──  │             │
  │             │            │◄──state──   │            │             │
  │             │            │──────────────────────────────INSERT──► │
  │             │◄──WS───── │             │            │             │
  │◄──update──  │            │             │            │             │
```

---

## 3. Architecture Decision Records (ADRs)

### ADR-001: Go for the Backend

**Context:** I need a backend that (1) listens to MQTT continuously, (2) serves a REST API, (3) maintains WebSocket connections, and (4) produces a single binary for easy VPS deployment.

**Decision:** Go with Gin (HTTP), paho.mqtt (MQTT client), and gorilla/websocket (WS).

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| Node.js + Express | Already know it, huge ecosystem | Don't learn anything new, single-threaded |
| Python + FastAPI | Good DX, async | More complex deployment (venv, deps), lower performance |
| Rust + Actix | Maximum performance | Learning curve too steep for the project's scope |
| **Go + Gin** | **Single binary, native concurrency (goroutines), excellent performance, relevant in the market** | **Smaller ecosystem than Node** |

**Rationale:**

- **Native concurrency:** goroutines handle the MQTT listener, WS hub, and HTTP handlers simultaneously without callback hell.
- **Single binary:** `go build` produces one executable. Deployment is `scp` + `systemctl restart`. No node_modules, no runtime.
- **Learning:** Go is the standard language for infrastructure, CLI tools, and high-performance systems. Relevant for career growth.
- **Simplicity:** Go's stdlib already covers HTTP, JSON, and concurrency. Few external dependencies.

**Consequences:** I need to learn Go from scratch (syntax, error handling, packages). Estimated extra ramp-up of 1-2 days.

---

### ADR-002: MQTT as the Communication Protocol

**Context:** I need bidirectional communication between the backend and the ESP32. The ESP32 has limited resources (RAM, CPU) and may be on an unstable network (home Wi-Fi).

**Decision:** MQTT v3.1.1 with Mosquitto as the broker.

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| HTTP polling | Simple, no broker needed | High latency, wastes bandwidth, not real-time |
| Direct WebSocket | Real-time, no broker | ESP32 as a WS server is fragile, no message queuing |
| CoAP | Lightweight, built for IoT | Little library support, UDP can be problematic |
| **MQTT** | **IoT standard, lightweight, pub/sub, QoS, retained messages, automatic reconnect** | **Requires a separate broker** |

**Rationale:**

- **Industry standard:** MQTT is the dominant IoT protocol. Learning MQTT has direct market value.
- **Decoupled pub/sub:** Backend and ESP32 don't need to know about each other. The broker routes messages. This makes it easy to add new devices without changing the backend.
- **QoS levels:** QoS 1 guarantees at-least-once delivery, important for hardware commands.
- **Retained messages:** The last state stays on the broker. If the backend restarts, it automatically receives the current state.
- **Lightweight:** Minimal packet overhead (~2 bytes of header). Perfect for a low-RAM ESP32.
- **Reconnect:** MQTT libraries for the ESP32 reconnect automatically after a Wi-Fi drop.

**Defined topics:**

```
home/{room}/{device}/cmd     → Backend publishes, ESP32 listens
home/{room}/{device}/state   → ESP32 publishes, Backend listens
```

**Consequences:** Need to run a broker (Mosquitto) in the infra. Added to docker-compose for dev and installed directly on the VPS for production.

---

### ADR-003: Monorepo instead of Polyrepo

**Context:** The project has 3 distinct components (backend, frontend, firmware). I need to decide between separate repositories or a monorepo.

**Decision:** Monorepo with path filters in GitHub Actions.

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| 3 separate repos | Full isolation, independent CI | Management overhead, cross-repo PRs, scattered docs |
| **Monorepo** | **Single source of truth, atomic PRs, centralized docs, CI with path filters** | **CI needs path filters, larger repo** |

**Rationale:**

- **One-person personal project:** The overhead of managing 3 repos isn't justified.
- **Atomic PRs:** If a backend change requires a frontend change (e.g., a new API field), it's 1 PR, not 2.
- **Centralized documentation:** README, ARCHITECTURE.md, docker-compose — all in one place.
- **Smart CI:** GitHub Actions with a `paths:` filter ensures that changing the frontend doesn't run the backend's CI.
- **Onboarding:** Anyone clones 1 repo and has everything. `docker compose up` + `make dev` and it's running.

**Structure:**

```
apps/
├── backend/       # Go — independent, has its own go.mod
├── frontend/      # React — independent, has its own package.json
└── firmware/      # Arduino/C++ — independent, has its own platformio.ini
```

Each app is self-contained. The monorepo is organizational, not a technical coupling.

---

### ADR-004: PostgreSQL for Persistence

**Context:** I need to save device state so the dashboard shows the correct state even after the backend restarts.

**Decision:** PostgreSQL 16 via Docker (dev) and Docker on the VPS (prod).

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| SQLite | Zero setup, single file | Limited concurrency, poor for simultaneous WebSocket + MQTT |
| Redis | In-memory, ultra fast | Volatile by default, overkill for simple state |
| Neon (cloud) | Serverless, already familiar | Network latency for every write, external dependency |
| **PostgreSQL** | **Robust, free, works well on the VPS, DBA learning opportunity** | **Needs Docker or installation** |

**Rationale:**

- **Everything on the VPS:** No dependency on an external service. Postgres runs on the same server as the backend.
- **Robustness:** Postgres handles frequent writes well (each state change = one INSERT).
- **Learning:** Operating Postgres on a VPS (backups, monitoring, tuning) is a relevant infra skill.
- **Simple schema:** One table (`device_states`) with 5 columns. No ORM needed, plain pgx does the job.

**Consequences:** Need to set up and maintain Postgres on the VPS (Docker simplifies this). Backups are my responsibility.

---

### ADR-005: React + Vite for the Frontend (not Next.js)

**Context:** I need an SPA dashboard with real-time updates via WebSocket.

**Decision:** React with Vite (pure SPA, no SSR).

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| Next.js | Already familiar, SSR, App Router | Overkill for an SPA, SSR makes no sense for a real-time dashboard |
| Svelte | Reactive, lightweight, performant | Don't know it, learning curve |
| Vue | Good DX, mature ecosystem | Don't know it |
| **React + Vite** | **Know React, Vite is fast, pure SPA, build produces static files Nginx can serve** | **No SSR (don't need it)** |

**Rationale:**

- **SPA is the right model:** An IoT dashboard is a client-side application. No SEO, no indexable content. SSR adds complexity with no benefit.
- **Vite > CRA:** Instant builds, fast HMR, minimal config.
- **Simple deployment:** `npm run build` produces `/dist` with static HTML/JS/CSS. Nginx serves it. No Node server in production.
- **Native WebSocket:** React + `useEffect` + the browser's native WebSocket API. No extra library needed.

**Consequences:** No SSR. No API routes in the frontend. All communication with the backend via fetch + WebSocket.

---

### ADR-006: Oracle Cloud Free Tier for Hosting

**Context:** I need a free VPS to run the system in production (Postgres, Mosquitto, Go backend, Nginx).

**Decision:** Oracle Cloud Always Free Tier — ARM VM (1 OCPU, 6GB RAM, Ubuntu 22.04).

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| AWS Free Tier | More popular, 12 months free | Only 12 months, then billed. t2.micro has 1GB RAM |
| GCP Free Tier | Permanent e2-micro | 0.25 vCPU, 1GB RAM — very tight |
| Hetzner | Cheap (~€4/month), good hardware | Not free |
| **Oracle Cloud** | **Permanently free, 6GB RAM, performant ARM** | **Poor UI, confusing docs, availability varies by region** |

**Rationale:**

- **6GB of permanently free RAM:** Enough for Postgres + Mosquitto + Go + Nginx running simultaneously.
- **ARM (Ampere A1):** Modern architecture, Go compiles natively for ARM.
- **No expiration:** AWS and GCP start billing after 12 months. Oracle is free forever.
- **Fixed public IP:** Included, at no extra cost.
- **Real VPS learning:** Manually configuring security, firewall, systemd, Nginx, SSL.

**Consequences:** Oracle's UI is confusing. Creating the VM may require trying different regions (availability varies). Documenting each step in `docs/DEPLOYMENT.md` so it can be reproduced if needed.

---

### ADR-007: Arduino/C++ for Firmware (not MicroPython)

**Context:** I need to program the ESP32 to connect to Wi-Fi, listen to MQTT, and trigger a relay.

**Decision:** Arduino framework with C++, managed by PlatformIO.

**Alternatives considered:**

| Option | Pros | Cons |
|-------|------|---------|
| MicroPython | Easy syntax, interactive REPL | Uses more RAM, slow boot, less stable library support |
| ESP-IDF (pure C) | Full control, maximum performance | Too low-level, complex API for this scope |
| **Arduino/C++** | **Mature ecosystem, stable PubSubClient, thousands of examples, PlatformIO manages everything** | **C++ syntax, no REPL** |

**Rationale:**

- **PubSubClient:** The most stable and well-tested MQTT library for the ESP32. Works consistently.
- **WiFi.h:** Official Arduino library for Wi-Fi on the ESP32. Robust reconnect.
- **PlatformIO:** Manages board, libs, build, and upload with one command (`pio run --target upload`). Integrates with CI.
- **Community:** Arduino for ESP32 has the largest base of examples and solutions for common problems.

**Consequences:** C++ code is more verbose than Python. But for simple firmware (connect → subscribe → GPIO), the difference is minimal (~60 lines of code).

---

## 4. Security

### 4.1. Local Development

- Mosquitto runs with `allow_anonymous true` (fine for dev).
- PostgreSQL with a hardcoded password in docker-compose (fine for dev).
- CORS restricted to `localhost:5173`.

### 4.2. Production

- **MQTT:** Configure authentication in Mosquitto (username/password in the `password_file`). ESP32 connects with credentials.
- **PostgreSQL:** Strong password, bound only to `localhost` (no port exposed externally).
- **API:** Rate limiting in Nginx. CORS restricted to the domain.
- **HTTPS:** Let's Encrypt certificate via Certbot. Automatic renewal.
- **SSH:** Public key, disable password login, non-standard port.
- **Firewall:** Oracle's Security List + `ufw` on Ubuntu. Only ports 22, 80, 443, 1883.

### 4.3. Firmware

- Wi-Fi and MQTT credentials in `config.h` (not committed, in `.gitignore`).
- `config.h.example` in the repo with placeholders.

---

## 5. Error Strategy

### Backend

```
MQTT connection failure   → Retry with exponential backoff (1s, 2s, 4s, 8s, max 30s)
DB connection failure     → Log + retry. API returns 503 while the DB is down.
DB write failure          → Log the error + continue (don't block the MQTT flow)
WebSocket disconnected    → Client reconnects automatically (logic in the frontend)
```

### Firmware

```
Wi-Fi failure             → Automatic reconnect (loop with a 5s delay)
MQTT failure               → Automatic reconnect (PubSubClient.reconnect)
Broker unreachable         → Status LED blinks to indicate disconnection
```

### Frontend

```
API unavailable           → Show "Server offline" banner + retry
WebSocket drops           → Reconnect with backoff (1s, 2s, 4s, max 10s)
Toggle fails               → Revert visual state + error toast
```

---

## 6. Scalability (Future)

The current project is a 1-device demo. But the architecture supports expansion:

**Add a new device:** Create a new MQTT topic (`home/quarto/ventilador/cmd`), add a card in the frontend, no backend change needed (the listener is generic per topic).

**Multiple rooms:** The database schema already has a `room` column. The frontend can group cards by room.

**User authentication:** Add JWT to the backend. Protect endpoints. Login on the frontend.

**History and charts:** The `device_states` table already stores `updated_at`. History queries + charts on the frontend (Recharts).

**Multiple ESPs:** Each ESP32 listens on its own topic. The broker routes accordingly. No architecture change needed.

None of this is in scope for the MVP. But the architecture doesn't prevent it.

---

## 7. References

- [Eclipse Mosquitto — MQTT Broker](https://mosquitto.org/)
- [Gin Web Framework (Go)](https://github.com/gin-gonic/gin)
- [Eclipse Paho MQTT Go Client](https://github.com/eclipse/paho.mqtt.golang)
- [pgx — PostgreSQL Driver for Go](https://github.com/jackc/pgx)
- [Gorilla WebSocket](https://github.com/gorilla/websocket)
- [PlatformIO — Embedded Development](https://platformio.org/)
- [Arduino PubSubClient](https://github.com/knolleary/pubsubclient)
- [Oracle Cloud Free Tier](https://www.oracle.com/cloud/free/)
- [Vite](https://vitejs.dev/)
