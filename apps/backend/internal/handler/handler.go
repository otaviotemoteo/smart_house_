// Package handler defines the HTTP surface: REST endpoints, the WebSocket
// route, CORS, and request logging. It orchestrates the other layers through
// small interfaces and owns no state of its own.
package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/otaviotemoteo/smarthome/apps/backend/internal/database"
	"github.com/otaviotemoteo/smarthome/apps/backend/internal/model"
	"github.com/otaviotemoteo/smarthome/apps/backend/internal/websocket"
)

// Store is the slice of the data layer the handlers need. Declared here (at the
// consumer) so tests can substitute a fake without touching the database package.
type Store interface {
	GetAllDevices(ctx context.Context) ([]model.DeviceState, error)
	GetDeviceByID(ctx context.Context, id int) (model.DeviceState, error)
	Ping(ctx context.Context) error
}

// Publisher sends MQTT commands (implemented by mqtt.Client).
type Publisher interface {
	Publish(topic, payload string) error
}

// Handler carries the dependencies shared by every route.
type Handler struct {
	store     Store
	publisher Publisher
}

// NewRouter assembles the Gin engine with all middleware and routes.
func NewRouter(store Store, publisher Publisher, hub *websocket.Hub, corsOrigin string) *gin.Engine {
	h := &Handler{store: store, publisher: publisher}

	r := gin.New()
	r.Use(gin.Recovery(), slogLogger(), corsMiddleware(corsOrigin))

	api := r.Group("/api")
	{
		api.GET("/health", h.health)
		api.GET("/devices", h.listDevices)
		api.GET("/devices/:id", h.getDevice)
		api.POST("/devices/:id/toggle", h.toggleDevice)
	}

	// The hub speaks plain net/http; gin.WrapF adapts it into the router.
	r.GET("/ws", gin.WrapF(websocket.ServeWS(hub, corsOrigin)))

	return r
}

// slogLogger emits one structured log line per request — replaces gin's
// default printf-style logger to keep all output going through slog.
func slogLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}
}

// corsMiddleware allows the configured frontend origin and answers preflights.
// The browser blocks cross-origin reads unless these headers say otherwise;
// locking Allow-Origin to one value keeps other sites' JS out.
func corsMiddleware(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// health implements GET /api/health: 200 when the database answers a ping,
// 503 while it is down (per the error strategy in docs/ARCHITECTURE.md).
func (h *Handler) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := h.store.Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "database": "down"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// listDevices implements GET /api/devices.
func (h *Handler) listDevices(c *gin.Context) {
	devices, err := h.store.GetAllDevices(c.Request.Context())
	if err != nil {
		slog.Error("list devices failed", "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}
	c.JSON(http.StatusOK, devices)
}

// getDevice implements GET /api/devices/:id.
func (h *Handler) getDevice(c *gin.Context) {
	device, ok := h.deviceFromParam(c)
	if !ok {
		return // deviceFromParam already wrote the error response
	}
	c.JSON(http.StatusOK, device)
}

// toggleDevice implements POST /api/devices/:id/toggle.
//
// It publishes the inverted state as an MQTT command and answers 202 Accepted
// immediately — deliberately not waiting for the device: the confirmed state
// arrives asynchronously (device → state topic → MQTT listener → DB → WS hub),
// so the HTTP path stays fast even when the hardware is slow or offline.
func (h *Handler) toggleDevice(c *gin.Context) {
	device, ok := h.deviceFromParam(c)
	if !ok {
		return
	}

	command := device.Toggle()
	topic := fmt.Sprintf("home/%s/%s/cmd", device.Room, device.Device)
	if err := h.publisher.Publish(topic, command); err != nil {
		slog.Error("publish command failed", "topic", topic, "error", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "mqtt broker unavailable"})
		return
	}

	slog.Info("command published", "topic", topic, "command", command)
	c.JSON(http.StatusAccepted, gin.H{
		"id":      device.ID,
		"room":    device.Room,
		"device":  device.Device,
		"command": command,
	})
}

// deviceFromParam parses :id and loads the device, writing the appropriate
// error response (400/404/503) itself. The bool reports whether to continue.
func (h *Handler) deviceFromParam(c *gin.Context) (model.DeviceState, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id must be an integer"})
		return model.DeviceState{}, false
	}

	device, err := h.store.GetDeviceByID(c.Request.Context(), id)
	if errors.Is(err, database.ErrDeviceNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
		return model.DeviceState{}, false
	}
	if err != nil {
		slog.Error("get device failed", "id", id, "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return model.DeviceState{}, false
	}
	return device, true
}
