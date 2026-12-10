# Identity Framework Design

## Overview

Multi-role public authentication for the piter.now / city-guide platform. Two sibling systems live in go-panel — operator auth (`go-panel/auth`: `HMACAuth`, `BcryptTOTPAuth`) and public auth (`go-panel/identity`, this doc). They never share code paths, cookies, or stores.

**Scope of this document:** `go-panel/identity` — the reusable framework. Per-region storage lives in `go-grad/identitystore` (see `go-grad/docs/identity-auth-storage.md`).

## Goals and Non-Goals

Goals:
- Passwordless magic-link email login for consumers and advertisers
- Multi-city tenancy via `city_slug` column (reuses go-panel/tenant Scope/ScopeClause)
- Multi-region deploy: each region (RU/US) is a separate go-grad instance + DB + Redis (242-FZ residency)
- Pluggable provider framework: magic-link now; VK ID / Yandex ID (RU) and Google / Apple (US) later
- Session entirely in Redis; Astro SSR reads via HGETALL, never HTTP-calling go-grad on the render path (F1 invariant)
- Device-link: anon epid → authenticated user merge (favorites already keyed by epid, one row insert)

Non-goals (deferred):
- SMS / OTP login (no SMS provider connected)
- VK-first login (Phase 2)
- Advertiser cabinet UI (NG2 — schema is forward-compatible but the cabinet is not built yet)
- Moscow city (Phase 3), US region (Phase 4)

## Two Isolated Auth Worlds

| Dimension | Operator (existing) | Public (this doc) |
|---|---|---|
| Package | `go-panel/auth` | `go-panel/identity` |
| Cookie name | `panel_admin` (default, `CookieName`) | `pn_pub` (`identity.DefaultCookieName`) |
| Cookie scope | `Path=/admin`, host-only | exact-host (`piter.now`), no `Domain=` wildcard |
| Session store | stateless signed cookie (`BcryptTOTPAuth` also rechecks the account row on each request) | opaque Redis hash |
| DB schema | none for `HMACAuth`; `panel_accounts` for `BcryptTOTPAuth` | `auth.*` in per-region PG |
| Code sharing | zero | zero |

A bug in public auth cannot escalate to operator privilege because they share zero code paths, zero cookie jars, and zero stores. `admin.piter.now` is a real operator subdomain; a `Domain=.piter.now` wildcard would leak `pn_pub` into the admin host — hence exact-host only.

## Package Layout (go-panel/identity)

```
go-panel/identity/
  auth.go              # Config, PublicAuthenticator, New (wires provider + store + session)
  handlers.go          # MagicStartHandler, MagicVerifyHandler, LogoutHandler, LinkDeviceHandler
  store.go             # UserStore interface; User, Org, Membership value types
  cookie.go            # CookieConfig, DefaultCookieConfig (pn_pub, exact-host)
  hash.go              # ProviderUIDHasher (pepper-keyed HMAC-SHA256)
  ratelimit.go         # RateLimiter interface, RateRule
  observer.go          # Observer interface, NopObserver
  provider/            # Provider interface + Registry (Kind: magic-link now)
    magiclink/         # MagicLinkProvider: Start / Verify, single-use token in Redis
  session/             # SessionStore interface + RedisSessionStore
  email/               # EmailSender interface, SMTP sender, dev LogSender
  ratelimit/           # RedisLimiter (fail-closed)
  promobs/             # Prometheus Observer
```

Subpackages that pull a heavy dependency (redis, prometheus) are separate so a host
that does not use them never compiles them (see CONTRIBUTING.md).

## Core Interfaces

### Provider

```go
// Provider names and classifies an authentication method. Only KindMagicLink is
// implemented; KindOAuth and KindPassword are reserved.
type Provider interface {
    Name() string
    Kind() Kind
}

// Registry is a thread-safe map[string]Provider (provider.NewRegistry()).
// The email magic-link flow is the *magiclink.MagicLinkProvider, which also has
// Start(ctx, email) (token, err) and Verify(ctx, token) (ProviderIdentity, err);
// identity.MagicProvider is the narrow interface the handlers consume.
```

### UserStore

```go
// UserStore is the one seam a host implements, over its own database.
type UserStore interface {
    // UpsertIdentity finds or creates the user+identity for (provider, uidHash),
    // recording email as the contact address. Returns the user id and whether
    // a user was created.
    UpsertIdentity(ctx context.Context, provider string, uidHash []byte, email string) (userID string, created bool, err error)
    // GetUserSnapshot returns the session snapshot (identity + memberships).
    GetUserSnapshot(ctx context.Context, userID string) (session.UserSnapshot, error)
    // LinkDevice records an anonymous device (epid) -> user mapping.
    LinkDevice(ctx context.Context, epid, userID string) error
}
```

### SessionStore

