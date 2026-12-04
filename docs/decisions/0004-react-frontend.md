# ADR 0004 · React frontend source and delivery

Date: 2026-11-29. Status: accepted.

The requested workspace split places the browser application in the sibling
`DateMe_frontend` directory. React and TypeScript separate domain screens from
shared UI primitives and typed JSON projections. Vite builds the application to
`dist/`, which Go can serve alongside the existing APIs. Go embeds and
distributes server assets such as notification copy and the Agent Skill ZIP.

Serving the built UI on the API origin preserves the HttpOnly session cookie,
Origin validation, and CSRF flow. The development server proxies API requests
to the local Go listener. A separate public frontend origin would require a
new cookie and request trust policy. Re-embedding the frontend build would
couple the backend build to artifacts from the sibling project.

The Go binary can serve API-only workflows without the sibling build. The root
then responds with `frontend_not_configured`. A configured build must have an
`index.html`. The build serves index and regular files under `/assets/` from
the supplied directory. Runtime config may point to a deployed build via
`-frontend`. The server reads `index.html` on each page request so an in-place
rebuild can publish new asset names to the browser. If the index is temporarily
absent during the build, page requests receive 503. Restart Go to attach to a
new or replaced build directory.
