.PHONY: dev infra stop backend frontend firmware monitor sim-on sim-off test lint clean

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
	cd apps/frontend && bun run dev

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
	mosquitto_pub -h localhost -t "home/demo/light/state" -m '{"device":"light","state":"on"}'

sim-off:
	mosquitto_pub -h localhost -t "home/demo/light/state" -m '{"device":"light","state":"off"}'

# Tests
test:
	cd apps/backend && go test ./... -v -cover

# Lint
lint:
	cd apps/backend && golangci-lint run
	cd apps/frontend && bun run lint

# Clean builds
clean:
	rm -rf apps/backend/bin
	rm -rf apps/frontend/dist
	cd apps/firmware && pio run --target clean