```go
// UserSnapshot is the session payload (identity + memberships at login time).
type UserSnapshot struct {
    UserID      string
    DisplayName string
    CitySlug    string
    Orgs        []OrgRef // empty until the advertiser cabinet (NG2)
    Rev         int
    IssuedAt    time.Time
    ExpiresAt   time.Time
}

type SessionStore interface {
    Create(ctx context.Context, snap UserSnapshot, ttl time.Duration) (sid string, err error)
    Get(ctx context.Context, sid string) (UserSnapshot, error) // ErrSessionNotFound
    Revoke(ctx context.Context, sid string) error              // idempotent
    RevokeAllForUser(ctx context.Context, userID string) error // logout-everywhere
    Rotate(ctx context.Context, oldSID string) (newSID string, err error) // fixation defense
}
```

Redis key layout (`session.RedisSessionStore`):
- `pn_sess:<sid>` — hash with the snapshot fields, TTL = session lifetime
- `pn_sess_user:<user_id>` — set of active sids (for `RevokeAllForUser`)

### EmailSender

```go
type EmailSender interface {
    Send(ctx context.Context, to, subject, htmlBody, textBody string) error
}
// email.NewSMTPSender(email.SMTPConfig{Host, Port, Username, Password, From, FromName}):
//   settings are injected by the host (read from env there), TLS is mandatory
//   (implicit TLS on 465, otherwise required STARTTLS, fail-closed).
// email.NewLogSender(logger): dev only, logs the message INCLUDING the magic link.
//   Never wire it in production.
```

## Magic-Link Flow

```
User                   go-grad (/auth/magic/start)      Redis            Email
 │                           │                             │               │
 │──POST email──────────────>│                             │               │
 │                           │── rate-limit check ────────>│               │
 │                           │   (per-email + per-IP)      │               │
 │                           │── generate token (48B rand) │               │
 │                           │── SET magic:<HMAC(selector)>│ TTL<=15min    │
 │                           │      {email, HMAC(verifier)}│               │
 │                           │── EmailSender.Send ─────────────────────────>
 │<── 204 (always) ──────────│                             │               │
 │                                                         │               │
 │<────── email arrives with /auth/magic/verify?token=... ─────────────────│
 │                                                                         │
 │──GET /auth/magic/verify?token=...──────────────────────>│               │
 │                           │── GETDEL magic:<HMAC(sel.)> │ (single-use)  │
 │                           │── constant-time compare of the verifier MAC │
 │                           │── UpsertIdentity(provider_uid_hmac)         │
 │                           │── GetUserSnapshot                           │
 │                           │── Session.Create ───────────>│               │
 │                           │── Set-Cookie: pn_pub=<sid>  │               │
 │<── redirect to / ─────────│                             │               │
```

Token design (`identity/provider/magiclink`):
- 48 bytes crypto/rand, base64url: a 16-byte selector and a 32-byte verifier; that is the token in the email link
- Redis holds `magic:<base64url(HMAC-SHA256(selector, pepper))>` -> `{email, HMAC(verifier)}`, so neither part of the token is stored in the clear
- TTL is capped at `magiclink.MaxTTL` (15 min) whatever is configured
- GETDEL (atomic): read + delete in one command -> guaranteed single-use
- The verifier MAC is compared in constant time (`hmac.Equal`); every failure returns the same `ErrInvalidToken` (no oracle)

Rate limits (`identity/ratelimit.RedisLimiter`, fail-closed; the framework only calls `Allow`):
- Per-email and per-IP, from `Config.EmailRate` / `Config.IPRate` (the host chooses; `identity/README.md` shows 5/hour and 30/hour)
- The per-IP key needs `Config.ClientIP` behind a proxy (SECURITY.md)

## Session Lifecycle

1. **Login**: `Sessions.Create(snapshot, SessionTTL)` mints a fresh sid; set `pn_pub` cookie (HttpOnly, Secure, SameSite=Lax, exact-host, no Domain=).
2. **Request**: Astro reads `pn_pub` cookie → `HGETALL pn_sess:<sid>` → session struct. If exp < now or key missing → treat as logged-out. Zero HTTP calls to go-grad on normal render path.
3. **go-grad down**: Astro fails the HGETALL (Redis still up) → still renders. F1 invariant: go-grad down → public p99 unchanged.
4. **Logout**: `Revoke(sid)` → DEL pn_sess:<sid> + remove from user set → clear cookie.
5. **Logout-everywhere**: `RevokeAllForUser(userID)` → read pn_sess_user:<uid> set → DEL all sessions.
6. **Membership change**: bump user.rev in PG → next session create (or explicit refresh) writes updated Orgs snapshot. The `rev` field lets consumers detect stale snapshots.

## Cookie Spec

```
Set-Cookie: pn_pub=<256-bit-hex>; HttpOnly; Secure; SameSite=Lax; Path=/
```

No `Domain=` attribute → exact-host binding to `piter.now`. Admin subdomain (`admin.piter.now`) never receives this cookie.

## HTTP Handler Builders

Plain functions taking the `*PublicAuthenticator` from `identity.New`:

