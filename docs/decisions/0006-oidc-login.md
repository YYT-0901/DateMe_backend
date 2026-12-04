# ADR-0006: OpenID Connect verified-email login

Status: accepted, 2026-12-03. Registration added 2026-12-04.

## Decision

Implement the requested email OAuth login as a single configurable OpenID
Connect provider. Use Authorization Code flow, PKCE S256, browser-bound state,
and an ID-token nonce. Verify the ID token through provider discovery and JWKS.

First-time linking requires a verified email from an authoritative provider.
DateMe matches an existing account or starts registration. Subsequent sign-ins
use the hashed issuer and subject binding. The database permits one subject
per user and issuer.

DateMe requests only `openid email` and discards provider tokens after identity
verification. For registration, the callback issues a separate HTTP-only
cookie with a 10-minute lifetime. A successful submission consumes its record
and writes the user, initial availability, identity binding, and session in the
same transaction. For Google, first-time linking and registration require Gmail
or a verified Google Workspace account. See [Google's backend authentication guide](https://developers.google.com/identity/sign-in/web/backend-auth).

## Consequences

- Provider discovery and token exchange are external dependencies of the
  optional login and registration method. Password and email-code login remain
  local.
- Deployment must register the exact callback and verify the provider's email
  claim behavior. A repository test provider proves protocol handling but not a
  real vendor connection.
- Migration 0004 adds authorization transactions and identity bindings.
  Migration 0005 adds expiring signup records.
