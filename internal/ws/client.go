package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gorilla/websocket"
	"github.com/virend3rp/ipl-auction/internal/auction"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512
)

// Client is a single WebSocket connection.
type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	send      chan auction.ServerMessage
	sessionID string
	teamID    string
	engine    *auction.Engine
}

func NewClient(hub *Hub, conn *websocket.Conn, sessionID, teamID string, engine *auction.Engine) *Client {
	return &Client{
		hub:       hub,
		conn:      conn,
		send:      make(chan auction.ServerMessage, 64),
		sessionID: sessionID,
		teamID:    teamID,
		engine:    engine,
	}
}

// ReadPump pumps messages from WebSocket to the engine.
func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				slog.Warn("ws read error", "err", err)
			}
			break
		}

		var msg auction.ClientMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			c.send <- auction.ServerMessage{Type: auction.MsgError, Payload: map[string]string{"error": "invalid JSON"}}
			continue
		}

		switch msg.Type {
		case auction.MsgPlaceBid:
			teamID := msg.TeamID
			if teamID == "" {
				teamID = c.teamID // use the connection's team if not specified
			}
			ok, err := c.engine.PlaceBid(context.Background(), c.sessionID, teamID, msg.Amount)
			if err != nil {
				c.send <- auction.ServerMessage{Type: auction.MsgError, Payload: map[string]string{"error": err.Error()}}
			} else if !ok {
				c.send <- auction.ServerMessage{Type: auction.MsgError, Payload: map[string]string{"error": "bid too low"}}
			}
		default:
			c.send <- auction.ServerMessage{Type: auction.MsgError, Payload: map[string]string{"error": "unknown message type"}}
		}
	}
}

// WritePump pumps messages from the send channel to the WebSocket.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteJSON(msg); err != nil {
				slog.Warn("ws write error", "err", err)
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
