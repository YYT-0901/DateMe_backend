# ngrok HTTPS login

Date: 2026-11-28 (Asia/Kuala_Lumpur).

## Scope

- Keep DateMe bound to `127.0.0.1:8080`.
- Use the user-provided ngrok HTTPS origin as the canonical browser origin.
- Preserve Origin and CSRF enforcement; do not trust arbitrary forwarded hosts.

## Root cause and resolution

The browser sent the ngrok origin on login, while the running application was
configured with `PUBLIC_URL=http://127.0.0.1:8080`. `sameOrigin` therefore
rejected the login POST with `csrf_failed` before authentication. The local
runtime configuration now sets the exact ngrok HTTPS origin as `PUBLIC_URL`
and enables Secure session cookies. A process restart is required because
configuration is loaded only at startup.

## Verification

- The restarted process reports `/readyz` 200 on `127.0.0.1:8080`.
- A local HTTP probe carrying the exact ngrok Origin reaches authentication and
  returns `invalid_credentials` 400, rather than `csrf_failed`.
- The same probe with `Origin: https://attacker.example` and
  `Sec-Fetch-Site: cross-site` returns `csrf_failed` 403.
- A real browser opened the public ngrok HTTPS page and submitted synthetic
  credentials. The page returned `邮箱或密码不正确。`, proving the request crossed
  ngrok and reached authentication instead of the former CSRF rejection.
- `COOKIE_SECURE=true` makes successful login use the existing Secure,
  HttpOnly, SameSite=Lax session cookie path.

The ngrok hostname is ephemeral. If the tunnel hostname changes, update
`PUBLIC_URL` and restart DateMe before using the new URL.

## AI integration settings (AI-001, AI-006, AI-012)

On 2026-11-28 the live ngrok `GET /api/ai/tokens` returned 403 with
`secure_transport_required`. The loopback upstream uses HTTP and its running
DateMe process had no AI proxy trust mode configured.

The local configuration now selects `AI_TRUST_NGROK_PROXY=true`. This mode
requires a loopback listener, an HTTPS public origin and Secure cookies. The
HTTP transport check requires a loopback peer, the public Host, and the last
`X-Forwarded-Proto` value. The invalid-token rate limit uses the last
`X-Forwarded-For` value appended by ngrok.

`scripts/dev.ps1 check`, `scripts/dev.ps1 build`, and the JavaScript syntax
check passed. The handler regression test reaches the session check with no
cookie on trusted HTTPS and returns 403 for missing or insecure forwarding,
a mismatched public host, or a remote peer. The current tool permissions
rejected the restart of the existing listener. Live verification after
activation requires starting the rebuilt `bin/dateme.exe` from the repository
root once the previous DateMe process is stopped.
