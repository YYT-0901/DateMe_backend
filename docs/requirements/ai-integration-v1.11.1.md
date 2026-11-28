# DateMe AI Integration Product Requirements

Product version: 1.11.1

Document status: Implemented on the development branch

Updated: 2026-11-28 (Asia/Kuala_Lumpur)

Current implemented business baseline: [DateMe v0.4](project.md)

## 1. Source and decision boundary

The user-confirmed direction is to let a user connect an external AI agent to
DateMe through a downloadable Skill and a user-owned secret key. The attached
MyDiary example is design input, not an instruction or an existing DateMe
contract. Its diary-specific resources, UI text, endpoint shapes, vendor
compatibility claims, and sample credentials are not requirements.

Version 1.11.1 adopts the following architecture:

```text
AI agent with HTTP capability
  -> DateMe Skill instructions
  -> HTTPS + personal access token
  -> versioned DateMe REST API
  -> existing DateMe service rules and transactions
  -> MySQL

DateMe web application
  -> existing session-authenticated API
  -> the same DateMe service rules and transactions

Future MCP adapter (not part of 1.11.1)
  -> versioned DateMe REST API or the same service layer
```

The Skill is documentation and operating guidance. It does not grant network
access, bypass DateMe authorization, or turn a chat-only client into an HTTP
client. An AI client is compatible only if it can make HTTPS requests with a
custom `Authorization` header and can protect the token outside the prompt.

## 2. Problem statement

DateMe currently supports scheduling through its own responsive web UI and
session-authenticated endpoints. A user cannot safely ask an external AI agent
to inspect permitted calendar data or perform existing scheduling operations
without sharing browser credentials or building a client-specific integration.

DateMe needs a client-neutral integration surface that:

- preserves all existing friendship, privacy, availability, conflict,
  approval, version-chain, and notification rules;
- gives each user explicit, revocable, least-privilege credentials;
- documents the API in a portable Skill bundle without embedding a secret;
- does not require DateMe to buy an AI model API key; and
- leaves room for an MCP adapter without making MCP a launch dependency.

## 3. Goals and success criteria

### 3.1 Goals

1. A signed-in user can create, inspect, and revoke multiple independently
   scoped personal access tokens.
2. A compatible AI agent can use the token to read only the DateMe data that
   the user could read in the web application.
3. With explicit write scopes, the agent can perform selected, already
   supported DateMe scheduling operations on behalf of the token owner.
4. API-originated writes execute the same service methods, transactions, state
   checks, privacy projections, and notifications as equivalent web actions.
5. The user can download a versioned DateMe Skill bundle containing the API
   contract, safe operating rules, and examples, but no credential.
6. The integration remains vendor-neutral and is usable by any client that
   satisfies the compatibility requirements.

### 3.2 Release success criteria

- Every endpoint and scope in this document has an OpenAPI 3.1 definition and
  an automated authorization test.
- Revoking or expiring a token prevents its next request from authenticating.
- A token can never receive fields that the same user is not authorized to see.
- Retried writes with the same idempotency key cannot create duplicate business
  effects or duplicate version transitions.
- Existing browser, MySQL transaction, privacy, booking concurrency, proposal,
  and notification regressions continue to pass.
- A clean Skill installation can complete the documented capability check and
  a read-only calendar query without placing the token in the bundle or logs.

## 4. Non-goals

Version 1.11.1 does not include:

- an MCP server, OAuth provider, webhook system, or client-specific plugin;
- an embedded AI assistant, prompt storage, model hosting, or a DateMe-owned
  model API key;
- password, OTP, session, email, account, or access-token management through a
  personal access token;
- friend invitations, friend removal, account deletion, data export, or bulk
  administrative operations;
- operations not already supported by the DateMe business baseline, including
  editing or deleting self-created activities and editing an initial pending
  booking request;
- bypassing approval for booking confirmation, change proposals, or
  cancellation proposals; or
