// Package mqtt bridges the broker and the rest of the backend: it listens for
// device state confirmations on home/+/+/state and publishes commands to
// home/{room}/{device}/cmd. It talks to the other layers only through small
// interfaces, so it depends on neither the database nor the websocket package.
package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/otaviotemoteo/smarthome/apps/backend/internal/model"
)

const (
	// stateTopicFilter matches every device's confirmation topic; the two `+`
	// wildcards are room and device, extracted per message in the handler.
	stateTopicFilter = "home/+/+/state"

	// QoS 1 (at-least-once): relay commands and state confirmations must not be
	// silently dropped on a flaky home network.
	qosAtLeastOnce = 1

	// opTimeout bounds a single publish/subscribe/DB write so a dead broker or
	// database never blocks a goroutine forever.
	opTimeout = 5 * time.Second

	// disconnectQuiesceMs is how long Disconnect waits for in-flight messages
	// to flush before closing the connection.
	disconnectQuiesceMs = 250
)

// StateStore persists confirmed device states (implemented by database.Store).
type StateStore interface {
	UpsertDeviceState(ctx context.Context, room, device, state string) (model.DeviceState, error)
}

// Broadcaster fans updates out to connected dashboards (implemented by websocket.Hub).
type Broadcaster interface {
	Broadcast(message []byte)
}

// statePayload is the JSON the firmware publishes on the state topic.
type statePayload struct {
	Device string `json:"device"`
	State  string `json:"state"`
}

// Client wraps the paho MQTT client with the project's subscribe/publish logic.
type Client struct {
	paho  paho.Client
	store StateStore
	hub   Broadcaster
}

// New builds a client wired to the given store and hub.
//
// Reconnection strategy (per docs/ARCHITECTURE.md): paho's AutoReconnect retries
// with exponential backoff — starting at 1s, doubling up to MaxReconnectInterval
// — and ConnectRetry applies the same persistence to the initial connect, so the
// backend survives booting before the broker is up.
func New(brokerURL, clientID string, store StateStore, hub Broadcaster) *Client {
	c := &Client{store: store, hub: hub}

	opts := paho.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetMaxReconnectInterval(30 * time.Second).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second).
		SetOrderMatters(false) // allow concurrent handlers; state updates are idempotent

	// Subscribing inside OnConnect re-establishes the subscription after every
	// reconnect — a broker restart would otherwise silently drop it.
	opts.SetOnConnectHandler(func(pc paho.Client) {
		slog.Info("mqtt connected", "broker", brokerURL)
		token := pc.Subscribe(stateTopicFilter, qosAtLeastOnce, c.handleStateMessage)
		if token.WaitTimeout(opTimeout) && token.Error() != nil {
			slog.Error("mqtt subscribe failed", "topic", stateTopicFilter, "error", token.Error())
		}
	})
	opts.SetConnectionLostHandler(func(_ paho.Client, err error) {
		slog.Warn("mqtt connection lost, auto-reconnecting", "error", err)
	})

	c.paho = paho.NewClient(opts)
	return c
}

// Connect starts connecting. Thanks to ConnectRetry it keeps trying in the
// background, so a broker that is still booting does not abort server startup —
// we only wait briefly to log early feedback.
func (c *Client) Connect() error {
	token := c.paho.Connect()
	if !token.WaitTimeout(opTimeout) {
		slog.Warn("mqtt broker not reachable yet, retrying in background")
		return nil
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("mqtt connect: %w", err)
	}
	return nil
}

// Disconnect closes the connection gracefully, giving in-flight messages a
// short quiesce period to flush. Called during server shutdown.
func (c *Client) Disconnect() {
	c.paho.Disconnect(disconnectQuiesceMs)
}

// Publish sends a command payload to a topic at QoS 1. Used by the toggle
// handler with topics like home/demo/light/cmd and payloads "on"/"off".
func (c *Client) Publish(topic, payload string) error {
	token := c.paho.Publish(topic, qosAtLeastOnce, false /* retained */, payload)
	if !token.WaitTimeout(opTimeout) {
		return fmt.Errorf("publish to %s: timed out after %s", topic, opTimeout)
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("publish to %s: %w", topic, err)
	}
	return nil
}

// handleStateMessage processes one confirmation from a device:
// parse → persist → broadcast. Errors are logged and dropped, never fatal —
// a failed DB write must not take down the MQTT flow (see error strategy in
// docs/ARCHITECTURE.md).
func (c *Client) handleStateMessage(_ paho.Client, msg paho.Message) {
	// Room and device come from the topic — it is what the broker actually
	// routed, so it is authoritative over whatever the payload claims.
	parts := strings.Split(msg.Topic(), "/")
	if len(parts) != 4 {
		slog.Warn("mqtt: unexpected topic shape", "topic", msg.Topic())
		return
	}
	room, device := parts[1], parts[2]

	var p statePayload
	if err := json.Unmarshal(msg.Payload(), &p); err != nil {
		slog.Warn("mqtt: invalid state payload",
			"topic", msg.Topic(), "payload", string(msg.Payload()), "error", err)
		return
	}
	if p.State != model.StateOn && p.State != model.StateOff {
		slog.Warn("mqtt: state must be 'on' or 'off'", "state", p.State, "topic", msg.Topic())
		return
	}
	if p.Device != "" && p.Device != device {
		// Keep going with the topic's device, but flag the mismatch — it usually
		// means a firmware config.h with an inconsistent DEVICE_ID.
		slog.Warn("mqtt: payload device differs from topic",
			"topic_device", device, "payload_device", p.Device)
	}

	// Fresh context (not tied to any request), bounded so a stuck database
	// cannot pile up handler goroutines.
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()

	updated, err := c.store.UpsertDeviceState(ctx, room, device, p.State)
	if err != nil {
		slog.Error("mqtt: persisting state failed",
			"room", room, "device", device, "error", err)
		return
	}
	slog.Info("device state confirmed", "room", room, "device", device, "state", p.State)

	// Push the confirmed state to every open dashboard via the WS hub.
	data, err := json.Marshal(updated)
	if err != nil {
		slog.Error("mqtt: marshal for broadcast failed", "error", err)
		return
	}
	c.hub.Broadcast(data)
}
