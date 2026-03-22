package auction

import "time"

// Player roles
const (
	RoleBatsman     = "batsman"
	RoleBowler      = "bowler"
	RoleAllrounder  = "allrounder"
	RoleWicketkeeper = "wicketkeeper"
)

// Session statuses
const (
	StatusPending   = "pending"
	StatusActive    = "active"
	StatusCompleted = "completed"
)

// Player statuses
const (
	PlayerUnsold    = "unsold"
	PlayerAvailable = "available"
	PlayerSold      = "sold"
)

// WebSocket message types (server → client)
const (
	MsgPlayerNominated = "player_nominated"
	MsgBidUpdate       = "bid_update"
	MsgCountdown       = "countdown"
	MsgPlayerSold      = "player_sold"
	MsgPlayerUnsold    = "player_unsold"
	MsgError           = "error"
	MsgSessionComplete = "session_complete"
)

// WebSocket message types (client → server)
const (
	MsgPlaceBid = "place_bid"
)

// Player is a cricket player in the auction pool.
type Player struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Country   string    `json:"country"`
	BasePrice int64     `json:"base_price"` // in lakhs
	Capped    bool      `json:"capped"`     // Indian capped player
	Status    string    `json:"status"`     // available, sold, unsold
	CreatedAt time.Time `json:"created_at"`
}

// Team is an IPL franchise.
type Team struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	ShortName    string    `json:"short_name"` // MI, CSK, RCB etc.
	Purse        int64     `json:"purse"`      // remaining purse in lakhs
	MaxPlayers   int       `json:"max_players"`
	SquadCount   int       `json:"squad_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session is a single auction session.
type Session struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	CurrentPlayer *Player   `json:"current_player,omitempty"`
	CurrentPrice  int64     `json:"current_price"`
	CurrentLeader string    `json:"current_leader"` // team ID
	CreatedAt     time.Time `json:"created_at"`
}

// Bid is a single bid record.
type Bid struct {
	ID        string    `json:"id"`
	SessionID string    `json:"session_id"`
	PlayerID  string    `json:"player_id"`
	TeamID    string    `json:"team_id"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

// ServerMessage is sent from server to all WebSocket clients.
type ServerMessage struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// ClientMessage is received from a WebSocket client.
type ClientMessage struct {
	Type   string `json:"type"`
	TeamID string `json:"team_id"`
	Amount int64  `json:"amount"`
}

// BidUpdatePayload is the payload for a bid_update message.
type BidUpdatePayload struct {
	PlayerID      string `json:"player_id"`
	PlayerName    string `json:"player_name"`
	CurrentPrice  int64  `json:"current_price"`
	CurrentLeader string `json:"current_leader"`
	LeaderName    string `json:"leader_name"`
}

// SoldPayload is the payload for a player_sold message.
type SoldPayload struct {
	Player     Player `json:"player"`
	Team       Team   `json:"team"`
	FinalPrice int64  `json:"final_price"`
}
