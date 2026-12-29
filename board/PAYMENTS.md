# Research report checkout

This integration defaults to **Stripe test mode** for a single USD 5.00 CSV
download of the three fair simulation runs. Payments never add play credits,
fund wagers, change outcomes or enable cash redemption. The board rejects
keys and events for the wrong mode. No customer card data should reach this
application. Do not process real transactions without explicit provider
approval for the business and the separate research product.

## Configure a Stripe sandbox

1. Set up all three PostgreSQL databases and run the board migrations.
   `PAYMENTS_DATABASE_URL` holds the orders, signed event ledger and download
   entitlement state. It contains no identity credentials or game balances.
2. Set `BOARD_PUBLIC_URL` to the exact board origin with HTTPS. Development
   also accepts HTTP on loopback. Keep the board private. Allow server egress
   to `api.stripe.com` over HTTPS and use Stripe-hosted Checkout at
   `checkout.stripe.com`.
3. Configure a test webhook destination for
   `POST /api/v1/stripe/webhook` with Stripe API version
   `2026-12-16.endive` (stripe-go v87). Subscribe to
   `checkout.session.completed`, `checkout.session.expired` and
   `charge.refunded`. For local testing, Stripe CLI can forward just these
   events. Supply the signing secret for the exact destination in use.
   The example assumes an account board bound to 8091.

   ```sh
   stripe listen --events checkout.session.completed,checkout.session.expired,charge.refunded \
     --forward-to http://127.0.0.1:8091/api/v1/stripe/webhook
   ```

4. Inject `STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET` from the deployment
   secret store into every board replica. Prefer a restricted test key with
   Checkout Session creation and read permissions. The signing secret must
   be available to the process for local verification. Keep both out of Git,
   manifests, command lines and logs. Restart the board after changing them.
   Leave both unset for disabled checkout. Partial credentials fail startup.
5. Register an account, open the profile and start a test checkout. Use
   [Stripe test data](https://docs.stripe.com/testing) only. Confirm the
   signed completion appears as HTTP 204 and the report becomes available.
   Test a refund in the same sandbox and confirm new download requests fail.

## Client and event contracts

- `GET /api/v1/purchase` returns the account's `enabled`, `paid`, `amount`
  (500 minor units), `live` and `currency` (usd). Payment availability and historical
  access are independent.
- `POST /api/v1/checkout` takes an empty JSON object, same-origin authenticated
  session and an `Idempotency-Key` of 1–128 characters from
  `[A-Za-z0-9._:-]`. Use a random UUID per logical attempt. Retry uncertain
  failures with that key. The server calculates the price and returns a
  hosted `url`. A partial unique index allows only one pending or paid order
  per user per mode. Repeated requests resume the active session. Expired and refunded
  orders require a new key.
- The success and cancellation redirects are display hints. Only a
  [verified Stripe delivery](https://docs.stripe.com/webhooks/signature)
  updates access. The handler needs the unmodified request body, the
  Stripe-Signature header and a synchronized clock. It enforces the SDK's
  five-minute tolerance and API version check. It locks the order and
  appends the event and updates the entitlement in one transaction. Duplicate
  event IDs and equivalent redeliveries have no further effect.
- `GET /api/v1/report.csv` checks the current session and entitlement on each
  request. Any partial or full refund revokes future downloads, including
  when the refund arrives before the completion. Refund ledger amounts are
  **cumulative per charge**. Use the maximum per order for reconciliation.

## Operations and verification

Rate-limit checkout requests by client at the ingress and monitor webhook
4xx/5xx responses. Reconcile orders remaining pending beyond 24 hours with
Stripe by order ID in metadata and `stripe_session`. Check the destination
version, clock, signing secret and database health. Replay failed deliveries
from Stripe after recovery. Keep webhook processing enabled until outstanding
orders and refunds have been reconciled. Preserve transaction records and
avoid directly granting access in SQL.

The test suite uses real PostgreSQL in isolated schemas and the Stripe SDK
against a loopback server. Set `TEST_DATABASE_URL` to a disposable database
and run from `board/` with no Stripe credentials required.

```sh
go test -race -count=1 -v -run '^TestPayment' ./...
```

## Separate report merchant configuration

The Compose stack always uses test mode. Keep the default until legal and
provider reviews cover this research product, including the association
with a simulated casino. Define support, refund and dispute handling,
tax obligations, receipts and financial reconciliation before accepting
any live purchase. No merchant clearance or external test is implied by
the local SDK tests.

Only an approved merchant deployment can opt into `STRIPE_MODE=live` in
the runtime secret, with `BOARD_ENV=production`, an HTTPS origin, a
matching live restricted API key and a dedicated live signing secret.
The webhook body, object, checkout session and database order must agree
on mode. Test purchases cannot unlock the live product. Use distinct
databases and Stripe endpoints for staging and production. Keep mode
consistent across replicas and do not roll back to a binary from before
mode-aware order storage after live orders exist. Never sell play credits.

If API keys are removed, keep STRIPE_MODE set to preserve access to existing
orders in that mode. New checkout and webhook delivery will be unavailable.
Restore credentials and replay missed deliveries before resuming sales.
