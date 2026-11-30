# Page-resource API split

Date: 2026-11-29. Requirement: REQ-022.

## Scope

- Replace the global `/api/state` response with home, single-member calendar,
  booking list/detail, friend, notification, and settings reads.
- Keep calendar and booking privacy enforcement in `internal/service`.
- Load the selected page from React and refresh only home counters plus the
  active resource after a write.
- Update API/browser regression helpers, architecture documentation, and
  long-lived project memory.

No schema, migration, write protocol, public Agent API, or business transition
changes are included.

## Observable acceptance

- Home contains no booking, invitation, notification, calendar, availability,
  or preference records; each calendar member has only `id` and `name`.
- Selecting one friend requests only `/api/calendars/{friend}` for the chosen
  week and preserves the existing private busy-time projection.
- Booking navigation loads summaries without notes, versions, publication
  fields, or ACL members; opening one booking fetches its authorized detail.
- Friend, message, and settings content is absent until its navigation target is
  selected. Navigation badges come from home counts.
- Unauthorized and non-friend reads retain the existing server-side boundary.

## Verification

- `gofmt`, `go vet ./...`, `go test ./...`, and backend build.
- `npm run check` and `npm run build` in `DateMe_frontend`.
- MySQL integration subtest verifies response minimization and selected-calendar
  authorization when the isolated test database is enabled.
- `scripts/check-api.py` composes the page APIs for business regression;
  `scripts/check-browser.cjs` asserts selected-friend and navigation request
  behavior against the real application when the local E2E stack is enabled.

## Actual verification · 2026-11-29

- `scripts/dev.ps1 check`: passed, including formatting, vet, and all default Go
  tests.
- `go build -trimpath -o bin/dateme.exe ./cmd/dateme`: passed.
- `npm run build`: passed TypeScript checking and the Vite production build.
- `python -m py_compile scripts/check-api.py` and
  `node --check scripts/check-browser.cjs`: passed.
- The real MySQL integration suite was attempted both inside and outside the
  sandbox against `dateme_service_test`. The local listener was stopped, and
  `scripts/local.ps1 -ServicesOnly` reported that the ignored native local tools
  are unavailable. Therefore the new MySQL subtest and live browser assertions
  are present but were not executed in this environment.

On 2026-11-30, an isolated MySQL 8.4.13 container passed the database and
application integration suites, including the page-resource and permission
checks. The live browser suite remains pending.
