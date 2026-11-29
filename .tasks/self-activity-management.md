# Self-created activity management

Date: 2026-11-29. Scope: REQ-019 self-created activities.

The calendar details expose edit and delete to the owner before the activity
starts. Edit preserves sharing settings and checks both roles of the owner's
calendar for overlap. Delete requires confirmation and removes grants and the
activity in one transaction, freeing its occupied time.

The isolated MySQL suite covers owner edits, access denial for a grantee,
booked activity protection, conflicts with a confirmed booking, granting and
publication preservation, and the exact start-time boundary. Frontend
verification covers type checking and the production build.
