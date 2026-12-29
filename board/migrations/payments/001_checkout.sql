-- Account IDs are issued by the separate identity database. A checkout can
-- only be reserved for the account resolved by the authenticated session.
CREATE TABLE report_orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    amount_minor integer NOT NULL CHECK (amount_minor > 0),
    currency text NOT NULL CHECK (currency = 'usd'),
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'expired', 'paid', 'refunded')),
    stripe_session text UNIQUE,
    stripe_intent text UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, request_key),
    CHECK ((state IN ('paid', 'refunded')) = (stripe_intent IS NOT NULL)),
    CHECK (state = 'pending' OR stripe_session IS NOT NULL)
);

-- Enforce one active order per account even across replicas and retries
-- with different browser-generated keys.
CREATE UNIQUE INDEX one_active_report ON report_orders(user_id)
    WHERE state IN ('pending', 'paid');

-- Append signed event facts and update the order projection atomically.
-- No checkout URLs, card data, billing addresses or raw webhook bodies.
CREATE TABLE report_events (
    event_id text PRIMARY KEY,
    order_id uuid NOT NULL REFERENCES report_orders(id),
    event_type text NOT NULL CHECK (event_type IN
        ('checkout.session.completed', 'checkout.session.expired', 'charge.refunded')),
    amount_minor integer NOT NULL CHECK (amount_minor >= 0),
    received_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (order_id, event_type, amount_minor)
);
