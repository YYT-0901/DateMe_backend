# ADR 0005 · Page-resource browser API

Date: 2026-11-29. Status: accepted.

The browser API is divided by visible page instead of returning one application
snapshot. `GET /api/home` contains the authenticated shell, calendar member
names, and navigation counters. Calendar reads address exactly one member and
week. Bookings, friends, notifications, and settings are loaded only when their
page is active; booking versions and private details remain behind the existing
participant-only detail endpoint.

This boundary prevents an ordinary refresh from querying every friend's weekly
activities, every booking version and grant, and every notification mail task.
It also keeps stable member names out of weekly calendar responses. Browser
writes refresh the shell counters and the active resource instead of rebuilding
an unrelated global snapshot.

Authorization and field projection remain service responsibilities. A calendar
request verifies self-or-friend access before reading activities. Activity
details continue to be projected per viewer, and booking list summaries exclude
notes, versions, publication settings, and ACL members. The browser may cache
resources already visited during the session, but cached data does not grant
access and is replaced by each authorized response.

The old `/api/state` route is removed rather than maintained as a second costly
contract. Internal end-to-end helpers may deliberately compose the smaller
endpoints when a complete test fixture is useful; production navigation never
does so. Pagination remains a separate capacity concern because the current
booking history and latest 200 notifications retain their existing bounds.
