# Security

go-panel ships two authentication surfaces: the operator panel (`auth/`, used
through `resource.Panel`) and a public-user framework (`identity/`). Treat
security reports as confidential.

## Reporting a vulnerability

Do **not** open a public issue for a security problem. Contact the maintainer
privately (operator channel). Include repro steps, affected version (`git tag` /
go module version), and impact. You will get an acknowledgement and a fix
timeline.

## Supported versions

Only the latest minor (`v0.x`) receives security fixes. Pin a tagged release, not
a SHA pseudo-version.

## Security model (operator panel: `auth/`, `csrf/`, `resource/`, `shell/`)

- **Session:** an HMAC-signed cookie (`HMACKey` ≥ 32 bytes, else the constructor
  panics), `HttpOnly`, `SameSite=Lax`, `Secure` unless `Secure: false` is set for
  local http. A per-login nonce means logout and re-login invalidate every CSRF
  token bound to the old cookie. `BcryptTOTPAuth` rechecks the account on every
  request (a revoked or role-dropped operator loses access; a store outage denies
  unless `RevocationFailOpen` is set) and revokes sessions issued before
  `password_changed_at`.
- **Passwords:** bcrypt, a constant-time dummy compare for an unknown email,
  minimum 10 characters (`auth.MinPasswordLength`), 72 bytes maximum.
- **TOTP:** secrets stored AES-256-GCM encrypted under `TOTPEncryptionKey`
  (exactly 32 bytes, independent of `HMACKey`); recovery codes stored hashed;
  code verification and recovery use a separate rate limit, fail-closed.
- **Login throttle:** `BcryptConfig.RateLimiter` + `LoginRate`; a limiter error
  denies. Behind a reverse proxy override `BcryptConfig.ClientIP` (same reason
  as `identity.Config.ClientIP` below).
- **CSRF:** double-submit token, `HMAC-SHA256(CSRFKey, session cookie | expiry)`;
  `resource.Config.CSRFKey` ≥ 32 bytes is required once any resource has a
  `Writer` or an action is mounted (`Register` / `MountAction` panic otherwise).
  `Writer`, `MountAction` and `MountSettingsAction` verify it; a `MountPage`
  handler does not and must check it itself.
- **Roles:** `RequiredRole` is enforced on every route of a resource, page, action
  and TOTP page (403), and hides the link; `Visible` only hides it. A role on a
  panel whose authenticator cannot enforce roles (`HMACAuth`) panics at startup.
- **Headers:** `shell.SecurityHeaders` sets a CSP without inline scripts
  (`script-src 'self' 'unsafe-eval'`, kept for htmx `hx-on`), `X-Frame-Options:
  DENY`, `nosniff`, `Cache-Control: no-store`. All assets are embedded; there is
  no external script or font host.
- **Tenant scope:** `Resource.Scope` injects the scope column into every query;
  a resolved tenant the `TenantAuthorizer` does not allow is denied. The default
  authorizer allows only the built-in global tenant (fail-closed).
- **MCP (`mcp/`):** `mcp.Run` exposes every registered resource's list and detail
  as tools to whoever holds the bearer token (`Config.BearerAuth`; nil means no
  auth, localhost only). `RequiredRole` and `Visible` are not evaluated on that
  path; the tenant is pinned per call only when `Config.TenantResolver` is set
  (a resolver that refuses denies the call). Run it on a private port and
  register only resources that every token holder may read.

## Security model (identity framework)

- **Cookie:** exact-host (no `Domain=` wildcard), `HttpOnly`, `Secure`,
  `SameSite=Lax`. Serve auth over HTTPS only.
- **Session:** opaque 256-bit id, stored server-side (Redis). A fresh id is
  minted on every login and never taken from the request (fixation defense);
  revoke = delete.
- **Magic-link token:** 48 bytes from crypto/rand (16-byte selector + 32-byte
  verifier), stored only as keyed HMACs, single-use (atomic GETDEL), TTL capped
  at 15 min, constant-time verifier compare.
- **provider_uid_hmac:** `HMAC-SHA256(provider_uid, pepper)` — never the plaintext
  provider id. Pepper is per-region, **≥32 bytes**, injected from a secret store.
- **Rate limiter:** fails **closed** (a Redis error denies, never allows).

## Integrator requirements (MUST — the framework cannot enforce these for you)

1. **Override `Config.ClientIP` behind a reverse proxy.** The default uses
   `RemoteAddr`; behind nginx/Caddy every request carries the proxy IP and the
   per-IP throttle collapses into one shared bucket (ineffective limit / accidental
   DoS). Provide a trusted-hop `X-Forwarded-For`/`X-Real-IP` parser.
2. **Provide a strong pepper:** ≥32 bytes, per-region, from a secret store. Never
   commit it. Rotating it invalidates all existing identity hashes (one-way).
3. **`LinkDevice` is link-once on the FIRST user**, but the device id (`epid`) is
   supplied by the caller. Your `UserStore.LinkDevice` MUST only bind an `epid`
   the caller **demonstrably owns** (derive it from the caller's own device
   context, not from an arbitrary client-supplied value). Letting an authenticated
   caller link an arbitrary `epid` lets them claim another user's not-yet-linked
   device association (CWE-639 class). The framework's link-once upsert blocks
   *re-binding an already-owned* epid; the *first-claim* of an unlinked epid is the
   host's responsibility.
4. **Serve over HTTPS** (the `Secure` cookie is dropped on plain HTTP).

## Standards alignment

The session and authentication design targets OWASP ASVS v5 V2 (authentication)
and V3 (session management): server-side opaque sessions, a fresh session id on login,
idle/absolute expiry via Redis TTL, anti-enumeration on the start endpoint, and
rate-limiting on credential-adjacent endpoints.
