-- This database holds play credits only. The users database owns the account
-- identity. No credentials, real-money amounts or payment IDs belong here.
CREATE TABLE play_wallets (
    user_id uuid PRIMARY KEY,
    alias_id bigint GENERATED ALWAYS AS IDENTITY UNIQUE NOT NULL,
    balance bigint NOT NULL CHECK (balance >= 0),
    seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX play_wallets_seen ON play_wallets (seen_at);

CREATE TABLE game_rounds (
    game_id text NOT NULL,
    round_no bigint NOT NULL,
    closes_at timestamptz NOT NULL,
    settled_at timestamptz,
    result text,
    payout_rates jsonb,
    players integer NOT NULL DEFAULT 0 CHECK (players >= 0),
    total bigint NOT NULL DEFAULT 0 CHECK (total >= 0),
    PRIMARY KEY (game_id, round_no),
    CHECK ((settled_at IS NULL AND result IS NULL AND payout_rates IS NULL)
        OR (settled_at IS NOT NULL AND settled_at >= closes_at AND result IS NOT NULL AND payout_rates IS NOT NULL))
);
CREATE UNIQUE INDEX game_one_open_round ON game_rounds (game_id) WHERE settled_at IS NULL;

CREATE TABLE play_bets (
    game_id text NOT NULL,
    round_no bigint NOT NULL,
    user_id uuid NOT NULL REFERENCES play_wallets,
    pick text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    paid bigint CHECK (paid >= 0),
    settled_at timestamptz,
    PRIMARY KEY (game_id, round_no, user_id),
    FOREIGN KEY (game_id, round_no) REFERENCES game_rounds,
    CHECK ((paid IS NULL) = (settled_at IS NULL))
);
CREATE INDEX play_bets_history ON play_bets (user_id, settled_at DESC) WHERE settled_at IS NOT NULL;

CREATE TABLE play_ledger (
    entry_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES play_wallets,
    kind text NOT NULL CHECK (kind IN ('opening', 'top_up', 'bet', 'payout')),
    reference text NOT NULL,
    delta bigint NOT NULL,
    balance_after bigint NOT NULL CHECK (balance_after >= 0),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (user_id, kind, reference),
    CHECK ((kind = 'bet' AND delta < 0)
        OR (kind IN ('opening', 'top_up') AND delta > 0)
        OR (kind = 'payout' AND delta >= 0))
);
CREATE INDEX play_ledger_history ON play_ledger (user_id, entry_id DESC);

CREATE TABLE play_commands (
    user_id uuid NOT NULL REFERENCES play_wallets,
    operation text NOT NULL CHECK (operation IN ('bet', 'top_up')),
    command_key text NOT NULL CHECK (octet_length(command_key) BETWEEN 1 AND 128),
    request jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, operation, command_key)
);

CREATE TABLE outbox_events (
    id uuid PRIMARY KEY,
    event_type text NOT NULL,
    aggregate_key text NOT NULL,
    payload jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    published_at timestamptz
);
CREATE INDEX outbox_events_unpublished ON outbox_events (occurred_at) WHERE published_at IS NULL;
