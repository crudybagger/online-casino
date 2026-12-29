# Current release context

The authenticated Compose path is the reference integration environment.
The single-process guest demo still runs independently. Production requires
three owner/runtime pairs, a private HTTPS origin and verified database TLS.
The [runbook](../docs/private-board.md) owns release and rollback steps.

When extending a domain, read its account, game or payment notes under
board/ and check the corresponding migration, API and tests together.
Add a migration instead of editing applied SQL. Include a cross-replica
test for shared state and update runtimeGrants for new database operations.
Record verification and remaining release risks in progress.md.

Pending operator checks include sandbox provider configuration, private
ingress, backup restoration, capacity measurements and eligibility review.
Keep checkout in test mode pending explicit merchant clearance. Preserve
the research-only credit boundary.
