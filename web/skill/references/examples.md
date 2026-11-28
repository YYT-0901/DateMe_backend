# DateMe API examples

Use the API base URL from Settings. The OpenAPI server URL is illustrative.
The caller's trusted HTTP tool should attach the Bearer header from its secret
facility without exposing values in output, and disable redirects. Send
`Content-Type: application/json` for writes. Secret values are omitted below.

## Read-only check

1. Request `GET /me` and check that `data.api_version` is `v1` and
   `data.scopes` includes `calendar:read`.
2. Request
   `GET /calendars/me?from=2026-12-01T00:00:00Z&to=2026-12-08T00:00:00Z`.
   Replace the example range with the intended dates and offsets.
3. Read `data.activities` as occupancy and `data.availability` as the effective
   configured opening windows. Busy activities still block those windows.

## Ask a friend to meet

Check `bookings:write`, use an accepted friend's ID, and confirm the action
with the user. Send `POST /bookings` with a newly generated
`Idempotency-Key` such as a UUID and a body like this:

```json
{
  "owner": "<accepted-friend-id>",
  "title": "Coffee",
  "start": "2026-12-08T09:30:00+08:00",
  "end": "2026-12-08T10:30:00+08:00"
}
```

The returned `data.id` identifies the submitted request. With
`bookings:read` you may use `GET /bookings/{booking_id}` to check its current
status. Booking duration is a positive whole number of hours.
