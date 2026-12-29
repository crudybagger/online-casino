package main

import (
	"database/sql"
	"strings"
	"testing"
)

const gameUser = "409ceb9f-a57a-44a5-b020-00389df5b730"

func checkGameError(t *testing.T, err error, code string) {
	t.Helper()
	if api, ok := asAPIError(err); !ok || api.code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestGamesDBRejectsGuestAndMalformedKeys(t *testing.T) {
	s := newGamesDB(nil, newPrometheusMetrics())
	_, _, err := s.CreateGuest(t.Context())
	checkGameError(t, err, "UNAUTHENTICATED")
	_, err = s.State(t.Context(), "")
	checkGameError(t, err, "UNAUTHENTICATED")
	_, err = s.PlaceBet(t.Context(), gameUser, "", Request{})
	checkGameError(t, err, "IDEMPOTENCY_KEY_REQUIRED")
	for _, key := range []string{"key\n", strings.Repeat("x", 129), " "} {
		_, err = s.TopUp(t.Context(), gameUser, key, 1)
		checkGameError(t, err, "INVALID_KEY")
	}
}

func gameSQL(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query); err != nil {
		t.Fatal(err)
	}
}

func checkGameCount(t *testing.T, db *sql.DB, table string, want int) {
	t.Helper()
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Errorf("%s count=%d, expected %d", table, count, want)
	}
}

func TestGamesDBAtomicCommands(t *testing.T) {
	ctx := t.Context()
	db := testDB(t, "games")
	s := newGamesDB(db, newPrometheusMetrics())
	state, err := s.State(ctx, gameUser)
	if err != nil {
		t.Fatal(err)
	}
	if state.Me.Balance != initialPlayCredits || state.Online != 1 || len(state.Tables) != len(games) {
		t.Fatalf("bad initial state %v %+v", state, state.Me)
	}
	q := Request{Game: "slots", Round: state.Tables[0].Round, Pick: "Spin", Amount: 10}
	_, err = s.TopUp(ctx, gameUser, "add", 10001)
	checkGameError(t, err, "INVALID_AMOUNT")
	_, err = s.PlaceBet(ctx, gameUser, "bad", Request{Game: "slots", Round: q.Round, Pick: "Spin", Amount: -10})
	checkGameError(t, err, "INVALID_BET")

	// A storage failure after debiting must not consume the request key.
	gameSQL(t, db, "ALTER TABLE outbox_events ADD CONSTRAINT unavailable CHECK (false)")
	if _, err = s.PlaceBet(ctx, gameUser, "retry", q); err == nil {
		t.Fatal("bet succeeded without outbox")
	}
	checkGameCount(t, db, "play_commands", 0)
	checkGameCount(t, db, "play_bets", 0)
	checkGameCount(t, db, "play_ledger", 1)
	gameSQL(t, db, "ALTER TABLE outbox_events DROP CONSTRAINT unavailable")
	state, err = s.PlaceBet(ctx, gameUser, "retry", q)
	if err != nil {
		t.Fatal(err)
	}
	if state.Me.Balance != initialPlayCredits-q.Amount || len(state.Tables[0].Bets) != 1 || state.Tables[0].Bets[0].Player != state.Me.Name {
		t.Fatalf("incorrect accepted bet: %+v %+v", state.Me, state.Tables[0])
	}
	_, err = s.PlaceBet(ctx, gameUser, "other", q)
	checkGameError(t, err, "DUPLICATE_BET")
	q.Amount++
	_, err = s.PlaceBet(ctx, gameUser, "retry", q)
	checkGameError(t, err, "IDEMPOTENCY_CONFLICT")
	q.Amount--
	gameSQL(t, db, "UPDATE game_rounds SET closes_at = now() - interval '1 second' WHERE game_id='slots'")
	_, err = s.PlaceBet(ctx, "e40469a0-cce2-4271-8014-a989c4a7357f", "late", q)
	checkGameError(t, err, "ROUND_CLOSED")
	gameSQL(t, db, `ALTER TABLE outbox_events ADD CONSTRAINT down CHECK (event_type != 'board.round.settled.v1')`)
	if err = s.Settle(ctx); err == nil {
		t.Fatal("settlement should fail atomically without outbox")
	}
	checkGameCount(t, db, "play_bets WHERE paid IS NOT NULL", 0)
	checkGameCount(t, db, "game_rounds WHERE settled_at IS NOT NULL", 0)
	checkGameCount(t, db, "play_ledger WHERE kind='payout'", 0)
	gameSQL(t, db, "ALTER TABLE outbox_events DROP CONSTRAINT down")
	if err = s.Settle(ctx); err != nil {
		t.Fatal(err)
	}
	// A new process handles the retry after settlement without double debit.
	s = newGamesDB(db, newPrometheusMetrics())
	state, err = s.PlaceBet(ctx, gameUser, "retry", q)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Me.History) != 1 || state.Me.History[0].Request != q || state.Me.Balance != initialPlayCredits-q.Amount+state.Me.History[0].Paid || state.Tables[0].Round != q.Round+1 {
		t.Fatalf("incorrect history after restart: %+v %+v", state.Me, state.Tables[0])
	}
	checkGameCount(t, db, "outbox_events", 2)
}