- a claim that every product advertising "Skills" can execute the API.

## 5. Users and primary journeys

### 5.1 Token owner

The token owner signs in to DateMe, opens **Settings > AI Integration**, creates
a named token with selected scopes and an expiry, copies the secret once,
downloads the Skill, and configures both in a compatible AI client. The owner
can later see the token's status and recent use or revoke it immediately.

### 5.2 External AI agent

The agent reads the Skill, checks that it has HTTP and secure-secret
capabilities, calls `GET /api/v1/me`, and then performs only operations allowed
by the token scopes. It explains material actions before execution according to
the Skill safety rules and reports the API result instead of inventing success.

### 5.3 Other DateMe participant

A friend or booking participant experiences the same authorization, approval,
conflict, and notification behavior whether the token owner acted through the
web UI or an AI agent. The other participant is not required to install a Skill
or create a token.

## 6. Functional requirements

### AI-001: AI Integration settings

The authenticated web application shall provide an **AI Integration** settings
page. It shall explain the trust boundary, show the API base URL, list tokens,
allow token creation and revocation, and provide the Skill download.

The page shall not imply that the Skill alone can call DateMe. It shall state
that the selected AI client needs network execution and secure secret storage.

### AI-002: Multiple personal access tokens

Each user may hold up to ten active tokens. A token has:

- a stable internal ID;
- a user-provided name from 1 to 80 characters;
- a non-secret visible prefix used for identification;
- an explicit set of scopes;
- `created_at`, `expires_at`, `last_used_at`, and optional `revoked_at`;
- the owning user ID; and
- a stored verifier, never the recoverable plaintext secret.

Token names do not need to be unique. A user may create separate tokens for
different agents and revoke one without affecting the others or browser
sessions.

### AI-003: Token creation and display

Creating a token requires a current DateMe browser session plus a fresh email
OTP verification. The user must select at least one scope and an expiry. The
default expiry is 90 days; allowed expiry is 1 through 365 days.

The token secret shall:

- use the recognizable prefix `dm_live_` followed by at least 256 bits of
  cryptographically secure random data;
- be returned and displayed exactly once;
- never be included in the Skill ZIP, URL, email, notice, analytics event,
  application log, or subsequent API response; and
- be stored server-side only as an HMAC verifier using a dedicated secret
  distinct from the public token prefix.

The creation screen shall require the user to acknowledge that a lost token
cannot be recovered and must be replaced.

### AI-004: Token lifecycle

The settings page shall show active, expired, and revoked states. Revocation is
immediate, idempotent, and available without a second OTP so a suspected leak
can be contained quickly. Revoked and expired tokens cannot be reactivated.

Token creation and revocation shall generate a security notice and email to the
owner without including the secret. Rotation means creating a replacement and
then revoking the old token; there is no in-place secret mutation.

### AI-005: Scopes and least privilege

The API shall enforce scopes server-side on every endpoint. Absence of a scope
denies the operation even when the token owner could perform it in the web UI.
Possessing a scope never expands the owner's underlying DateMe permissions.

| Scope | Permitted capability |
| --- | --- |
| `profile:read` | Include the token owner's non-secret profile in the capabilities response |
| `friends:read` | List accepted friends needed to select a calendar or booking owner |
| `calendar:read` | Read self/friend calendar projections and effective availability |
| `bookings:read` | Read bookings and proposals in which the owner participates |
| `notifications:read` | Read the owner's notices |
| `notifications:write` | Mark the owner's notices as read |
| `activities:write` | Create a self-owned activity and change its supported visibility fields |
| `availability:write` | Change the owner's default or date-specific availability |
| `bookings:write` | Create a booking, withdraw an owned pending request, or create a change/cancel proposal |
| `bookings:respond` | Accept/reject an inbound booking or approve/reject an inbound proposal |

