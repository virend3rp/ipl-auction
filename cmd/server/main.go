package main

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/virend3rp/ipl-auction/internal/auction"
	"github.com/virend3rp/ipl-auction/internal/config"
	appdb "github.com/virend3rp/ipl-auction/internal/db"
	"github.com/virend3rp/ipl-auction/internal/logger"
	appredis "github.com/virend3rp/ipl-auction/internal/redis"
	"github.com/virend3rp/ipl-auction/internal/store"
	"github.com/virend3rp/ipl-auction/internal/ws"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func main() {
	logger.Init("ipl-auction")
	ctx := context.Background()

	// Config
	dbURL, err := config.Required("DATABASE_URL")
	if err != nil {
		slog.Error("DATABASE_URL required", "err", err)
		return
	}
	redisAddr := config.WithDefault("REDIS_ADDR", "localhost:6379")
	redisPassword := config.WithDefault("REDIS_PASSWORD", "")
	port := config.WithDefault("SERVER_PORT", "8080")

	// Database
	pool, err := appdb.New(ctx, dbURL)
	if err != nil {
		slog.Error("db connect failed", "err", err)
		return
	}
	defer pool.Close()

	// Redis
	rdb, err := appredis.New(ctx, redisAddr, redisPassword)
	if err != nil {
		slog.Error("redis connect failed", "err", err)
		return
	}
	defer rdb.Close()

	// Stores
	playerStore := store.NewPlayerStore(pool)
	teamStore := store.NewTeamStore(pool)
	auctionStore := store.NewAuctionStore(pool)

	// Migrate
	if err := playerStore.Migrate(ctx); err != nil {
		slog.Error("player migrate failed", "err", err)
		return
	}
	if err := teamStore.Migrate(ctx); err != nil {
		slog.Error("team migrate failed", "err", err)
		return
	}
	if err := auctionStore.Migrate(ctx); err != nil {
		slog.Error("auction migrate failed", "err", err)
		return
	}

	// Seed data
	if err := playerStore.SeedPlayers(ctx); err != nil {
		slog.Warn("seed players failed (non-fatal)", "err", err)
	}
	if err := teamStore.SeedTeams(ctx); err != nil {
		slog.Warn("seed teams failed (non-fatal)", "err", err)
	}

	// WebSocket hub
	hub := ws.NewHub()

	// Compose a unified store that satisfies auction.Store
	aStore := &compositeStore{
		playerStore:  playerStore,
		teamStore:    teamStore,
		auctionStore: auctionStore,
	}

	// Auction engine
	engine := auction.NewEngine(rdb, hub, aStore)

	// HTTP router
	r := gin.Default()

	// --- REST endpoints ---

	// Teams
	r.GET("/teams", func(c *gin.Context) {
		teams, err := teamStore.ListTeams(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, teams)
	})

	// Players
	r.GET("/players", func(c *gin.Context) {
		players, err := playerStore.ListAvailablePlayers(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, players)
	})

	// Sessions
	r.POST("/sessions", func(c *gin.Context) {
		sess, err := auctionStore.CreateSession(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, sess)
	})

	r.GET("/sessions", func(c *gin.Context) {
		sessions, err := auctionStore.ListSessions(ctx)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, sessions)
	})

	// Nominate a player for auction in a session
	r.POST("/sessions/:sessionID/nominate/:playerID", func(c *gin.Context) {
		sessionID := c.Param("sessionID")
		playerID := c.Param("playerID")

		player, err := playerStore.GetPlayer(ctx, playerID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "player not found"})
			return
		}
		if player.Status != auction.PlayerAvailable {
			c.JSON(http.StatusBadRequest, gin.H{"error": "player not available"})
			return
		}

		if err := engine.NominatePlayer(ctx, sessionID, *player); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "player nominated", "player": player})
	})

	// --- WebSocket endpoint ---
	// ws://host/ws/:sessionID?team_id=mi
	r.GET("/ws/:sessionID", func(c *gin.Context) {
		sessionID := c.Param("sessionID")
		teamID := c.Query("team_id")

		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			slog.Warn("ws upgrade failed", "err", err)
			return
		}

		client := ws.NewClient(hub, conn, sessionID, teamID, engine)
		hub.Register(client)

		go client.WritePump()
		go client.ReadPump()
	})

	slog.Info("server starting", "port", port)
	if err := r.Run(":" + port); err != nil {
		slog.Error("server failed", "err", err)
	}
}

// compositeStore wires the three store structs into one auction.Store.
type compositeStore struct {
	playerStore  *store.PlayerStore
	teamStore    *store.TeamStore
	auctionStore *store.AuctionStore
}

func (s *compositeStore) GetTeam(ctx context.Context, id string) (*auction.Team, error) {
	return s.teamStore.GetTeam(ctx, id)
}
func (s *compositeStore) GetPlayer(ctx context.Context, id string) (*auction.Player, error) {
	return s.playerStore.GetPlayer(ctx, id)
}
func (s *compositeStore) UpdateTeamPurse(ctx context.Context, teamID string, newPurse int64) error {
	return s.teamStore.UpdateTeamPurse(ctx, teamID, newPurse)
}
func (s *compositeStore) AddPlayerToTeam(ctx context.Context, teamID, playerID string, price int64) error {
	return s.teamStore.AddPlayerToTeam(ctx, teamID, playerID, price)
}
func (s *compositeStore) UpdatePlayerStatus(ctx context.Context, playerID, status string) error {
	return s.playerStore.UpdatePlayerStatus(ctx, playerID, status)
}
func (s *compositeStore) UpdateSessionCurrentPlayer(ctx context.Context, sessionID, playerID string, basePrice int64) error {
	return s.auctionStore.UpdateSessionCurrentPlayer(ctx, sessionID, playerID, basePrice)
}
func (s *compositeStore) RecordBid(ctx context.Context, bid auction.Bid) error {
	return s.auctionStore.RecordBid(ctx, bid)
}
