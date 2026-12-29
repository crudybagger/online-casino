-- PostgreSQL production schema. Apply through the deployment migration tool;
-- the development server intentionally uses the in-memory adapter.

CREATE TABLE players (
    id UUID PRIMARY KEY,
    display_name TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE guest_sessions (
    token_hash BYTEA PRIMARY KEY,
    player_id UUID NOT NULL REFERENCES players(id),
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE wallet_ledger_entries (
    id UUID PRIMARY KEY,
    player_id UUID NOT NULL REFERENCES players(id),
    amount BIGINT NOT NULL,
    balance_after BIGINT NOT NULL CHECK (balance_after >= 0),
    entry_type TEXT NOT NULL CHECK (entry_type IN ('opening_credit', 'demo_top_up', 'bet_debit', 'settlement_credit')),
    reference_type TEXT NOT NULL,
    reference_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (player_id, reference_type, reference_id)
);

CREATE TABLE game_tables (
    id TEXT PRIMARY KEY,
    round_duration_seconds INTEGER NOT NULL CHECK (round_duration_seconds > 0),
    minimum_stake BIGINT NOT NULL CHECK (minimum_stake > 0),
    maximum_stake BIGINT NOT NULL CHECK (maximum_stake >= minimum_stake)
);

CREATE TABLE game_rounds (
    id UUID PRIMARY KEY,
    table_id TEXT NOT NULL REFERENCES game_tables(id),
    sequence BIGINT NOT NULL,
    closes_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ,
    outcome JSONB,
    total_stake BIGINT NOT NULL DEFAULT 0,
    UNIQUE (table_id, sequence)
);

CREATE TABLE bets (
    id UUID PRIMARY KEY,
    round_id UUID NOT NULL REFERENCES game_rounds(id),
    player_id UUID NOT NULL REFERENCES players(id),
    pick TEXT NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    payout BIGINT,
    result TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (round_id, player_id)
);

CREATE TABLE idempotency_keys (
    player_id UUID NOT NULL REFERENCES players(id),
    operation TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash BYTEA NOT NULL,
    response_status INTEGER NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, operation, idempotency_key)
);

CREATE TABLE outbox_events (
    id UUID PRIMARY KEY,
    event_type TEXT NOT NULL,
    aggregate_key TEXT NOT NULL,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ,
    publish_attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT
);

CREATE INDEX outbox_events_unpublished_idx ON outbox_events (occurred_at) WHERE published_at IS NULL;
CREATE INDEX bets_round_id_idx ON bets (round_id);
CREATE INDEX wallet_ledger_entries_player_id_idx ON wallet_ledger_entries (player_id, created_at DESC);