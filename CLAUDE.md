# go-panel — Repo Rules

Reusable Go admin-panel framework: declarative resources → list + detail + edit +
sidebar + auth + tenancy, rendered with templ + htmx. Consumed by go-grad,
go-job, go-nerv (oxpulse-admin is migrating, it does not import go-panel yet).
Module `github.com/anatolykoptev/go-panel`, Go 1.27 (`go.mod`).

**Read [CAPABILITIES.md](CAPABILITIES.md) before building a page in a consumer** — it lists what is on by default (settings, the gear, CSRF, headers, …), the exact call for each opt-in, and what is not built yet; it is generated from `capabilities/`, never hand-edited (`go run ./capabilities/cmd/gen > CAPABILITIES.md`, a test fails on drift). Why each default is what it is: [ADR-006](docs/adr/ADR-006-default-on.md).

**Read [DESIGN.md](DESIGN.md) before touching anything that renders** — and before
building a new admin on go-panel: its *Components → Index* table maps every need
(timeline, action queue, stepper, bars, notices, stat tiles, settings, company
scoping, links and history) to the thing that already exists. All docs:
[docs/INDEX.md](docs/INDEX.md). It is the design system and it is derived from this
code, not aspirational.

## The rule this repo exists to enforce

**A list of rows is a `resource.Resource`. Nobody hand-writes a table.**

The whole value of go-panel is that one declaration buys sorting, filter chips,
pagination, cross-resource links, badges, role gating, tenant scoping, CSRF, the
Trash, and a single stylesheet — and that every screen across every consumer
looks and behaves the same. A `<table>` built with `fmt.Fprintf` in a consumer
repo throws all of that away and starts a second design system that nobody
maintains.

So when a consumer needs something the framework cannot express:

> **Add the primitive HERE. Do not work around it downstream.**

The fix then lands on every panel at once, and the next person hits a feature
instead of a wall. A downstream workaround is invisible to this repo and is
discovered later as an inconsistency — which is exactly how it goes wrong.
Measured 2026-08-21 on go-grad: a report page needed a period selector that
`admintable.FilterSpec` could not express (it only emits `WHERE`, and the grain
changes `GROUP BY`). The page was hand-rolled downstream instead. It shipped with
two undefined CSS variables, an unstyled `tfoot`, and a re-invented pill that
duplicated `.filter-chip` — none of which could happen inside the framework.

`Lister` is arbitrary SQL. "My rows are computed, not stored" is **not** a reason
to leave the framework.

## Architecture

- `resource/` — `New`/`Register`, list + detail + edit handlers, `Views` and filter
  chips, `Relations` cross-links, `Writer` forms, the Trash; `MountPage` (non-list
  pages), `MountAction` (CSRF-checked POST targets), `MountSettings` / `AddSettingsPage` (settings
  area, ON by default), `MountTOTPEnrollment` (2FA self-service); `RequiredRole` role gating.
- `shell/` — layout, sidebar (groups, badges, profile, collapse), login/MFA pages,
  embedded static assets including all CSS (`static/css/`: tokens, gp, brand, login, skins), skins (graphite, iris, oxfoundry).
- `components/` — pure templ blocks: `Grid`/`StatCardView`/`KPIStrip`/`Sparkline`,
  `NoticeView`, `QueueList`/`QueueRowView`, `StepperView`, `FunnelView`, `Timeline`,
  `OccupancyBoard`, `UnitStrip`, `Switch` and the `Settings*`/`Theme*` primitives,
  `PostAction`. Small on purpose; it grows the moment a consumer would otherwise
  hand-write a block twice. Imports only templ + stdlib.
- `auth/` — `HMACAuth` (single operator) and `BcryptTOTPAuth` + `PgxAccountStore`
  (multi-user, `panel_accounts`, roles, TOTP second factor with recovery codes,
  optional login rate limit).
- `tenant/` — request scoping: a `Resolver` yields the `Tenant`, a `Resource.Scope`
  names the SQL column it filters. Resolved INSIDE `Handler()` since v0.19.0.
- `i18n/` (chrome wording, English + Russian presets), `locale/` (per-locale
  editing of `Translatable` fields), `csrf/`, `render/` (htmx helpers, markdown),
  `identity/` (public magic-link login), `semantic/` (pgvector search), `mcp/`
  (Resources as MCP tools), `example/` (runnable panel + showcase).
- ADRs in `docs/adr/`. Read ADR-003 before changing the framework core.

`go-panel` imports `go-kit` only for `admintable` (the Sort/Filter spec) and
`go-mcpserver` only in `mcp/`. Keep it that way — consumers wire the server
themselves.

## Hard rules

1. **No CDN, no external font or script host.** All CSS/JS is embedded and
   served from the panel. Deployments sit behind ТСПУ; an external fetch is a
   dead page, not a slow one.
2. **No inline event handlers.** The admin CSP drops them. Interaction is htmx
   attributes on real `<button>`/`<a>` elements.
3. **Never build SQL from a raw request inside a `Lister`.** `ListQuery` carries
   `WhereConds`/`WhereArgs` (author-declared `SQLExpr` + literal ops only),
   `Tenant`, `Sort`, paging. Anything else the Lister needs must arrive as a
   declared, framework-validated field — add one rather than reading the request.
4. **`Spec.SQLExpr` and `Filter.SQLExpr` are author constants.** Never derived
   from user input. `Register` panics at startup on an invalid Spec/FilterSpec —
   that panic is a feature.
5. **A closed enum may become markup; an open string may not.** `switch` over
   known values and emit fixed literals; anything else goes through
   `html.EscapeString` as plain text.
6. **Only use CSS custom properties that exist.** An undefined `var()` drops the
   declaration silently. `DESIGN.md` lists the real set and the ones people
   invent by mistake.
7. **Backwards compatibility is a public contract.** Consumers pin versions;
   a renamed exported symbol is a breaking change and needs the major/minor bump
   release-please derives from the commit type.

## Build / verify

```bash
make check       # build + vet + test -race + golangci-lint + govulncheck
make gen         # after editing any .templ (go tool templ generate ./...) — commit the generated _templ.go
```

`make check` is the local gate. CI (`.github/workflows/ci.yml`) runs the same steps
spelled out, plus a stale-codegen check (`templ generate` then `git diff --exit-code`)
and `make preflight-db` (Postgres-backed `auth` tests, needs docker); a PR that
changes only docs skips that job (docs-only lane). The golden files in
`shell/testdata/` (`chrome_zero_golden.html`, `login_zero_golden.html`,
`mfa_zero_golden.html`) are golden: a chrome change must update them in the same
commit, and the diff is the review artifact for anything visual.

## Releases

release-please, conventional commits, `bump-patch-for-minor-pre-major: true`
(below 1.0.0 a `feat:` bumps PATCH). Never `git tag` by hand — it desyncs the
manifest. A consumer upgrade is a separate PR in the consumer repo.

## Lockstep development with a consumer

`replace github.com/anatolykoptev/go-panel => ../go-panel` in the consumer's
go.mod while iterating. Remove it before the consumer's PR merges — a `replace`
that reaches main breaks every other consumer's build.