`identity.MagicStartHandler(a)` — POST; rate-limited (per email, per IP); always answers 204 whatever happened (no user enumeration).
`identity.MagicVerifyHandler(a)` — GET; verifies the token, upserts the user, creates the session, sets the cookie and the device link, redirects (to the same-origin `return` parameter, else root; a failed verify goes to `Config.LoginPath`).
`identity.LogoutHandler(a)` — POST; revokes the session, clears the cookie, redirects.
`identity.LinkDeviceHandler(a)` — POST; needs a live session (401 otherwise), reads the `epid` from the request, calls `store.LinkDevice`, answers 204.

go-grad mounts these on its public mux at `/auth/magic/start`, `/auth/magic/verify`, `/auth/logout`, `/auth/device/link`.

## Data Model (auth schema — lives in go-grad/identitystore)

See `go-grad/docs/identity-auth-storage.md` for the full migration SQL. Summary:

| Table | Key columns | Notes |
|---|---|---|
| `auth.users` | id uuid pk, email citext unique, display_name, city_slug, rev int default 0, created_at | city_slug = go-panel/tenant Scope |
| `auth.user_passwords` | user_id pk, hash text | US/Phase-4, argon2id; own table prevents hash leak on users SELECT |
| `auth.identities` | id, user_id, provider text, provider_uid_hmac bytea, unique(provider, provider_uid_hmac) | provider_uid stored HMAC-SHA256(value, pepper) — see ADR-002 |
| `auth.sessions_audit` | sid_hash bytea, user_id, event, ip, provider, created_at | live session in Redis; this is slow audit trail only |
| `auth.orgs` | id, name, city_slug | forward-compat for advertiser cabinet (NG2) |
| `auth.memberships` | user_id, org_id, role; pk(user_id, org_id) | empty now; no later migration needed |
| `auth.device_links` | epid text pk, user_id, linked_at | anon epid → user merge; no data migration (favorites already keyed by epid) |

No FK from `auth.*` to Directus content tables — cross-ownership is prohibited.

## Region × City Orthogonality

| Axis | What it is | How implemented |
|---|---|---|
| Region (RU / US) | Deploy boundary | Separate go-grad instance + PG + Redis per region. No `region` column. |
| City (spb / msk / sf / la) | Runtime tenant | `city_slug` column; TenantStore row. go-panel/tenant ScopeClause filters queries. |

A new city = one TenantStore INSERT (reversible). A new region = new infra instance + provider wiring (ONE_WAY for residency). See ADR-001.

The framework MUST NOT assume a single region: no package-level pepper, no package-level region string. go-grad injects these via constructor.

## Security Properties

| Property | Mechanism |
|---|---|
| provider_uid privacy (152-FZ) | identity-link index = HMAC-SHA256(value, per-region pepper from env); the user's email contact address is stored plaintext in `auth.users` per the ADR-002 amendment (operational need: email registered users). See ADR-002. |
| Token single-use | Redis GETDEL (atomic); the token in the email is plaintext, Redis holds only keyed HMACs of its selector and verifier |
| Session fixation | every login mints a fresh sid (`Sessions.Create`); the id is never taken from the request. `SessionStore.Rotate` is available for a host that needs it |
| Cookie isolation | Exact-host, no Domain= wildcard |
| Magic-link rate limit | Per-email and per-IP, `Config.EmailRate` / `IPRate`, via `identity/ratelimit.RedisLimiter` (fail-closed) |
| Audit trail | sessions_audit table: every login/logout/revoke event with sid_hash, user_id, ip, provider |
| Constant-time compare | `hmac.Equal` on the verifier MAC |
| Metrics | `auth_ops_total` (op, outcome) and `auth_op_duration_seconds` (op), from `identity/promobs` |

## CI Fitness Functions

Three automated checks added to piter-now CI (Phase 1, Task 3):

1. **F1 — No Astro→go-grad HTTP on render path**: grep `src/pages/` and `src/layouts/` for fetch/axios/http calls to go-grad host. Login routes excepted. Protects F1: go-grad down → public p99 unchanged.
2. **Per-instance DSN containment (242-FZ)**: in go-grad CI, assert RU instance config references only RU-region DSN hostnames; US only US. No cross-region DSN allowed.
3. **Cookie no-wildcard**: grep HTTP handler source for `Domain=` in Set-Cookie. Any match fails CI. Protects operator/public boundary.

## Deferred Work

| Item | Phase |
|---|---|
| VK ID / Yandex ID providers | 2 |
| Moscow city (msk city_slug + TenantStore row) | 3 |
| US region (separate infra + Google/Apple providers) | 4 |
| Advertiser cabinet UI | NG2 |
| SMS / OTP | not planned |
| Password login (argon2id) | US/Phase-4 (user_passwords table already in schema) |

## ADR Index

- [ADR-001: Region as Deploy Boundary](adr/ADR-001-region-deploy-boundary.md)
- [ADR-002: Provider UID Hashing](adr/ADR-002-provider-uid-hashing.md)