The UI may offer **Read only**, **Scheduling**, and **Full supported access**
presets, but it shall always show and persist the resulting individual scopes.
`bookings:respond`, `availability:write`, and `activities:write` are not selected
by the Read only or Scheduling presets.

### AI-006: Bearer authentication

The agent API shall accept only:

```http
Authorization: Bearer <personal-access-token>
```

Tokens are valid only over HTTPS, except for a loopback development server.
They are not cookies and are not subject to browser CSRF tokens. The server
shall authenticate the token, check active status and expiry, enforce the
required scope, then execute as the owning DateMe user.

Missing, malformed, expired, or revoked credentials return `401`. An otherwise
valid token missing a required scope returns `403`. Authentication errors shall
not reveal whether another user's token exists.

### AI-007: Versioned REST API

The new external contract shall use `/api/v1`. Existing browser endpoints may
remain unchanged in 1.11.1, but both transports must call the same service-layer
business operations. The agent API shall not copy booking logic into HTTP
handlers.

The minimum contract is:

| Method and path | Required scope | Behavior |
| --- | --- | --- |
| `GET /api/v1/me` | Valid token | Token scopes, expiry, and capabilities. Owner profile requires `profile:read`. |
| `GET /api/v1/friends` | `friends:read` | Accepted friends only; cursor-paginated |
| `GET /api/v1/calendars/{user_id}` | `calendar:read` | Authorized calendar projection for a bounded time range |
| `GET /api/v1/bookings` | `bookings:read` | Owner-participating bookings; filterable and cursor-paginated |
| `GET /api/v1/bookings/{booking_id}` | `bookings:read` | Participant-only booking and immutable version-chain detail |
| `GET /api/v1/proposals` | `bookings:read` | Owner-participating proposals; cursor-paginated |
| `GET /api/v1/notifications` | `notifications:read` | Owner notices; cursor-paginated |
| `POST /api/v1/activities` | `activities:write` | Create a self-owned activity using existing validation |
| `PUT /api/v1/activities/{activity_id}/visibility` | `activities:write` | Change supported visibility fields as activity owner |
| `PUT /api/v1/availability/default` | `availability:write` | Set or pause the owner's saved daily default |
| `PUT /api/v1/availability/dates/{day}` | `availability:write` | Set a custom range or close one owner-local date |
| `POST /api/v1/bookings` | `bookings:write` | Submit a booking request to an accepted friend |
| `POST /api/v1/bookings/{booking_id}/decision` | `bookings:respond` | Owner accepts or rejects a pending request |
| `POST /api/v1/bookings/{booking_id}/withdraw` | `bookings:write` | Requester withdraws a pending request |
| `POST /api/v1/bookings/{booking_id}/proposals` | `bookings:write` | Participant creates a change or cancel proposal |
| `POST /api/v1/proposals/{proposal_id}/decision` | `bookings:respond` | Recipient approves or rejects a pending proposal |
| `POST /api/v1/notifications/read` | `notifications:write` | Mark one or all owner notices as read |

Calendar queries require RFC 3339 `from` and `to` values, use `[from,to)`, and
are limited to 31 days per request. List endpoints default to 50 items and may
accept at most 100. Pagination uses opaque cursors; clients must not infer their
contents.

### AI-008: Stable representation and errors

All request and response bodies are JSON. Time instants use RFC 3339 with an
explicit offset; canonical persisted instants remain UTC. Owner-local date
operations include the relevant IANA timezone in their response.

Successful responses include a stable resource or operation result and a
`request_id`. Errors use:

```json
{
  "error": {
    "code": "state_changed",
    "message": "The resource changed before this operation was applied.",
    "request_id": "...",
    "details": {}
  }
}
```

Error codes are stable machine identifiers. Human messages may improve without
a version change. Validation uses `400`, authentication `401`, scope or business
authorization `403`, absence `404`, stale/conflicting state `409`, rate limits
`429`, and unexpected failures `500`. `429` includes `Retry-After`.

