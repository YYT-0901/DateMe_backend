# Daily availability and date overrides

后续规则修订：2026-11-27用户要求新账号默认09:00–21:00开放，反向勾选“不开放预约时间”且
始终可编辑时间；首页移除开放方式下拉框，直接覆盖当天。以下为首轮历史记录，当前规则及验证
以[预约时间设置调整](availability-ui-adjustments.md)为准。

Date: 2026-11-27 (Asia/Kuala_Lumpur). Branch: `feat/dev_1.11.0`.

User request extends REQ-003: configure daily default hours in Preferences;
homepage hours override a specific date. User explicitly confirmed closed-all-day
overrides. Account defaults remain disabled until configured.

## Implementation and verification plan

1. Add migration 0002 with owner-local minute ranges and date overrides. Empty
   date means daily default; an explicit closed row represents no hours.
   Verify fresh migration and repeat application on an isolated MySQL database.
2. Resolve effective windows on demand in the owner's timezone. Explicit date
   rule wins over existing dated intervals, which win over the daily default.
   Verify fallback, replacement, closure, inheritance restoration, and DST.
3. Use the same resolver for state and booking submission/confirmation/change
   approval, under existing owner/requester locks. Existing confirmed bookings
   and versions remain intact when hours change. Verify booking revalidation.
4. Add Preferences daily controls and homepage inherit/custom/closed controls.
   Date settings follow the owner's current timezone; stored legacy instants
   remain UTC. Same-day ranges support 24:00 as the ending boundary.

Changes to preferences and date rules only affect effective availability;
they do not emit booking events or alter proposal/version/ACL fields. Only the
authenticated owner can write their settings. Friends receive effective windows,
not another owner's preference or override records.

## Engineering boundaries

Daily or date rules use the owner's current timezone, including after changing
region. Existing activity instants remain fixed. Ambiguous or missing DST
boundaries close that day's recurring range; explicit custom input is rejected.
No future rows are pre-generated and no scheduling worker is required.

## Results

- `scripts/dev.ps1 check` and `build`: completed successfully; unit checks cover
  disabled defaults, owner-local expansion, custom/closed precedence, legacy
  intervals, invalid ranges, and DST gap/fold/full-day boundaries.
- Real MySQL 8.4.13: database probe and all eight service integration scenarios
  passed, including defaults, closure, restoration and confirmation revalidation.
  Existing concurrency, privacy, version, rollback and notification cases passed.
- `scripts/check-api.py`: all nine existing real HTTP/MySQL/Mailpit scenarios
  passed. `scripts/check-browser.cjs`: all eight existing scenarios passed, then
  the new daily-default/date-override scenario passed with real API persistence
  and a 390px viewport check. A pre-existing confirmation response race in the
  browser script was fixed by waiting for the actual response before reloading.
  The new scenario also navigates back to Preferences after reload.
- JS syntax and `git diff --check`: completed successfully.
- Configured development MySQL at port 3307 was unavailable. Verification used
  task-created disposable containers, `dateme_service_test` on port 13326 and
  Mailpit on ports 11326/18326; test application on port 18086. No development
  database or credentials were modified. Containers and test app are stopped
  after verification; their synthetic data is disposable.
- Migration 0002 is required for the development application before normal
  startup; it has only been applied to the isolated test database in this task.
- Repeat migration exposed GORM statement reuse between version checks. The
  connection now clones independent queries; repeat application and all service
  scenarios passed after the fix. The integration entry point applies migrations
  twice to retain this regression check.

## Development database follow-up

2026-11-27: after the user reported startup's missing-schema error, executed
`go run ./cmd/dateme -migrate` using the configured DateMe account on the
development database. The command completed successfully. Normal
`go run ./cmd/dateme` then started at loopback port 8080; `/readyz` and `/` both
returned HTTP 200. The verification process was stopped afterward so the user
can start the application normally. This supersedes the earlier test-only
migration limitation above.
