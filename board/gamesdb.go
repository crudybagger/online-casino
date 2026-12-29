package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// gamesDB implements the board service directly. A command only touches its
// wallet and round. The authenticated principal is an account UUID, never a
// session cookie or email address.
type gamesDB struct {
	db          *sql.DB
	metrics     Metrics
	initialized atomic.Bool
}

func newGamesDB(db *sql.DB, metrics Metrics) *gamesDB {
	return &gamesDB{db: db, metrics: metrics}
}

func (s *gamesDB) CreateGuest(context.Context) (string, BoardState, error) {
	return "", BoardState{}, signInRequired()
}

func signInRequired() error {
	return apiError{401, "UNAUTHENTICATED", "Sign in to use the board."}
}

func gameByID(id string) (Game, error) {
	for _, g := range games {
		if g.ID == id {
			return g, nil
		}
	}
	return Game{}, wagerError("Unknown game.")
}

// Concurrent startups race safely on the unique index for the open round.
func (s *gamesDB) ensureRounds(ctx context.Context) error {
	if s.initialized.Load() {
		return nil
	}
	for _, g := range games {
		_, err := s.db.ExecContext(ctx, `
            INSERT INTO game_rounds (game_id, round_no, closes_at)
            VALUES ($1, floor(extract(epoch FROM now()))::bigint, now()+make_interval(secs => $2))
            ON CONFLICT DO NOTHING`, g.ID, g.Seconds)
		if err != nil {
			return err
		}
	}
	s.initialized.Store(true)
	return nil
}

func (s *gamesDB) Ready(ctx context.Context) error {
	if err := s.ensureRounds(ctx); err != nil {
		return err
	}
	var stalled bool
	if err := s.db.QueryRowContext(ctx, `
        SELECT EXISTS (SELECT 1 FROM game_rounds
        WHERE settled_at IS NULL AND closes_at < now() - interval '30 seconds')`).Scan(&stalled); err != nil {
		return err
	}
	if stalled {
		return fmt.Errorf("round settlement is overdue")
	}
	return nil
}