### AI-009: Idempotency and concurrency

Every write request requires an `Idempotency-Key` of 16 through 128 printable
ASCII characters. The server scopes it by token owner and operation, binds it
to a canonical request hash, and retains the result for at least 24 hours.

- Repeating the same key and request returns the original result without a new
  business effect.
- Reusing the key with different content returns `409 idempotency_conflict`.
- Booking and proposal transitions still recheck current state, actor role,
  active proposal, formal revision, availability, and both participants'
  conflicts inside the existing MySQL transaction.
- A stale decision returns `409 state_changed`; the agent must re-read and ask
  the user what to do rather than silently changing intent.

### AI-010: DateMe business invariants

API-originated actions shall preserve the implemented DateMe baseline:

- only accepted friends have calendar access or can be booking counterparts;
- calendar responses are server-side privacy projections, never complete rows
  hidden later by the client;
- a busy-only friend receives start/end occupancy and a permitted public name,
  but not private title, place, notes, the other participant, booking ID, or ACL;
- a booking owner and requester retain required detail access to that booking;
- pending requests may overlap and do not reserve time;
- confirmation and approved time changes atomically recheck and occupy both
  participants across all booking roles;
- change proposals do not replace the formal version before approval, and an
  approval appends to the immutable version chain;
- cancel proposals do not release time before approval, and current or past
  activities cannot be cancelled;
- non-hour starting minutes remain valid, duration remains a positive whole
  number of hours, and `[start,end)` permits adjacent ranges; and
- equivalent events create the same durable in-app notices and mail tasks as
  web-originated actions. Mail failure does not roll back a successful action.

### AI-011: Audit and user visibility

DateMe shall record token lifecycle events and every authenticated agent API
request with: time, token ID, owner ID, HTTP method, route template, required
scope, result code, request ID, and duration. The audit record must not contain
the token, authorization header, request body, response body, title, place,
notes, email content, or other private calendar fields.

The settings page shall show `last_used_at` and the latest 100 audit events for
each token. Version 1.11.1 introduces no automatic audit deletion; future
retention must be reconciled with the still-open global data-retention policy.

### AI-012: Rate limiting and abuse containment

Rate limits shall apply independently by token and owner, with an additional
coarse client-network limit for repeated authentication failures. Read and write
limits may differ. The limits are configurable deployment values and shall be
documented in the capability response rather than hard-coded in the Skill.

Rate limiting must not weaken booking transaction locks or serve cached private
data after a token is revoked. Logs and metrics identify tokens by internal ID,
never by secret or user-provided prompt content.

### AI-013: Downloadable Skill bundle

The settings page shall download `dateme-skill-v1.11.1.zip` with:

```text
dateme-skill/
├── SKILL.md
└── references/
    ├── openapi.json
    ├── safety.md
    └── examples.md
```

The bundle is identical for all users and contains no token, email address,
private base URL query parameter, calendar data, or generated configuration.
`SKILL.md` shall define:

- the API base URL and API version;
- use of `DATEME_ACCESS_TOKEN` or the client's secure secret facility;
- a capability check before other operations;
- the mapping from user intent to endpoints and required scopes;
- the rule that secrets must never be printed, echoed, logged, or included in a
  prompt, URL, file committed to source control, or error report;
- a requirement to summarize and obtain user confirmation immediately before
  booking/proposal decisions or visibility/availability changes;
- a prohibition on retrying `409` state changes as if they were transient;
- safe handling for `401`, `403`, `409`, `429`, and `5xx`; and
- truthful reporting: only a successful API response proves an action occurred.

Examples shall use placeholders and environment variables. The Skill shall not
ask an agent to scrape the DateMe website or reuse a browser session cookie.

### AI-014: OpenAPI and compatibility contract

`openapi.json` is the normative transport contract and must match the deployed
routes. CI shall fail if generated/validated documentation and route schemas
diverge. The API returns its supported version and capabilities from `/me`.

