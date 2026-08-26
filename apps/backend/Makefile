.PHONY: run build test lint

# Run the server. Env vars come from the shell; with none set, the defaults in
# internal/config match docker-compose.yml, so local dev needs no .env.
run:
	go run ./cmd/server

# Build the production binary (deployed via scp + systemd, see docs/DEPLOYMENT.md)
build:
	go build -o bin/server ./cmd/server

# Tests with coverage
test:
	go test ./... -v -cover

# Lint (install: https://golangci-lint.run/welcome/install/)
lint:
	golangci-lint run
