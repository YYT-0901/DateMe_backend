# Bilingual language toggle and English support v1.12.2

Date: 2026-12-05. Branch: `dev_1.12.2` in both `DateMe_backend` and `DateMe_frontend`.

## Scope and decisions

- Map the request to REQ-024 in `docs/requirements/project.md`.
- Support Simplified Chinese (`zh-CN`, default) and English (`en`) across the entire web interface, server DTOs, request-triggered emails/notices, and the Calendar Sprite assistant.
- Store the user's language preference strictly in the browser (`localStorage` key `dateme_locale`, default `zh-CN`), NOT on the server or in MySQL (no new database migration; schema stays at version 5).
- Provide a topbar language switch button on both the signed-out Auth page (`Auth.tsx`) and signed-in workspace (`App.tsx`), plus an instant browser-local `Interface language` selector under Preferences -> Schedule & visibility (`Settings.tsx`).
- Send the browser's active language via the `X-DateMe-Language` header on API and assistant requests (`client.ts`, `assistant.ts`); `httpserver/server.go` attaches the validated language to `r.Context()` via `service.WithLanguage` without storing server state.
- Embed `web/messages/en.json` and `web/assistant.en.md` alongside `zh-CN.json` and `assistant.md`, validating key parity at load time via `web.Catalogs()`.
- Keep Agent API v1 `AgentProfile` schema unchanged (`agent_contract.go`).

## Verification targets

- Catalog parity and Go `text/template` compilation for both `zh-CN` and `en` (`web/embed_test.go`).
- Stateless language normalization, context propagation, message selection, and English assistant prompt / tool schema / review message (`internal/service/language_test.go`, `internal/httpserver/server_test.go`).
- Isolated MySQL 8.4 integration suite (`scripts/dev.ps1 integration`), confirming schema version 5 (no new migration) and context-driven localization of calendar busy titles, regions, expiration reasons, OTP emails, and booking notices.
- Backend format, vet, tests, and binary build (`scripts/dev.ps1 check`, `scripts/dev.ps1 build`).
- Frontend TypeScript check and Vite production build (`npm run build`).
- Real Chrome end-to-end verification confirming browser `localStorage` persistence, instant switching from topbar & Settings without any server-side language storage calls, dynamic re-localization of `Busy` / `忙碌`, and zero horizontal overflow on desktop & mobile.

## Current evidence (2026-12-05)

- `DateMe_backend`: `powershell -ExecutionPolicy Bypass -File scripts/dev.ps1 check` passed (`gofmt`, `go vet ./...`, `go test ./...` across `internal/config`, `internal/database`, `internal/httpserver`, `internal/service`, `web`), and `scripts/dev.ps1 build` built `bin/dateme.exe`.
- `DateMe_backend`: full `scripts/dev.ps1 integration` passed against a disposable loopback-only MySQL 8.4.13 instance (`dateme_service_test`) at schema version 5 (no new migration), including `request_context_language_localizes_reads_emails_and_notices_without_server_storage`.
- `DateMe_frontend`: `npm run build` (`tsc --noEmit && vite build`) passed with zero errors.
- Real Chrome Playwright verification against disposable MySQL 8.4.13 + Mailpit + `bin/dateme.exe` serving `DateMe_frontend/dist` passed (`ALL_BROWSER_LOCAL_I18N_CHECKS_PASSED`): verified browser `localStorage` (`dateme_locale`) persistence across reloads, zero `/api/language` server calls, instant topbar & Settings switching, English OTP email via `X-DateMe-Language: en`, live toggling of friend busy slots (`Busy` ↔ `忙碌`), and zero horizontal overflow on desktop (`1280x800`) and mobile (`375x812`).

## Remaining notes

- No database migration is required for `dev_1.12.2` (schema stays at version 5).
- Language preference is browser-local (`localStorage`); background expiration jobs (`s.Expire`) use default `zh-CN` when generating offline notices/emails, while browser-initiated reads, emails, notices, and Calendar Sprite chats follow the browser's `X-DateMe-Language` header.
- Live AI model replies in English depend on deployment `.env` (`AI_API_KEY`, `AI_BASE_URL`, `AI_MODEL`); unit tests verified the English system prompt, English tool definitions, and English action-review response against a local mock provider.