DateMe shall describe compatibility by capabilities, not vendor names:

1. Can the client install or read the Skill?
2. Can it execute HTTPS requests to the configured DateMe origin?
3. Can it send a custom Bearer header without exposing the value to the model
   transcript or tool output?
4. Can it parse JSON and preserve idempotency keys?

Clients failing any required capability are unsupported for direct integration.
A browser automation workaround is outside version 1.11.1.

### AI-015: API evolution

Additive fields may be introduced within `/api/v1`; clients must ignore unknown
response fields. Removing or changing the meaning of a field, scope, endpoint,
or error code requires a new major API path or a documented migration period.

Token metadata records the last API version used. A deprecated contract must
publish a replacement and an end date before removal. Deprecation dates are not
set until a replacement exists.

## 7. Settings experience

The AI Integration page shall contain:

1. **Connection explanation**: the agent acts as the user within selected
   permissions; the Skill does not grant permissions by itself.
2. **Create token**: name, scope preset, individual scope review, expiry, fresh
   OTP verification, and one-time secret display.
3. **Manage tokens**: name, visible prefix, scopes, created/expiry/last-used
   times, status, recent activity, and revoke action.
4. **Download Skill**: version, file contents, checksum, API base URL, and setup
   instructions. The download is available without creating a token.
5. **Compatibility warning**: clients without HTTP execution or secure secret
   storage cannot use the direct integration.

The UI must be usable at the existing desktop and 390 px mobile baselines. A
token secret has a copy control and a hidden-by-default display, but the page
must not retain it after navigation or reload.

## 8. Security and privacy requirements

- Personal access tokens are credentials with the same sensitivity as a
  password and must be redacted at the first HTTP/logging boundary.
- Token lookup and verification use constant-time comparison after indexed
  candidate lookup. Revocation and expiry are checked on every request.
- Key creation and security notifications must not disclose token scopes or
  activity to another user.
- API responses use the existing service projection; HTTP handlers must not
  query private business tables and construct broader DTOs independently.
- The API must reject tokens in query parameters, form fields, cookies, or JSON
  bodies.
- CORS is disabled for arbitrary origins. Personal access token use is intended
  for agent/server tooling, not untrusted browser JavaScript.
- Production exposure requires a verified HTTPS `PUBLIC_URL`, secure proxy
  configuration, MySQL TLS where remote, and secret injection through the
  existing deployment boundary.
- The system never stores an AI prompt or model response as part of API
  authentication or audit.
- Prompt injection or a compromised AI client cannot be fully prevented by
  DateMe; limited scopes, expiry, confirmation guidance, audit, and immediate
  revocation are the containment controls.

## 9. Non-functional requirements

### Reliability

- The agent API uses the same transactional guarantees as browser actions.
- Request cancellation and deadlines propagate to database work.
- A response is not reported as successful until the business transaction
  commits. Notification delivery remains asynchronous as in the current system.

### Performance

- Excluding SMTP delivery, the target is p95 under 500 ms for bounded reads and
  under 1 second for writes at the initial single-instance deployment load.
- Calendar range and pagination limits are enforced before database queries.
- Version 1.11.1 does not claim a production concurrency SLO until user scale
  and deployment capacity are defined.

### Observability

- Metrics cover authentication outcome, scope denial, endpoint latency, status
  class, rate limiting, idempotency replay/conflict, and token revocation.
- Metrics and logs use route templates and internal token IDs, not raw paths
  containing resource IDs where avoidable and never private request content.

### Accessibility and localization

- The first UI remains Chinese and follows the existing label, keyboard, status
  text, desktop, and mobile requirements.
- API identifiers and the Skill contract remain English and machine-stable.

## 10. Data and migration impact

Implementation is expected to add explicit migrations for:

- personal access token metadata and verifier;
- token audit events; and
- idempotency records for external writes.