// Creating a wallet and its one-time grant is a single atomic statement.
// Avoid upserting every second on the browser polling path.
func (s *gamesDB) touch(ctx context.Context, user string) error {
	if user == "" {
		return signInRequired()
	}
	if err := s.ensureRounds(ctx); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
        WITH opened AS (
            INSERT INTO play_wallets (user_id, balance)
            SELECT $1, $2 WHERE NOT EXISTS (SELECT FROM play_wallets WHERE user_id = $1)
            ON CONFLICT DO NOTHING RETURNING user_id, balance
        ), grant_credits AS (
            INSERT INTO play_ledger (user_id, kind, reference, delta, balance_after)
            SELECT user_id, 'opening', 'initial', balance, balance FROM opened
        )
        UPDATE play_wallets SET seen_at = now()
        WHERE user_id = $1 AND seen_at < now() - interval '5 seconds'`, user, initialPlayCredits)
	return err
}

func (s *gamesDB) PlaceBet(ctx context.Context, user, key string, q Request) (BoardState, error) {
	return s.command(ctx, user, "bet", key, q)
}

func (s *gamesDB) TopUp(ctx context.Context, user, key string, amount int) (BoardState, error) {
	return s.command(ctx, user, "top_up", key, Request{Amount: amount})
}

func (s *gamesDB) command(ctx context.Context, user, op, key string, q Request) (BoardState, error) {
	if key == "" {
		return BoardState{}, apiError{400, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key is required for commands."}
	}
	if len(key) > 128 || strings.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return BoardState{}, apiError{400, "INVALID_KEY", "Use up to 128 visible ASCII characters."}
	}
	// PostgreSQL jsonb rejects NUL even when escaped. Validate this before
	// inserting untrusted request fields into the idempotency table.
	if strings.ContainsRune(q.Game, 0) || strings.ContainsRune(q.Pick, 0) {
		return BoardState{}, wagerError("Check your selection and stake.")
	}
	if err := s.touch(ctx, user); err != nil {
		return BoardState{}, err
	}
	applied, err := s.apply(ctx, user, op, key, q)
	if op == "bet" {
		if err != nil {
			s.metrics.ObserveBet("rejected")
		} else if applied {
			s.metrics.ObserveBet("accepted")
		}
	}
	if err != nil {
		return BoardState{}, err
	}
	// A replay returns current state, as in the original in-memory service.
	return s.snapshot(ctx, user)
}

// The primary key serializes requests even across processes. Failure rolls
// back the reservation, debit, bet, ledger and outbox together.
func (s *gamesDB) apply(ctx context.Context, user, op, key string, q Request) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	request, err := json.Marshal(q)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `
        INSERT INTO play_commands (user_id, operation, command_key, request)
        VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, user, op, key, request)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if count == 0 {
		var same bool
		err := tx.QueryRowContext(ctx, `
            SELECT request = $4::jsonb FROM play_commands
            WHERE user_id=$1 AND operation=$2 AND command_key=$3`, user, op, key, request).Scan(&same)
		if err != nil {
			return false, err
		}
		if !same {
			return false, apiError{409, "IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used with a different request."}
		}
		return false, nil
	}
	delta, reference := q.Amount, key
	if op == "bet" {
		if err := acceptPlayBet(ctx, tx, user, q); err != nil {
			return false, err
		}
		delta = -q.Amount
		reference = fmt.Sprintf("%s:%d", q.Game, q.Round)
	} else if message := topUp(&Player{}, q.Amount); message != "" {
		return false, apiError{400, "INVALID_AMOUNT", message}
	}
	var name string
	var now int64
	err = tx.QueryRowContext(ctx, `
        WITH changed AS (
            UPDATE play_wallets SET balance = balance + $2
            WHERE user_id=$1 AND balance + $2 >= 0
            RETURNING user_id, balance, alias_id
        ), journal AS (
            INSERT INTO play_ledger(user_id, kind, reference, delta, balance_after)
            SELECT user_id, $3, $4, $2, balance FROM changed
        )
        SELECT 'Player-' || alias_id, floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint
        FROM changed`, user, delta, op, reference).Scan(&name, &now)
	if err == sql.ErrNoRows {
		return false, wagerError("Insufficient credits. Add credits to your wallet.")
	}
	if err != nil {
		return false, err
	}
	var event DomainEvent
	if op == "bet" {
		event = NewBetAcceptedEvent(name, q, now)
	} else {
		event = NewWalletCreditedEvent(name, int64(delta), now)
	}
	if err := addGameEvent(ctx, tx, event); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func acceptPlayBet(ctx context.Context, tx *sql.Tx, user string, q Request) error {
	game, err := gameByID(q.Game)
	if err != nil {
		return err
	}
	if !slices.Contains(game.Picks, q.Pick) || q.Amount < game.Min || q.Amount > game.Max {
		return wagerError("Check your selection and stake.")
	}
	// Shared locks let distinct users place bets concurrently but exclude the
	// settlement worker. Check wall time *after* obtaining the round lock.
	var deadline time.Time
	err = tx.QueryRowContext(ctx, `
        SELECT closes_at FROM game_rounds WHERE game_id=$1 AND round_no=$2
        AND settled_at IS NULL AND closes_at > now() FOR SHARE`, q.Game, q.Round).Scan(&deadline)
	if err == sql.ErrNoRows {
		return wagerError("Round closed. Try the next round.")
	}
	if err != nil {
		return err
	}
	var accepted bool
	err = tx.QueryRowContext(ctx, `
        WITH stamp AS (SELECT clock_timestamp() AS ts), inserted AS (
            INSERT INTO play_bets (game_id, round_no, user_id, pick, amount, accepted_at)
            SELECT $1, $2, $3, $4, $5, ts FROM stamp WHERE ts < $6
            ON CONFLICT DO NOTHING RETURNING 1
        )
        SELECT EXISTS(SELECT FROM inserted) FROM stamp WHERE ts < $6`,
		q.Game, q.Round, user, q.Pick, q.Amount, deadline).Scan(&accepted)
	if err == sql.ErrNoRows {
		return wagerError("Round closed. Try the next round.")
	}
	if err != nil {
		return err
	}
	if !accepted {
		return wagerError("Already entered this round.")
	}
	return nil
}

