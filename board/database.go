package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations
var migrations embed.FS

var domains = [...]string{"accounts", "games", "payments"}

type databases map[string]*sql.DB

func (dbs databases) close() {
	for _, db := range dbs {
		db.Close()
	}
}

// An empty configuration is the explicit development-only guest fallback.
// The migration ledger below catches URLs that point to another domain.
func openDatabases(ctx context.Context, production bool) (databases, error) {
	dbs := databases{}
	success := false
	defer func() {
		if !success {
			dbs.close()
		}
	}()
	for _, domain := range domains {
		key := strings.ToUpper(domain) + "_DATABASE_URL"
		raw := os.Getenv(key)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || len(u.Path) < 2 {
			return nil, fmt.Errorf("%s must be a PostgreSQL URL with a database name", key)
		}
		cfg, err := pgx.ParseConfig(raw)
		if err != nil {
			return nil, fmt.Errorf("cannot parse %s", key)
		}
		if production && (u.Query().Get("sslmode") != "verify-full" || cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify || len(cfg.Fallbacks) > 0) {
			return nil, fmt.Errorf("%s requires sslmode=verify-full", key)
		}
		cfg.ConnectTimeout = 5 * time.Second
		cfg.RuntimeParams["application_name"] = "rollroom-" + domain
		cfg.RuntimeParams["statement_timeout"] = "10000"
		cfg.RuntimeParams["idle_in_transaction_session_timeout"] = "15000"
		db := stdlib.OpenDB(*cfg)
		db.SetMaxOpenConns(12)
		db.SetMaxIdleConns(4)
		db.SetConnMaxIdleTime(2 * time.Minute)
		db.SetConnMaxLifetime(30 * time.Minute)
		dbs[domain] = db
		if err := db.PingContext(ctx); err != nil {
			return nil, fmt.Errorf("cannot connect to %s database", domain)
		}
	}
	if len(dbs) == 0 && !production && os.Getenv("STRIPE_SECRET_KEY") == "" && os.Getenv("STRIPE_WEBHOOK_SECRET") == "" {
		return nil, nil
	}
	if len(dbs) != len(domains) {
		return nil, errors.New("set ACCOUNTS_DATABASE_URL, GAMES_DATABASE_URL and PAYMENTS_DATABASE_URL together")
	}
	success = true
	return dbs, nil
}

// Each database identifies its domain inside the same transaction as its DDL.
// Applying schema changes is an explicit release step. Servers only verify them.
func schema(ctx context.Context, db *sql.DB, domain string, apply bool) error {
	files, err := fs.Glob(migrations, "migrations/"+domain+"/*.sql")
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no migrations for %s", domain)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !apply})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if apply {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(293613537)"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS board_schema (
    file text PRIMARY KEY, digest text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
	}
	var foreign bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT FROM board_schema WHERE file NOT LIKE $1)", "migrations/"+domain+"/%").Scan(&foreign); err != nil {
		return err
	}
	if foreign {
		return fmt.Errorf("%s needs its own database", domain)
	}
	for _, file := range files {
		sqlBytes, err := migrations.ReadFile(file)
		if err != nil {
			return err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(sqlBytes))
		var previous string
		err = tx.QueryRowContext(ctx, "SELECT digest FROM board_schema WHERE file=$1", file).Scan(&previous)
		switch {
		case errors.Is(err, sql.ErrNoRows) && apply:
			if _, err = tx.ExecContext(ctx, string(sqlBytes)); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO board_schema(file,digest) VALUES ($1,$2)", file, digest); err != nil {
				return err
			}
		case err != nil:
			return fmt.Errorf("verify %s: %w", file, err)
		case previous != digest:
			return fmt.Errorf("applied migration changed: %s", file)
		}
	}
	return tx.Commit()
}

// deploy/ and Compose provision these roles before running the migration job.
// Grant only the operations used by each runtime. Journal rows are append-only.
var runtimeGrants = map[string]string{
	"accounts": `
 GRANT SELECT ON board_schema TO rollroom_accounts;
 GRANT SELECT, INSERT ON users TO rollroom_accounts;
 GRANT SELECT, INSERT, UPDATE, DELETE ON account_sessions, auth_limits TO rollroom_accounts;`,
	"games": `
 GRANT SELECT ON board_schema TO rollroom_games;
 GRANT SELECT, INSERT, UPDATE ON play_wallets, game_rounds, play_bets TO rollroom_games;
 GRANT SELECT, INSERT ON play_commands TO rollroom_games;
 GRANT INSERT ON play_ledger, outbox_events TO rollroom_games;
 GRANT USAGE ON SEQUENCE play_wallets_alias_id_seq, play_ledger_entry_id_seq TO rollroom_games;`,
	"payments": `
 GRANT SELECT ON board_schema TO rollroom_payments;
 GRANT SELECT, INSERT, UPDATE ON report_orders TO rollroom_payments;
 GRANT INSERT ON report_events TO rollroom_payments;`,
}
