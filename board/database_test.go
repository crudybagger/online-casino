package main

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// A fresh schema per test lets agents and CI run in parallel. Never reads app DSNs.
func testDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("integration test needs TEST_DATABASE_URL")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL")
	}
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { admin.Close() })
	ns := "test_" + randomRequestID()
	if _, err := admin.Exec("CREATE SCHEMA " + ns); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + ns + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.RuntimeParams["search_path"] = ns
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(12)
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := schema(ctx, db, name, true); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMigrationReplayAndDrift(t *testing.T) {
	for _, name := range domains {
		t.Run(name, func(t *testing.T) {
			db := testDB(t, name)
			for _, apply := range []bool{true, false} {
				if err := schema(t.Context(), db, name, apply); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec("UPDATE board_schema SET digest='modified'"); err != nil {
				t.Fatal(err)
			}
			if err := schema(t.Context(), db, name, true); err == nil {
				t.Fatal("accepted migration drift")
			}
		})
	}
}
