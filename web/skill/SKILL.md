---
name: dateme-skill
description: Read DateMe calendars and coordinate DateMe bookings through its scoped agent API. Use when a user asks to check availability, submit a booking, or manage an existing DateMe booking.
---

# DateMe

Get the API base URL from DateMe Settings → AI Integration. Configure it as
`DATEME_API_BASE`, including `/api/v1`. Configure `DATEME_ACCESS_TOKEN` in the
client's secret facility or environment. Use it only as the Bearer header for
that configured origin. Never send it across a redirect, place it in a prompt,
file, or URL, or print it in command traces, tool output, logs, or error reports.

1. Check that the client can make HTTPS requests and attach a protected secret.
   If either capability is unavailable, explain which is missing and stop.
   Loopback HTTP is available for local DateMe development.
2. Call `GET /me` to check the API version, scopes, expiry, and rate limits.
   `profile:read` is needed for the optional owner profile. Use
   `GET /calendars/me` for the current owner's calendar.
3. Consult [the OpenAPI contract](references/openapi.json) for the endpoint,
   request fields, and scope. Use `GET /friends` to resolve the accepted friend
   when needed. Ask the user if the target, date, time, or timezone is ambiguous.
4. Before any write, describe the exact action and effects and get explicit
   confirmation. Include who will be notified for a booking action, and who
   will gain visibility for a visibility change. Send a new idempotency key
   for each new intent.
5. Report the committed result only after a successful response. A submitted
   request or proposal is pending and still needs the other person's action.

Use [safety.md](references/safety.md) for retry, privacy, and error handling.
Use [examples.md](references/examples.md) for the read-only setup check and
the booking request flow.
