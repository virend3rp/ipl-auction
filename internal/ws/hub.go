package ws

import (
	"log/slog"
	"sync"

	"github.com/virend3rp/ipl-auction/internal/auction"
)

// Hub manages all active WebSocket clients, grouped by session.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]struct{} // sessionID → set of clients
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]struct{}),
	}
}

// Register adds a client to its session group.
func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c.sessionID] == nil {
		h.clients[c.sessionID] = make(map[*Client]struct{})
	}
	h.clients[c.sessionID][c] = struct{}{}
	slog.Info("ws client registered", "session_id", c.sessionID)
}

// Unregister removes a client and closes its send channel.
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if group, ok := h.clients[c.sessionID]; ok {
		delete(group, c)
		if len(group) == 0 {
			delete(h.clients, c.sessionID)
		}
	}
	close(c.send)
	slog.Info("ws client unregistered", "session_id", c.sessionID)
}

// Broadcast sends a message to every client in the session.
// Implements auction.Broadcaster.
func (h *Hub) Broadcast(sessionID string, msg auction.ServerMessage) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients[sessionID] {
		select {
		case c.send <- msg:
		default:
			slog.Warn("ws send buffer full, dropping message", "session_id", sessionID)
		}
	}
}
