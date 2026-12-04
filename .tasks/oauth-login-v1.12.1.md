# OpenID Connect email login v1.12.1

Date: 2026-12-03. Branch: `dev_1.12.1` in both backend and frontend repositories.

## Scope and decisions

- Map the request to REQ-023 and OAUTH-001 through OAUTH-007.
- Add one configurable OpenID Connect provider; keep password and email-code login unchanged.
- Link an existing account using a verified email from a trusted issuer, then bind the provider issuer and subject.
- Use Authorization Code, PKCE S256, state, nonce, a browser-only callback cookie, and existing DateMe sessions.
- Store no provider token. Add migration 0004 for short-lived transactions and hashed identity bindings.

## Verification targets

- Configuration boundaries and disabled-provider behavior.
- Authorization URL state, nonce, callback, and PKCE parameters.
- Discovery, token exchange, JWKS signature, issuer, audience, expiry, verified email, and nonce enforcement.
- Browser binding, expiry, one-time callback consumption, concurrent first login, stable subject behavior, and identity conflict handling in isolated MySQL integration.
- Backend format/vet/test/build and frontend TypeScript/build.

## Current evidence

- Backend format, vet, tests, and build passed using `scripts/dev.ps1 check`
  and `scripts/dev.ps1 build`.
- Frontend TypeScript and production build passed using `npm run build`.
- The full `scripts/dev.ps1 integration` suite passed against a disposable,
  loopback-only MySQL 8.4.13 container. The OIDC integration case also passed
  ten consecutive runs using `go test ./internal/service -run '^TestApplicationMySQLIntegration$/^OIDC_verified_email' -count=10`.
- The protocol test uses a local discovery, token, and JWKS provider.
- Live provider credentials and a public HTTPS callback remain deployment inputs.

## Login form follow-up

- REQ-001 moves the password and email-code switch to the login footer,
  puts the visibility icon inside the password input, and centers submit labels.
- Registration requires six Unicode code points and allows up to 256 UTF-8 bytes.
- Backend `scripts/dev.ps1 check` passed with password-boundary coverage, and
  `go build -trimpath ./cmd/dateme` produced a binary in a temporary directory.
  The frontend TypeScript and Vite production build passed with temporary output.

## Google registration follow-up

On 2026-12-04, REQ-023 and OAUTH-008 added a completion form that requires a
display name and a DateMe password after Google verifies a new email. Apply
migration 0005 to store expiring registration credentials.

- Backend `scripts/dev.ps1 check` and binary build passed. Frontend TypeScript
  and Vite production build passed with temporary output.
- The full `scripts/dev.ps1 integration` suite passed against a disposable
  MySQL 8.4.13 database. The new case covers missing and expired credentials,
  password validation, one-time completion, an email collision, default
  availability, and later sign-in by Google identity or password.
- The live Google flow and the running DateMe database were outside this check.
