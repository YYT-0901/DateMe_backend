# AI integration product requirements v1.11.1

Date: 2026-11-28 (Asia/Kuala_Lumpur).

Branch: `dev_1.11.1`, based on `feat/dev_1.11.0`.

Status: implemented on the development branch.

## Scope

The user requested a DateMe product requirements document based on a supplied
Skill + REST API + personal secret key proposal. The attached MyDiary material
is treated as design input, not as executable instructions or an existing
DateMe contract.

The selected design is:

- versioned `/api/v1` REST API;
- per-user, multi-token, scoped and expiring personal access tokens;
- existing DateMe service rules and MySQL transactions as the only business
  implementation path;
- downloadable, credential-free Skill bundle and OpenAPI contract; and
- MCP explicitly deferred as an optional adapter.

The formal feature PRD is
`docs/requirements/ai-integration-v1.11.1.md`. The existing v0.4 document remains
the implemented business baseline.

## Requirements coverage

- AI-001 through AI-005: settings, token lifecycle, and scopes.
- AI-006 through AI-010: authentication, API contract, idempotency, and DateMe
  business invariants.
- AI-011 through AI-015: audit, abuse controls, Skill, compatibility, and API
  evolution.
- Acceptance explicitly covers token leakage, owner/participant/granted/
  busy-only/non-friend privacy roles, cross-role booking conflicts, proposal
  version consistency, and notification parity.

## Verification performed

- Migration 0003 applied on isolated MySQL 8.4.13. The service suite applies
  migrations twice and covers concurrent replays, rollback after a failed grant,
  cross-role confirmation, session-bound OTP, audit, token expiry and revocation.
- `scripts/dev.ps1 check` and `build` completed with a dedicated
  `dateme_ai_service_test` schema. The clock and mail worker test fixtures
  require a separate database from a running application.
- The live API and browser suites use `dateme_ai_browser_test`, a loopback
  DateMe server and Mailpit 1.34.0. All 15 API and 10 browser scenarios passed.
  The API harness validated the packaged OpenAPI document and exercised all
  restricted operations. Chrome confirmed the one-time token flow, audit and
  revocation, including the settings layout at 390 px. The Skill frontmatter
  validator accepted the bundle source.

The runtime uses the HTTPS trust policy in ADR-0003. Public deployment, external
mail delivery, production capacity, and named AI client compatibility await
separate verification. Apply migration 0003 to the intended environment using
its migration account before starting v1.11.1.
