package websocket

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// writeWait is the maximum time allowed to complete one write to the peer.
	writeWait = 10 * time.Second

	// pongWait is the read deadline; it is pushed forward on every pong, so a
	// peer that stops answering pings gets disconnected within this window.
	pongWait = 60 * time.Second

	// pingPeriod must be shorter than pongWait so the ping arrives in time.
	pingPeriod = (pongWait * 9) / 10

	// maxMessageSize limits inbound frames — the dashboard never sends real
	// data upstream, so anything large is a misbehaving client.
	maxMessageSize = 512
)

// Client is one connected dashboard: the WS connection plus a buffered outbound
// queue. gorilla/websocket allows only one concurrent writer per connection,
// so writePump is the single goroutine that ever writes to conn.
type Client struct {
	hub  *Hub
	conn *websocket.Conn

	// send is written by the hub and drained by writePump; closed by the hub on
	// unregister, which is how writePump learns it should exit.
	send chan []byte
}

// ServeWS returns the HTTP handler for GET /ws: it upgrades the request,
// registers the client with the hub, and starts its two pump goroutines.
// allowedOrigin protects against cross-site WebSocket hijacking — browsers
// always send Origin, and only the configured frontend origin is accepted.
func ServeWS(hub *Hub, allowedOrigin string) http.HandlerFunc {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			// Empty Origin means a non-browser client (wscat, curl, tests).
			return origin == "" || origin == allowedOrigin
		},
	}

	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			// Upgrade already replied with an HTTP error; just record it.
			slog.Warn("ws upgrade failed", "error", err)
			return
		}
		client := &Client{hub: hub, conn: conn, send: make(chan []byte, 64)}
		hub.register <- client

		go client.writePump()
		go client.readPump()
	}
}

// readPump drains inbound frames until the connection dies. The dashboard sends
// nothing meaningful, but reading is still mandatory: it is what executes the
// pong handler and detects the peer going away.
func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		if err := c.conn.Close(); err != nil {
			slog.Debug("ws close after read", "error", err)
		}
	}()

	c.conn.SetReadLimit(maxMessageSize)
	if err := c.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}
	c.conn.SetPongHandler(func(string) error {
		// Peer is alive — extend the deadline by another pongWait.
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return // normal close or network error — defer unregisters us
		}
	}
}

// writePump forwards hub messages to the peer and keeps the connection alive
// with periodic pings. It exits when the hub closes c.send or a write fails.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		if err := c.conn.Close(); err != nil {
			slog.Debug("ws close after write", "error", err)
		}
	}()

	for {
		select {
		case message, ok := <-c.send:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if !ok {
				// Hub closed the channel: say goodbye properly.
				if err := c.conn.WriteMessage(websocket.CloseMessage, []byte{}); err != nil {
					slog.Debug("ws close message failed", "error", err)
				}
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

		case <-ticker.C:
			if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return // peer gone — readPump's deadline will clean up too
			}
		}
	}
}
