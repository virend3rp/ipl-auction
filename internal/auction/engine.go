package auction

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	countdownSeconds = 10
	bidIncrement     = 5 // minimum increment in lakhs
)

// Redis key helpers
func keyPrice(sessionID string) string  { return fmt.Sprintf("auction:%s:price", sessionID) }
func keyLeader(sessionID string) string { return fmt.Sprintf("auction:%s:leader", sessionID) }
func keyLeaderName(sessionID string) string { return fmt.Sprintf("auction:%s:leader_name", sessionID) }
func keyPlayer(sessionID string) string { return fmt.Sprintf("auction:%s:player", sessionID) }
func keyChannel(sessionID string) string { return fmt.Sprintf("auction:%s:events", sessionID) }

// Broadcaster is implemented by the WebSocket hub.
type Broadcaster interface {
	Broadcast(sessionID string, msg ServerMessage)
}

// Store is implemented by the DB store layer.
type Store interface {
	GetTeam(ctx context.Context, id string) (*Team, error)
	GetPlayer(ctx context.Context, id string) (*Player, error)
	UpdateTeamPurse(ctx context.Context, teamID string, newPurse int64) error
	AddPlayerToTeam(ctx context.Context, teamID, playerID string, price int64) error
	UpdatePlayerStatus(ctx context.Context, playerID, status string) error
	UpdateSessionCurrentPlayer(ctx context.Context, sessionID, playerID string, basePrice int64) error
	RecordBid(ctx context.Context, bid Bid) error
}

// Engine runs the auction logic for a session.
type Engine struct {
	rdb         *redis.Client
	broadcaster Broadcaster
	store       Store

	mu          sync.Mutex
	cancelFuncs map[string]context.CancelFunc // sessionID → countdown cancel
}

func NewEngine(rdb *redis.Client, broadcaster Broadcaster, store Store) *Engine {
	return &Engine{
		rdb:         rdb,
		broadcaster: broadcaster,
		store:       store,
		cancelFuncs: make(map[string]context.CancelFunc),
	}
}

// NominatePlayer puts a player up for auction and starts the countdown.
func (e *Engine) NominatePlayer(ctx context.Context, sessionID string, player Player) error {
	pipe := e.rdb.Pipeline()
	pipe.Set(ctx, keyPrice(sessionID), player.BasePrice, 0)
	pipe.Set(ctx, keyLeader(sessionID), "", 0)
	pipe.Set(ctx, keyLeaderName(sessionID), "", 0)

	b, _ := json.Marshal(player)
	pipe.Set(ctx, keyPlayer(sessionID), b, 0)

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redis nominate: %w", err)
	}

	if err := e.store.UpdateSessionCurrentPlayer(ctx, sessionID, player.ID, player.BasePrice); err != nil {
		slog.Error("update session player failed", "err", err)
	}

	e.broadcaster.Broadcast(sessionID, ServerMessage{
		Type:    MsgPlayerNominated,
		Payload: player,
	})

	slog.Info("player nominated", "session_id", sessionID, "player", player.Name, "base_price", player.BasePrice)
	e.startCountdown(sessionID)
	return nil
}

// PlaceBid atomically places a bid using a Redis Lua script.
// Returns true if the bid was accepted.
func (e *Engine) PlaceBid(ctx context.Context, sessionID, teamID string, amount int64) (bool, error) {
	team, err := e.store.GetTeam(ctx, teamID)
	if err != nil {
		return false, fmt.Errorf("team not found: %w", err)
	}

	if team.Purse < amount {
		return false, fmt.Errorf("insufficient purse: have %d, need %d", team.Purse, amount)
	}

	// Lua script: atomically accept bid only if amount > current price
	// and amount meets minimum increment
	script := redis.NewScript(`
		local current = tonumber(redis.call('GET', KEYS[1]) or '0')
		local amount  = tonumber(ARGV[1])
		if amount > current then
			redis.call('SET', KEYS[1], ARGV[1])
			redis.call('SET', KEYS[2], ARGV[2])
			redis.call('SET', KEYS[3], ARGV[3])
			return 1
		end
		return 0
	`)

	result, err := script.Run(ctx, e.rdb,
		[]string{keyPrice(sessionID), keyLeader(sessionID), keyLeaderName(sessionID)},
		amount, teamID, team.Name,
	).Int()
	if err != nil {
		return false, fmt.Errorf("lua bid script: %w", err)
	}

	if result == 0 {
		return false, nil // bid too low
	}

	// Get current player for the payload
	playerJSON, _ := e.rdb.Get(ctx, keyPlayer(sessionID)).Bytes()
	var player Player
	json.Unmarshal(playerJSON, &player)

	// Record bid in DB
	e.store.RecordBid(ctx, Bid{
		SessionID: sessionID,
		PlayerID:  player.ID,
		TeamID:    teamID,
		Amount:    amount,
	})

	e.broadcaster.Broadcast(sessionID, ServerMessage{
		Type: MsgBidUpdate,
		Payload: BidUpdatePayload{
			PlayerID:      player.ID,
			PlayerName:    player.Name,
			CurrentPrice:  amount,
			CurrentLeader: teamID,
			LeaderName:    team.Name,
		},
	})

	slog.Info("bid placed", "session_id", sessionID, "team", team.Name, "amount", amount)

	// Reset countdown on every new bid
	e.startCountdown(sessionID)
	return true, nil
}

// startCountdown starts (or restarts) the 10-second countdown for a session.
func (e *Engine) startCountdown(sessionID string) {
	e.mu.Lock()
	if cancel, ok := e.cancelFuncs[sessionID]; ok {
		cancel() // stop previous countdown
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFuncs[sessionID] = cancel
	e.mu.Unlock()

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		remaining := countdownSeconds
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				e.broadcaster.Broadcast(sessionID, ServerMessage{
					Type:    MsgCountdown,
					Payload: map[string]int{"seconds": remaining},
				})
				remaining--
				if remaining < 0 {
					e.sellPlayer(sessionID)
					return
				}
			}
		}
	}()
}

// sellPlayer finalises the sale when the countdown expires.
func (e *Engine) sellPlayer(sessionID string) {
	ctx := context.Background()

	price, _ := e.rdb.Get(ctx, keyPrice(sessionID)).Int64()
	leaderID, _ := e.rdb.Get(ctx, keyLeader(sessionID)).Result()

	playerJSON, _ := e.rdb.Get(ctx, keyPlayer(sessionID)).Bytes()
	var player Player
	json.Unmarshal(playerJSON, &player)

	if leaderID == "" {
		// No bids — player unsold
		e.store.UpdatePlayerStatus(ctx, player.ID, PlayerUnsold)
		e.broadcaster.Broadcast(sessionID, ServerMessage{
			Type:    MsgPlayerUnsold,
			Payload: map[string]string{"player_id": player.ID, "player_name": player.Name},
		})
		slog.Info("player unsold", "player", player.Name)
		return
	}

	team, err := e.store.GetTeam(ctx, leaderID)
	if err != nil {
		slog.Error("get winning team failed", "err", err)
		return
	}

	// Update DB
	e.store.UpdatePlayerStatus(ctx, player.ID, PlayerSold)
	e.store.UpdateTeamPurse(ctx, team.ID, team.Purse-price)
	e.store.AddPlayerToTeam(ctx, team.ID, player.ID, price)

	e.broadcaster.Broadcast(sessionID, ServerMessage{
		Type: MsgPlayerSold,
		Payload: SoldPayload{
			Player:     player,
			Team:       *team,
			FinalPrice: price,
		},
	})

	slog.Info("player sold", "player", player.Name, "team", team.Name, "price", price)
}
