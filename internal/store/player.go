package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/virend3rp/ipl-auction/internal/auction"
)

type PlayerStore struct {
	db *pgxpool.Pool
}

func NewPlayerStore(db *pgxpool.Pool) *PlayerStore {
	return &PlayerStore{db: db}
}

func (s *PlayerStore) Migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS players (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			role        TEXT NOT NULL,
			country     TEXT NOT NULL,
			base_price  BIGINT NOT NULL,
			capped      BOOLEAN NOT NULL DEFAULT false,
			status      TEXT NOT NULL DEFAULT 'available',
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_players_status ON players(status);
	`)
	return err
}

func (s *PlayerStore) GetPlayer(ctx context.Context, id string) (*auction.Player, error) {
	p := &auction.Player{}
	err := s.db.QueryRow(ctx,
		`SELECT id, name, role, country, base_price, capped, status, created_at
		 FROM players WHERE id = $1`, id).
		Scan(&p.ID, &p.Name, &p.Role, &p.Country, &p.BasePrice, &p.Capped, &p.Status, &p.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get player: %w", err)
	}
	return p, nil
}

func (s *PlayerStore) ListAvailablePlayers(ctx context.Context) ([]auction.Player, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, name, role, country, base_price, capped, status, created_at
		 FROM players WHERE status = 'available' ORDER BY base_price DESC`)
	if err != nil {
		return nil, fmt.Errorf("list players: %w", err)
	}
	defer rows.Close()

	var players []auction.Player
	for rows.Next() {
		var p auction.Player
		if err := rows.Scan(&p.ID, &p.Name, &p.Role, &p.Country, &p.BasePrice, &p.Capped, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		players = append(players, p)
	}
	return players, rows.Err()
}

func (s *PlayerStore) UpdatePlayerStatus(ctx context.Context, playerID, status string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE players SET status = $1 WHERE id = $2`, status, playerID)
	return err
}

func (s *PlayerStore) SeedPlayers(ctx context.Context) error {
	players := []auction.Player{
		{ID: "p1", Name: "Virat Kohli", Role: auction.RoleBatsman, Country: "India", BasePrice: 200, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p2", Name: "Rohit Sharma", Role: auction.RoleBatsman, Country: "India", BasePrice: 200, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p3", Name: "Jasprit Bumrah", Role: auction.RoleBowler, Country: "India", BasePrice: 200, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p4", Name: "Hardik Pandya", Role: auction.RoleAllrounder, Country: "India", BasePrice: 150, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p5", Name: "Rishabh Pant", Role: auction.RoleWicketkeeper, Country: "India", BasePrice: 150, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p6", Name: "Pat Cummins", Role: auction.RoleBowler, Country: "Australia", BasePrice: 200, Capped: false, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p7", Name: "Jos Buttler", Role: auction.RoleWicketkeeper, Country: "England", BasePrice: 150, Capped: false, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p8", Name: "Mitchell Starc", Role: auction.RoleBowler, Country: "Australia", BasePrice: 200, Capped: false, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p9", Name: "Shreyas Iyer", Role: auction.RoleBatsman, Country: "India", BasePrice: 100, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
		{ID: "p10", Name: "Suryakumar Yadav", Role: auction.RoleBatsman, Country: "India", BasePrice: 100, Capped: true, Status: auction.PlayerAvailable, CreatedAt: time.Now()},
	}

	for _, p := range players {
		_, err := s.db.Exec(ctx,
			`INSERT INTO players (id, name, role, country, base_price, capped, status, created_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			 ON CONFLICT (id) DO NOTHING`,
			p.ID, p.Name, p.Role, p.Country, p.BasePrice, p.Capped, p.Status, p.CreatedAt)
		if err != nil {
			return fmt.Errorf("seed player %s: %w", p.Name, err)
		}
	}
	return nil
}
