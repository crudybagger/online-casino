# Participant accounts

With all three databases configured, the board uses `ACCOUNTS_DATABASE_URL`
for participant identity, consent, sessions and rate limits. Run the board
migrations before startup. Only the opaque user UUID crosses into game and
payment records. Keep email, credentials and raw cookies out of telemetry.

| Endpoint | JSON request | Success |
| --- | --- | --- |
| POST /api/v1/accounts | `email`, `password`, `adult: true`, `terms: true` | 201, profile and new session |
| POST /api/v1/login | `email`, `password` | 200, profile and new session |
| GET /api/v1/me | None | 200, profile |
| POST /api/v1/logout | `{}` | 200, current session revoked |

A profile contains `id` and `email`. Send JSON from the same origin. On 401,
prompt the participant to sign in again. On 429, wait before retrying.

## Identity rules

- Email is a case-insensitive ASCII login identifier. Passwords contain
  15–128 Unicode characters and must contain a non-whitespace character.
  Each credential uses a 16-byte random salt and Argon2id v19 with 19 MiB,
  two iterations and one lane. Budget for up to two concurrent hashes per
  process in addition to the application's other memory requirements.
- The research-v1 agreement requires adulthood and consent to the private
  research terms. The server stores its version and both timestamps.
  Self-attestation does not verify age, identity or legal eligibility.
- A successful login rotates the session presented by this browser.
  Independent browser sessions remain active. The server stores only a
  SHA-256 digest of a random 256-bit bearer token. Sessions expire after
  24 hours even if the cookie remains. Production requires HTTPS for the
  host-only, HttpOnly, SameSite=Lax, Secure cookie.
- All replicas share fixed 15-minute limits of 10 validly formed attempts
  per email and 300 per TCP peer across signup and login. Failed and
  successful attempts both count. Forwarded headers are ignored. If using
  a proxy, size the shared peer limit for expected traffic and add per-client
  throttling at the trusted edge. Successful logins and registrations remove
  expired rows in bounded batches. Monitor table growth and schedule extra
  pruning if traffic includes many failures.

## Operational scope

Keep the service on a trusted research network. Signup can reveal a duplicate
email through HTTP 409. This flow has no email verification, password reset
or MFA. Never infer ownership of an inbox from the stored address. Before
expanding access, integrate a verified identity provider and recovery policy,
establish retention and deletion procedures across the three databases, and
review privacy and eligibility obligations. Keep the agreement text and
stored version in sync when changing consent.

From `board/`, run `go test -race -count=1 -run '^TestAccount' -v ./...`.
Set `TEST_DATABASE_URL` to an isolated PostgreSQL test database first to
include multi-replica, concurrency and session lifecycle checks.
