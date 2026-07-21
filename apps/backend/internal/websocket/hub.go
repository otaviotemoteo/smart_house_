// Package websocket implements real-time push to the dashboard using the
// hub-and-spoke pattern from the gorilla/websocket chat example: one Hub
// goroutine owns the set of connected clients, and everything else (HTTP
// handlers, the MQTT listener) talks to it exclusively through channels.
package websocket

import (
	"context"
	"log/slog"
)

// Hub maintains the set of active clients and broadcasts messages to them.
// The clients map is touched only inside Run's goroutine, so it needs no mutex:
// channel ownership replaces locking.
type Hub struct {
	// clients is the set of currently connected dashboards.
	clients map[*Client]bool

	// register receives clients that just completed the WS upgrade.
	register chan *Client

	// unregister receives clients whose connection died.
	unregister chan *Client

	// broadcast receives messages to fan out to every client. Buffered so a
	// burst of MQTT confirmations doesn't block the publisher.
	broadcast chan []byte
}

// NewHub creates a hub; call Run in its own goroutine before serving clients.
func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan []byte, 64),
	}
}

// Run is the hub's event loop and the sole owner of the clients map. It exits
// when ctx is cancelled (server shutdown), closing every client's send channel,
// which in turn terminates their write pumps.
func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			slog.Info("ws client connected", "total", len(h.clients))

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				slog.Info("ws client disconnected", "total", len(h.clients))
			}

		case message := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					// The client's buffer is full — it stopped reading. Evict it
					// instead of letting one slow consumer stall the loop.
					delete(h.clients, client)
					close(client.send)
				}
			}

		case <-ctx.Done():
			for client := range h.clients {
				delete(h.clients, client)
				close(client.send)
			}
			slog.Info("ws hub stopped")
			return
		}
	}
}

// Broadcast queues a message for every connected client. Safe to call from any
// goroutine; drops (with a log) if the hub can't keep up, because a lost UI
// refresh is better than blocking the MQTT pipeline.
func (h *Hub) Broadcast(message []byte) {
	select {
	case h.broadcast <- message:
	default:
		slog.Warn("ws broadcast buffer full, dropping message")
	}
}