func addGameEvent(ctx context.Context, tx *sql.Tx, event DomainEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
        INSERT INTO outbox_events (id, event_type, aggregate_key, payload)
        VALUES ($1,$2,$3,$4)`, event.ID, event.Type, event.PartitionKey, payload)
	return err
}

func (s *gamesDB) RunSettlementLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			work, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := s.Settle(work)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Error("round settlement failed", "error", err)
			}
		}
	}
}

func (s *gamesDB) Settle(ctx context.Context) error {
	if err := s.ensureRounds(ctx); err != nil {
		return err
	}
	for range games {
		ok, err := s.settleOne(ctx)
		if err != nil || !ok {
			return err
		}
		s.metrics.ObserveSettlement(1)
	}
	return nil
}

func (s *gamesDB) settleOne(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var r Round
	var now int64
	err = tx.QueryRowContext(ctx, `
        SELECT game_id, round_no, floor(extract(epoch FROM closes_at)*1000)::bigint,
               floor(extract(epoch FROM now())*1000)::bigint FROM game_rounds
        WHERE settled_at IS NULL AND closes_at <= now()
        ORDER BY closes_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&r.Game, &r.Round, &r.Time, &now)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	g, err := gameByID(r.Game)
	if err != nil {
		return false, err
	}
	outcome := g.draw()
	rates, err := json.Marshal(outcome.rates)
	if err != nil {
		return false, err
	}
	// Different tables may have common participants. Always lock wallets in
	// the same order, then credit every participant in a single batch.
	_, err = tx.ExecContext(ctx, `
        SELECT w.user_id FROM play_wallets w JOIN play_bets b USING(user_id)
        WHERE b.game_id = $1 AND b.round_no = $2
        ORDER BY w.user_id FOR NO KEY UPDATE OF w`, r.Game, r.Round)
	if err != nil {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `
        WITH paid AS (
            UPDATE play_bets SET paid=amount*coalesce(($3::jsonb->>pick)::bigint,0)/100, settled_at=now()
            WHERE game_id=$1 AND round_no=$2 RETURNING user_id, amount, paid
        ), credited AS (
            UPDATE play_wallets w SET balance=w.balance+p.paid
            FROM paid p WHERE w.user_id=p.user_id RETURNING w.user_id, w.balance, p.paid
        ), journal AS (
            INSERT INTO play_ledger (user_id, kind, reference, delta, balance_after)
            SELECT user_id, 'payout', $4, paid, balance FROM credited
        )
        SELECT count(*), coalesce(sum(amount),0) FROM paid`,
		r.Game, r.Round, rates, fmt.Sprintf("%s:%d", r.Game, r.Round)).Scan(&r.Players, &r.Total)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `
        UPDATE game_rounds SET settled_at=now(), result=$3, payout_rates=$4, players=$5, total=$6
        WHERE game_id=$1 AND round_no=$2`, r.Game, r.Round, outcome.Label, rates, r.Players, r.Total)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `
        INSERT INTO game_rounds (game_id, round_no, closes_at)
        VALUES ($1, $2, clock_timestamp()+make_interval(secs => $3))`, r.Game, r.Round+1, g.Seconds)
	if err != nil {
		return false, err
	}
	if err := addGameEvent(ctx, tx, NewRoundSettledEvent(r, outcome, now)); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
