// Command server is the Smart Home backend: one binary that serves the REST
// API, maintains WebSocket connections, and listens to MQTT — wired together
// here in dependency order: config → database → WS hub → MQTT → HTTP.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/otaviotemoteo/smarthome/apps/backend/internal/config"
	"github.com/otaviotemoteo/smarthome/apps/backend/internal/database"
	"github.com/otaviotemoteo/smarthome/apps/backend/internal/handler"
	"github.com/otaviotemoteo/smarthome/apps/backend/internal/mqtt"
	ws "github.com/otaviotemoteo/smarthome/apps/backend/internal/websocket"
)

// shutdownTimeout is how long in-flight HTTP requests get to finish once a
// termination signal arrives.
const shutdownTimeout = 10 * time.Second

func main() {
	// All real work lives in run() so its deferred cleanups execute before the
	// process exits — calling os.Exit here directly would skip them.
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// Structured text logs on stdout; systemd/journald captures them in prod.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// ctx is cancelled on SIGINT/SIGTERM; every long-lived component watches it,
	// which is what makes Ctrl+C (dev) and systemctl stop (prod) graceful.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// --- database: pool with startup retry, schema on first boot ---
	pool, err := database.Connect(ctx, cfg.DatabaseDSN())
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.EnsureSchema(ctx, pool); err != nil {
		return err
	}
	store := database.NewStore(pool)

	// --- websocket hub: single goroutine owning all dashboard connections ---
	hub := ws.NewHub()
	go hub.Run(ctx)

	// --- mqtt: subscribes to state confirmations, feeds store + hub ---
	mq := mqtt.New(cfg.MQTTBrokerURL(), cfg.MQTTClientID, store, hub)
	if err := mq.Connect(); err != nil {
		return err
	}
	defer mq.Disconnect()

	// --- http: gin router behind a net/http server we can shut down ---
	gin.SetMode(gin.ReleaseMode) // slog middleware replaces gin's debug output
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.APIPort),
		Handler: handler.NewRouter(store, mq, hub, cfg.CORSOrigin),
		// Bound header reads so idle half-open connections can't pile up.
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Serve in a goroutine so this function can block on the signal context.
	serveErr := make(chan error, 1)
	go func() {
		slog.Info("http server listening", "port", cfg.APIPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		// Listen failed (e.g. port in use) — nothing to shut down gracefully.
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	// Stop accepting connections and give in-flight requests a bounded drain;
	// MQTT disconnect and pool close then run via the defers above.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}

	slog.Info("shutdown complete")
	return nil
}
