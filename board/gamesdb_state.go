package main

import (
	"context"
	"database/sql"
	"fmt"
)

func (s *gamesDB) State(ctx context.Context, user string) (BoardState, error) {
	if err := s.touch(ctx, user); err != nil {
		return BoardState{}, err
	}
	return s.snapshot(ctx, user)
}

// Every response is read from one snapshot. A concurrent settlement cannot
// appear in history while the same bet still appears in the active round.
func (s *gamesDB) snapshot(ctx context.Context, user string) (BoardState, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return BoardState{}, err
	}
	defer tx.Rollback()
	state := BoardState{Me: &Player{}}
	err = tx.QueryRowContext(ctx, `
        SELECT 'Player-' || alias_id, balance,
            floor(extract(epoch FROM now())*1000)::bigint,
            (SELECT count(*) FROM play_wallets WHERE seen_at > now() - interval '10 seconds')
        FROM play_wallets WHERE user_id=$1`, user).Scan(
		&state.Me.Name, &state.Me.Balance, &state.Now, &state.Online)
	if err != nil {
		return BoardState{}, err
	}
	tables := make(map[string]*Table, len(games))
	for _, g := range games {
		t := &Table{Game: g}
		tables[g.ID] = t
		state.Tables = append(state.Tables, t)
	}
	if err := readRounds(ctx, tx, tables); err != nil {
		return BoardState{}, err
	}
	if err := readActiveBets(ctx, tx, tables, user); err != nil {
		return BoardState{}, err
	}
	if err := readHistory(ctx, tx, state.Me, user); err != nil {
		return BoardState{}, err
	}
	return state, tx.Commit()
}

func readRounds(ctx context.Context, tx *sql.Tx, tables map[string]*Table) error {
	rows, err := tx.QueryContext(ctx, `
        SELECT g.game_id, h.round_no, floor(extract(epoch FROM h.closes_at)*1000)::bigint,
               coalesce(h.result,''), h.players, h.total
        FROM game_rounds g CROSS JOIN LATERAL (
            SELECT * FROM game_rounds r WHERE r.game_id = g.game_id
            ORDER BY round_no DESC LIMIT 13
        ) h WHERE g.settled_at IS NULL ORDER BY h.round_no DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r Round
		if err := rows.Scan(&r.Game, &r.Round, &r.Time, &r.Result, &r.Players, &r.Total); err != nil {
			return err
		}
		t := tables[r.Game]
		if t == nil {
			continue
		}
		if r.Result == "" {
			t.Round, t.End = r.Round, r.Time
		} else {
			t.Recent = append(t.Recent, r)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, t := range tables {
		if t.Round == 0 {
			return fmt.Errorf("missing active round for %s", t.ID)
		}
	}
	return nil
}

// Bound the public list on busy tables. Always include the caller's own
// position and send the true count separately from the capped list.
func readActiveBets(ctx context.Context, tx *sql.Tx, tables map[string]*Table, user string) error {
	rows, err := tx.QueryContext(ctx, `
        SELECT g.game_id, g.round_no, b.pick, b.amount, 'Player-' || w.alias_id, c.players
        FROM game_rounds g CROSS JOIN LATERAL (
            SELECT count(*) AS players FROM play_bets
            WHERE game_id=g.game_id AND round_no=g.round_no
        ) c CROSS JOIN LATERAL (
            (SELECT user_id, pick, amount, TRUE AS mine FROM play_bets
             WHERE game_id=g.game_id AND round_no=g.round_no AND user_id=$1)
            UNION ALL
            (SELECT user_id, pick, amount, FALSE AS mine FROM play_bets
             WHERE game_id=g.game_id AND round_no=g.round_no AND user_id<>$1
             ORDER BY user_id LIMIT 100)
            ORDER BY mine DESC, user_id LIMIT 100
        ) b JOIN play_wallets w ON w.user_id=b.user_id
        WHERE g.settled_at IS NULL ORDER BY w.alias_id`, user)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b Bet
		var n int
		if err := rows.Scan(&b.Game, &b.Round, &b.Pick, &b.Amount, &b.Player, &n); err != nil {
			return err
		}
		if t := tables[b.Game]; t != nil {
			t.Players = n
			t.Bets = append(t.Bets, b)
		}
	}
	return rows.Err()
}

func readHistory(ctx context.Context, tx *sql.Tx, player *Player, user string) error {
	rows, err := tx.QueryContext(ctx, `
        SELECT game_id, round_no, b.pick, b.amount, b.paid, r.result
        FROM play_bets b JOIN game_rounds r USING(game_id, round_no)
        WHERE b.user_id=$1 AND b.settled_at IS NOT NULL
        ORDER BY b.settled_at DESC, game_id LIMIT 50`, user)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		b := Bet{Player: player.Name}
		if err := rows.Scan(&b.Game, &b.Round, &b.Pick, &b.Amount, &b.Paid, &b.Result); err != nil {
			return err
		}
		player.History = append(player.History, b)
	}
	return rows.Err()
}
