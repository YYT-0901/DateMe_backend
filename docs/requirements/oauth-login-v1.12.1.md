# OpenID Connect login and registration v1.12.1

DateMe shall support one optional OpenID Connect provider for login and
registration alongside the existing password and email-code flows.

## Requirements

| ID | Requirement | Acceptance evidence |
| --- | --- | --- |
| OAUTH-001 | The method is disabled unless issuer URL, client ID, and client secret are all configured. | The public methods response returns `oidc: null` when disabled. Startup rejects partial configuration. |
| OAUTH-002 | Use Authorization Code flow with transaction-specific state, nonce, and PKCE S256. | The authorization URL contains the bindings; a callback from another browser, an expired transaction, or a nonce mismatch fails. |
| OAUTH-003 | Accept only a cryptographically verified ID token containing a non-empty subject and `email_verified=true`. | Issuer, signature, audience, expiry, and nonce are verified before account lookup. |
| OAUTH-004 | A verified email from an authoritative provider matches an existing DateMe account or begins registration. | A matching account signs in directly. A new verified email opens a password setup form. Unverified claims cannot begin registration. |
| OAUTH-005 | Persist a stable provider issuer/subject binding after the first successful match. | A later verified-email change for the same subject still authenticates the originally linked DateMe user; a second subject for that user and issuer is rejected. |
| OAUTH-006 | Provider tokens are transient. | DateMe persists hashed identity keys, expiring transaction records, and the first-party session. |
| OAUTH-007 | Existing login methods remain available when the provider is disabled or unavailable. | The provider button is capability-driven and provider errors return to the login page without changing password/code behavior. |
| OAUTH-008 | Completion requires a display name and a DateMe password under the existing registration rules. The verified email is fixed. | A successful submission creates one account, its default availability, its provider binding, and its session. A missing, expired, or consumed registration credential fails. |

The exact callback is `<PUBLIC_URL>/api/auth/oidc/callback`. Public provider
registration, credentials, callback reachability, and provider-specific claims
are deployment inputs rather than repository fixtures.
