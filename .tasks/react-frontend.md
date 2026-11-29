# React frontend migration

Date: 2026-11-29. Scope: frontend delivery for REQ-001–021 and the existing
AI settings. Technical decision: [ADR-0004](../docs/decisions/0004-react-frontend.md).

| Step | Verification |
| --- | --- |
| Move browser features to the sibling frontend | TypeScript checks and Vite production build |
| Replace template hosting with the built frontend | Backend formatting, vet, unit tests, binary build, and loopback HTTP checks |
| Apply shared tokens and accessible controls | Desktop and 375 px browser checks, including keyboard focus restoration |
| Preserve browser API usage | Seeded browser smoke checks and updated selectors for the existing live regression suite |

The Go preview served the built sign-in screen with `GET /` returning 200.
`GET /api/state` returned 401 without a session and `/readyz` returned 503
with the database disabled. Browser checks covered password, code, and
registration views, the weekly calendar and mobile agenda, the busy-only
details view, and keyboard focus return upon dialog dismissal.

The seeded browser session exercised navigation, friends,
notifications, and the AI scope preset. A one-hour booking at a half-hour
start used the Vite proxy and included the matching Origin and CSRF header.
The seeded check did not exercise database transactions or email delivery.
The live MySQL and Mailpit regression remains pending because those services
were unavailable in this workspace session.
