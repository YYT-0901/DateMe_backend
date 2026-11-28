# ADR-0003 Agent API credentials and transactions

Implemented on the v1.11.1 development branch on 2026-11-28.

The browser uses its current session and CSRF checks for token management.
Token issuance requires an email challenge bound to the signed-in session and
purpose. The external API uses its own Bearer scope check and the token owner
as the business actor. Rotation issues a new credential. Changing the
dedicated verifier key or its fallback `APP_SECRET` invalidates affected tokens.

Agent data access uses the same business checks and field projections as the
browser. The bounded calendar projection omits internal identifiers from
busy-only entries. Every valid token can read its capabilities from `/me`.
The owner profile is included only with `profile:read`.

Agent writes acquire a durable idempotency row by owner, operation, and key
hash before invoking the existing business methods. The transaction uses
READ COMMITTED so booking reads made after acquiring the existing participant
locks see current occupancy. Success commits the business change, notifications,
and replay result together. A savepoint rolls back partial work on a terminal
business rejection before caching the rejection. Database failures roll back
the entire attempt. Entries are retained until a broader retention policy is
set. The same approach provides an idempotent response after a lost connection.

The external API is HTTPS-only outside local development. A loopback TLS
terminator is trusted only when explicitly configured and the request matches
the configured public host. Persisted audit events exclude headers and business
content. Structured logs provide request-level latency and outcome data for
aggregation, including when the audit database is temporarily unavailable.

The embedded Skill archive is generated from the agent route registry and
static usage guides. Its published checksum covers only public content. The
agent uses the base URL shown in the user's DateMe settings.