func raceGames(t *testing.T, count int, f func(int) error) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan error, count)
	for i := range count {
		go func() {
			<-start
			results <- f(i)
		}()
	}
	close(start)
	for range count {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

func TestGamesDBConcurrentReplicas(t *testing.T) {
	ctx := t.Context()
	db := testDB(t, "games")
	replica := func() *gamesDB { return newGamesDB(db, newPrometheusMetrics()) }
	raceGames(t, 8, func(i int) error {
		_, err := replica().TopUp(ctx, gameUser, "top", 70)
		return err
	})
	checkGameCount(t, db, "play_ledger", 2)
	s := replica()
	_, err := s.TopUp(ctx, gameUser, "top", 60)
	checkGameError(t, err, "IDEMPOTENCY_CONFLICT")
	state, err := s.State(ctx, gameUser)
	if err != nil {
		t.Fatal(err)
	}
	if state.Me.Balance != initialPlayCredits+70 {
		t.Fatal("duplicate top up")
	}
	users := []string{gameUser, "91616271-97b8-4ed1-bb83-149bdd494dd5"}
	raceGames(t, 12, func(i int) error {
		user := users[i%2]
		table := state.Tables[i/2%3]
		q := Request{Game: table.ID, Round: table.Round, Pick: table.Picks[i%2%len(table.Picks)], Amount: 101}
		_, err := replica().PlaceBet(ctx, user, table.ID, q)
		return err
	})
	checkGameCount(t, db, "play_bets", 6)
	gameSQL(t, db, "UPDATE game_rounds SET closes_at=now() - interval '1 second'")
	raceGames(t, 8, func(_ int) error { return replica().Settle(ctx) })
	if err := s.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	checkGameCount(t, db, "game_rounds WHERE settled_at IS NULL", 3)
	checkGameCount(t, db, "game_rounds WHERE settled_at IS NOT NULL", 3)
	checkGameCount(t, db, "play_ledger WHERE kind='payout'", 6)
	checkGameCount(t, db, "outbox_events", 10)
	checkGameCount(t, db, "play_wallets w WHERE w.balance != (SELECT sum(delta) FROM play_ledger WHERE user_id=w.user_id)", 0)
	for i, user := range users {
		state, err = s.State(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Me.History) != 3 {
			t.Fatalf("history length=%d", len(state.Me.History))
		}
		want := initialPlayCredits - 303
		if i == 0 {
			want += 70
		}
		for _, bet := range state.Me.History {
			want += bet.Paid
			if bet.Game == "dice" {
				rate := 0
				if strings.Contains(bet.Result, "Push") {
					rate = 100
				}
				if strings.Contains(bet.Result, bet.Pick) {
					rate = 195
				}
				if bet.Paid != 101*rate/100 {
					t.Errorf("wrong payout %+v", bet)
				}
			}
		}
		if state.Me.Balance != want {
			t.Fatalf("got %d, want %d", state.Me.Balance, want)
		}
		for _, table := range state.Tables {
			if len(table.Recent) != 1 || table.Recent[0].Total != 202 || table.Recent[0].Players != 2 || len(table.Bets) != 0 {
				t.Fatalf("bad settled table %+v", table)
			}
		}
	}
}

func TestGamesDBSharedWallet(t *testing.T) {
	ctx := t.Context()
	db := testDB(t, "games")
	s := newGamesDB(db, newPrometheusMetrics())
	state, err := s.State(ctx, gameUser)
	if err != nil {
		t.Fatal(err)
	}
	// Leave only one stake in the wallet and race three different games.
	gameSQL(t, db, "UPDATE play_wallets SET balance=100")
	raceGames(t, len(games), func(i int) error {
		table := state.Tables[i]
		q := Request{Game: table.ID, Round: table.Round, Pick: table.Picks[0], Amount: 100}
		_, err := s.PlaceBet(ctx, gameUser, table.ID, q)
		if api, ok := asAPIError(err); ok && api.code == "INSUFFICIENT_FUNDS" {
			return nil
		}
		return err
	})
	checkGameCount(t, db, "play_wallets WHERE balance=0", 1)
	checkGameCount(t, db, "play_commands", 1)
	checkGameCount(t, db, "play_bets", 1)
	checkGameCount(t, db, "play_ledger WHERE kind='bet'", 1)
}

func TestGamesDBBoundedPublicList(t *testing.T) {
	ctx := t.Context()
	db := testDB(t, "games")
	s := newGamesDB(db, newPrometheusMetrics())
	state, err := s.State(ctx, gameUser)
	if err != nil {
		t.Fatal(err)
	}
	// Ensure the requesting player's UUID sorts beyond the public sample.
	gameSQL(t, db, `
        WITH participants AS (
            INSERT INTO play_wallets(user_id,balance)
            SELECT lpad(i::text,32,'0')::uuid, 1000 FROM generate_series(1,110) i
            RETURNING user_id
        )
        INSERT INTO play_bets(game_id, round_no, user_id, pick, amount)
        SELECT game_id, round_no, user_id, 'Spin', 10
        FROM participants CROSS JOIN game_rounds WHERE game_id='slots'`)
	state, err = s.PlaceBet(ctx, gameUser, "visible", Request{Game: "slots", Round: state.Tables[0].Round, Pick: "Spin", Amount: 10})
	if err != nil {
		t.Fatal(err)
	}
	table := state.Tables[0]
	if table.Players != 111 || len(table.Bets) != 100 {
		t.Fatalf("players=%d visible=%d", table.Players, len(table.Bets))
	}
	for _, bet := range table.Bets {
		if bet.Player == state.Me.Name {
			return
		}
	}
	t.Fatal("own bet missing")
}