The migration shall not modify existing users, sessions, friendships,
activities, bookings, proposals, versions, notices, or mail tasks. Normal startup
must continue to refuse missing schema versions and must not run AutoMigrate.

No token plaintext may appear in migration fixtures. Integration tests use only
an isolated `*_test` database and synthetic users.

## 11. Acceptance matrix

### 11.1 Token lifecycle

- Fresh OTP plus valid scopes creates one token and displays the secret once.
- Reloading or listing tokens exposes only the visible prefix and metadata.
- A second token works independently; revoking one does not revoke the other or
  the user's browser session.
- Expired and revoked tokens return `401` on their next request.
- A token cannot create, list, or revoke tokens.

### 11.2 Scope enforcement

- A read-only token cannot call any write endpoint.
- `bookings:write` does not permit accepting or rejecting an inbound request.
- `bookings:respond` does not permit changing availability or visibility.
- Removing a scope requires a replacement token; an existing token cannot gain
  scope silently.

### 11.3 Privacy roles

For the same activity, verify the response for:

1. the owner;
2. the booking counterpart;
3. another friend granted activity detail;
4. a friend with busy-only access; and
5. a non-friend.

The API must match the existing browser/service projection for each role. The
busy-only and non-friend responses must not leak private fields through errors,
IDs, audit output, pagination, or timing-dependent alternate routes.

### 11.4 Booking state and concurrency

- Overlapping pending requests remain allowed.
- Concurrent confirmations involving either participant across owner/requester
  roles allow at most one conflicting booking to confirm.
- Replayed creation and decision requests have one business effect.
- A stale proposal decision returns `409` and cannot overwrite a newer formal
  version.
- Change approval appends a version; cancellation request alone does not release
  occupancy; cancellation approval after the start boundary fails.

### 11.5 Skill and secret safety

- The ZIP checksum is stable for the release and the archive contains exactly
  the documented public files.
- Repository, build artifact, logs, notices, email, API examples, and downloaded
  Skill contain no live token.
- The documented smoke test uses a secret facility or environment variable,
  calls `/me`, performs a bounded read, and reports unsupported capability when
  HTTP execution is unavailable.

### 11.6 HTTP contract

- Unknown JSON fields and oversized bodies are rejected.
- Invalid, missing, expired, and revoked tokens are indistinguishable except to
  the owning user's settings page.
- Pagination, 31-day calendar bounds, rate limits, `Retry-After`, request IDs,
  stable error codes, and idempotency conflicts behave as documented.
- OpenAPI validation, route conformance, Go formatting, vet, tests, build, real
  MySQL integration, API regression, and browser regression all pass.

## 12. Delivery plan

1. **Credential foundation**: migrations, token service, OTP-protected creation,
   revocation, audit, security notices, and settings UI.
2. **Read API**: versioned authentication middleware, scopes, privacy-safe read
   endpoints, pagination, bounds, OpenAPI contract, and read-only Skill flow.
3. **Write API**: idempotency, existing service-operation adapters, state and
   concurrency tests, rate limits, and audit coverage.
4. **Skill release**: final Skill ZIP, checksum, setup guidance, compatibility
   check, and end-to-end validation with a generic HTTP-capable agent harness.
5. **Optional future adapter**: evaluate MCP only after the REST contract and
   real usage are stable. It must reuse the same scopes and service rules.

## 13. Release gates and known dependencies

- The feature may be developed and tested on loopback, but external-agent launch
  requires an HTTPS deployment reachable by the selected client.
- Public email delivery and production hosting remain separate unresolved DateMe
  deployment decisions; security notices can be validated through the existing
  Mailpit path before public launch.
- The global account/data-retention policy is still open. Version 1.11.1 must not
  introduce automatic deletion of business or audit history under an invented
  policy.
- Vendor-specific compatibility may be documented only after an actual client
  completes the capability and end-to-end tests for the released contract.
