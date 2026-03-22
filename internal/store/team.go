package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/virend3rp/ipl-auction/internal/auction"
)

type TeamStore struct {
	db *pgxpool.Pool
}

func NewTeamStore(db *pgxpool.Pool) *TeamStore {
	return &TeamStore{db: db}
}

func (s *TeamStore) Migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS teams (
			id           TEXT PRIMARY KEY,
			name         TEXT NOT NULL,
			short_name   TEXT NOT NULL,
			purse        BIGINT NOT NULL,
			max_players  INT NOT NULL DEFAULT 25,
			squad_count  INT NOT NULL DEFAULT 0,
			created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS team_players (
			team_id    TEXT NOT NULL REFERENCES teams(id),
			player_id  TEXT NOT NULL REFERENCES players(id),
			price_paid BIGINT NOT NULL,
			bought_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (team_id, player_id)
		);
	`)
	return err
}

func (s *TeamStore) GetTeam(ctx context.Context, id string) (*auction.Team, error) {
	t := &auction.Team{}
	err := s.db.QueryRow(ctx,
		`SELECT id, name, short_name, purse, max_players, squad_count, created_at
		 FROM teams WHERE id = $1`, id).
		Scan(&t.ID, &t.Name, &t.ShortName, &t.Purse, &t.MaxPlayers, &t.SquadCount, &t.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("get team: %w", err)
	}
	return t, nil
}

func (s *TeamStore) ListTeams(ctx context.Context) ([]auction.Team, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, name, short_name, purse, max_players, squad_count, created_at
		 FROM teams ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()

	var teams []auction.Team
	for rows.Next() {
		var t auction.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.ShortName, &t.Purse, &t.MaxPlayers, &t.SquadCount, &t.CreatedAt); err != nil {
			return nil, err
		}
		teams = append(teams, t)
	}
	return teams, rows.Err()
}

func (s *TeamStore) UpdateTeamPurse(ctx context.Context, teamID string, newPurse int64) error {
	_, err := s.db.Exec(ctx,
		`UPDATE teams SET purse = $1 WHERE id = $2`, newPurse, teamID)
	return err
}

func (s *TeamStore) AddPlayerToTeam(ctx context.Context, teamID, playerID string, price int64) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO team_players (team_id, player_id, price_paid) VALUES ($1, $2, $3)
		 ON CONFLICT DO NOTHING`,
		teamID, playerID, price)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`UPDATE teams SET squad_count = squad_count + 1 WHERE id = $1`, teamID)
	return err
}

func (s *TeamStore) SeedTeams(ctx context.Context) error {
	teams := []auction.Team{
		{ID: "mi", Name: "Mumbai Indians", ShortName: "MI", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "csk", Name: "Chennai Super Kings", ShortName: "CSK", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "rcb", Name: "Royal Challengers Bengaluru", ShortName: "RCB", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "kkr", Name: "Kolkata Knight Riders", ShortName: "KKR", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "dc", Name: "Delhi Capitals", ShortName: "DC", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "srh", Name: "Sunrisers Hyderabad", ShortName: "SRH", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "pbks", Name: "Punjab Kings", ShortName: "PBKS", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "rr", Name: "Rajasthan Royals", ShortName: "RR", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "lsg", Name: "Lucknow Super Giants", ShortName: "LSG", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
		{ID: "gt", Name: "Gujarat Titans", ShortName: "GT", Purse: 9000, MaxPlayers: 25, CreatedAt: time.Now()},
	}

	for _, t := range teams {
		_, err := s.db.Exec(ctx,
			`INSERT INTO teams (id, name, short_name, purse, max_players, squad_count, created_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$7)
			 ON CONFLICT (id) DO NOTHING`,
			t.ID, t.Name, t.ShortName, t.Purse, t.MaxPlayers, t.SquadCount, t.CreatedAt)
		if err != nil {
			return fmt.Errorf("seed team %s: %w", t.Name, err)
		}
	}
	return nil
}
