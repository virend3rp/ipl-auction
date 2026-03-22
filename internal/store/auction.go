package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/virend3rp/ipl-auction/internal/auction"
)

type AuctionStore struct {
	db *pgxpool.Pool
}

func NewAuctionStore(db *pgxpool.Pool) *AuctionStore {
	return &AuctionStore{db: db}
}

func (s *AuctionStore) Migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS sessions (
			id              TEXT PRIMARY KEY,
			status          TEXT NOT NULL DEFAULT 'pending',
			current_player_id TEXT REFERENCES players(id),
			current_price   BIGINT NOT NULL DEFAULT 0,
			current_leader  TEXT,
			created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS bids (
			id         TEXT PRIMARY KEY,
			session_id TEXT NOT NULL REFERENCES sessions(id),
			player_id  TEXT NOT NULL REFERENCES players(id),
			team_id    TEXT NOT NULL REFERENCES teams(id),
			amount     BIGINT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_bids_session ON bids(session_id);
	`)
	return err
}

func (s *AuctionStore) CreateSession(ctx context.Context) (*auction.Session, error) {
	sess := &auction.Session{
		ID:        uuid.New().String(),
		Status:    auction.StatusPending,
		CreatedAt: time.Now(),
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO sessions (id, status, created_at) VALUES ($1, $2, $3)`,
		sess.ID, sess.Status, sess.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return sess, nil
}

func (s *AuctionStore) GetSession(ctx context.Context, id string) (*auction.Session, error) {
	sess := &auction.Session{}
	var leaderID *string
	err := s.db.QueryRow(ctx,
		`SELECT id, status, current_price, current_leader, created_at
		 FROM sessions WHERE id = $1`, id).
		Scan(&sess.ID, &sess.Status, &sess.CurrentPrice, &leaderID, &sess.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	if leaderID != nil {
		sess.CurrentLeader = *leaderID
	}
	return sess, nil
}

func (s *AuctionStore) UpdateSessionStatus(ctx context.Context, sessionID, status string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE sessions SET status = $1 WHERE id = $2`, status, sessionID)
	return err
}

func (s *AuctionStore) UpdateSessionCurrentPlayer(ctx context.Context, sessionID, playerID string, basePrice int64) error {
	_, err := s.db.Exec(ctx,
		`UPDATE sessions SET current_player_id = $1, current_price = $2, current_leader = '' WHERE id = $3`,
		playerID, basePrice, sessionID)
	return err
}

func (s *AuctionStore) RecordBid(ctx context.Context, bid auction.Bid) error {
	if bid.ID == "" {
		bid.ID = uuid.New().String()
	}
	if bid.CreatedAt.IsZero() {
		bid.CreatedAt = time.Now()
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO bids (id, session_id, player_id, team_id, amount, created_at)
		 VALUES ($1,$2,$3,$4,$5,$6)`,
		bid.ID, bid.SessionID, bid.PlayerID, bid.TeamID, bid.Amount, bid.CreatedAt)
	return err
}

func (s *AuctionStore) ListSessions(ctx context.Context) ([]auction.Session, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, status, current_price, current_leader, created_at FROM sessions ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []auction.Session
	for rows.Next() {
		var sess auction.Session
		var leaderID *string
		if err := rows.Scan(&sess.ID, &sess.Status, &sess.CurrentPrice, &leaderID, &sess.CreatedAt); err != nil {
			return nil, err
		}
		if leaderID != nil {
			sess.CurrentLeader = *leaderID
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}
