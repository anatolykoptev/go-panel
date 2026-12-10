# ADR-006 — Capabilities a mature admin ships on are on by default

- Status: **Accepted** (2026-12-09)
- Deciders: operator
- Relates: ADR-003 (go-panel as the durable framework core), ADR-005 (role gating),
  `CAPABILITIES.md` (the generated list), DESIGN.md § Settings area

## Context

`MountSettings` was opt-in, so a consumer that never knew to call it (a new panel
on go-panel v0.23.21 had no settings at all) shipped without a profile page, a
password change or an appearance choice. Mature admin panels do the opposite: the
operator-facing basics exist from the first request and a consumer turns them OFF.
An opt-in basic is a feature each consumer rediscovers late, or hand-rolls — the
failure this repo exists to prevent (CLAUDE.md, the reuse rule).

## Decision

A capability is **on by default, with a named opt-out**, unless one of three
exceptions applies. Each exception stays opt-in and says so, with the reason, in
`CAPABILITIES.md`:

1. **It needs consumer data or config** that a default cannot invent (a TOTP key,
   a soft-delete column, a language list, a tenant column, pgvector).
2. **It changes money or auth semantics** (roles, two-factor, who may sign in).
3. **It could expose unscoped data** (MCP, global search across tenants).

A default must also be safe where its prerequisites are missing: it **drops the
part it cannot back and logs why** (no `EpochStore` -> no password row), it never
panics a consumer's startup and never falls back to an unconditional write.
`CAPABILITIES.md` is generated from `capabilities.Features` and a test fails when
the file differs, or when an ON row's proof test does not exist.

## The table

"Mature panels" cites what each documents as its default; Filament rows were checked
against its current docs (breadcrumbs, theme switcher and global search are on and
switched off with `breadcrumbs(false)`, `themeSwitcher(false)`, `globalSearch(false)`);
the others are stated from each product's documented behaviour and are not
re-verified line by line.

| Feature | Today (v0.23.28) | Mature panels | New default | Opt-out |
|---|---|---|---|---|
| Settings area (profile, security, appearance) | opt-in `MountSettings` | Filament user menu (profile page itself is opt-in there), Django admin password-change and logout, Nova user menu | **on** | `MountSettings(SettingsConfig{Disabled: true})` |
| Settings gear beside the name | separate row, only with settings | Filament and Nova user menu in the header | **on** wherever settings is | `ProfileConfig.LegacySettingsRow` |
| Account rows (password, sign out elsewhere) | opt-in via the `Store` | Django admin, Filament profile | **on** when the authenticator's store is an `EpochStore` and `CSRFKey` is 32 bytes; otherwise dropped, logged | `Disabled`, or an explicit store-less `MountSettings` |
| Profile name and role | on with `BcryptTOTPAuth` | all | on (unchanged) | - |
| Sign out | on | all | on (unchanged) | none (a proposed `Config.HideLogout` is PR #218) |
| Light/dark toggle | on | Filament theme switcher, Django admin | on (unchanged) | none |
| Sort, filter chips, pagination | on per Resource | all | on (unchanged) | - |
| Empty states | on | React-Admin, Filament | on (unchanged) | `Strings` |
| CSRF on writes | on (a Writer without `CSRFKey` panics) | Django, Laravel | on (unchanged) | none, by design |
| Security headers, CSP | on for rendered pages | Django `SecurityMiddleware` | on (unchanged); PR #216 widens it to every route | none, by design |
| Skin picker | opt-in `Config.Skins` | Filament theme options | **opt-in** | exception 1: the consumer names the skins |
| Two-factor enrollment | opt-in `MountTOTPEnrollment` | Filament opt-in, Django via a package | **opt-in** | exceptions 1 and 2: key, store, sign-in semantics |
| Interface language, per-record locales | opt-in `Config.Strings`, `Config.Locales` | Filament, Django i18n | **opt-in** | exception 1: the language list is the consumer's |
| Trash and undo | opt-in by data (`Writer.Restore`, `TrashLister`) | Laravel soft deletes, Filament: opt-in per model | **opt-in** | exception 1: needs soft-delete rows |
| Role gating | opt-in `RequiredRole` | policy/permission based | **opt-in** | exception 2 |
| Tenant scoping | opt-in `Scope`, `Resolver` | Laravel multitenancy packages | **opt-in** | exception 3 |
| MCP surface, semantic search | opt-in packages | none | **opt-in** | exceptions 3 and 1 |
| Breadcrumbs | not built | Filament and Django admin: on | **not built**: build it, default on with an opt-out (presentation only) | - |
| Global search / command palette | not built | Filament and Nova: on | **not built**: build it, on for resources that declare what is searchable, never unscoped across tenants | - |
| Audit log of writes | not built | Django admin `LogEntry`: on | **not built**: a `Writer` hook plus a consumer store; opt-in until a store exists (exceptions 1 and 3) | - |
| Health page | not built | none of the surveyed panels ship one | **not built**: left to the consumer's `/healthz` | - |

## Consequences

- Every panel that did not opt out now serves `{base}/settings/` and draws the gear.
  This is a behaviour change released as a minor with a `!` commit; each consumer's
  impact is checked before its bump (a consumer that owns `/settings` through its
  own outer mux keeps winning: the gear then goes to the URL it set).
- `MountSettings` stops panicking on a second call: calls extend the area.
  `AddSettingsPage` is the one-page form.
- The three "not built" rows are followups, not part of this change; the table is
  their written recommendation.
- Adding a default means adding a row to `capabilities.Features` with a proof test;
  the file regenerates in the same PR.
