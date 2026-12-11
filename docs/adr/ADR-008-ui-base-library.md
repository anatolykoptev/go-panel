# ADR-008 — UI base library: Basecoat replaces PM7 UI

- Status: **Accepted** (2026-12-10), amended the same day (see Amendments). Spike on branch `spike/ui-base`, kept as reference only
- Deciders: operator
- Relates: DESIGN.md (tokens, components), CLAUDE.md hard rules 1, 2, 6, 7, ADR-006

## Context

go-panel's visual layer is PM7 UI (`@pm7/core` 2.7.2), embedded byte-identical as
`shell/internal/assets/static/pm7.css` and `pm7.js`. The package has one maintainer
and has not been released since 2025-08-05 (`npm view @pm7/core time.modified`). Our
own CSS and tokens (`shell/styles.templ`: graphite dark, graphite light, iris) sit
on top of it. The operator decided to move the visual layer to an actively
developed library. The data engine (Resource, admintable: sort, filters, paging,
roles, tenancy, CSRF, Trash, stacked mobile cards, settings, i18n) stays ours.

Constraints, unchanged from CLAUDE.md: Go + templ + htmx, server-rendered; the
admin CSP (`default-src 'self'; script-src 'self' 'unsafe-eval'; style-src 'self'
'unsafe-inline'`), no inline handlers, no CDN; assets embedded via `embed.FS`;
consumers (go-grad, go-job, go-nerv, oxanswer/panel) must not need a front-end
build. Extra criterion from the operator: the Payload sites (kisol, koptev.me,
oxdrum, oxfoundry, krolik-marketing) are shadcn/ui on Tailwind v4, so a base that
speaks the shadcn CSS-variable contract (`--background`, `--foreground`,
`--primary`, `--muted`, `--border`, `--radius`, ...) lets panels and sites share
one token vocabulary.

## What PM7 is actually used for (inventory, 2026-12-09)

Read-only grep of go-panel and the four consumers (own code; `vendor/` copies of
go-panel in go-job and go-nerv excluded).

- **go-panel**: classes `pm7-input` (21 uses in templ), `pm7-button` +
  `--primary` / `--outline`, `pm7-card` / `pm7-card-content`, `pm7-checkbox`,
  `pm7-sidebar-item` (+ `--active`). Plus ~50 `--pm7-*` custom properties that the
  token blocks in `styles.templ` and both skins define.
- **PM7 JS is not used by go-panel at all.** No `data-pm7*` attribute and no
  `PM7.` call in any `.templ` or in `admin.js`; sidebar, dropdowns, theme toggle,
  notifications, drag-sort and copy buttons are `admin.js` + htmx. `pm7.js`
  (124 KB, 23 KB gzip) is loaded on every page and does nothing for us.
- **go-grad**: `pm7-muted-foreground` (25, as `var(--pm7-muted-foreground)`),
  `pm7-card` (13), `pm7-input` (10), `pm7-button` (+ `--primary`, `--secondary`),
  `pm7-card-content`, `pm7-border`, `pm7-primary`, `--pm7-menu-shadow` (3).
- **go-job**: `pm7-input` (5), `pm7-card` / `-content`, `pm7-button--primary`,
  linked `/static/pm7.css` from a standalone page.
- **go-nerv**: `pm7-table` (12), `pm7-button` (+ `--sm`, `--ghost`, `--destructive`),
  `pm7-input`, `pm7-select`, `pm7-card`; a test asserts the `pm7.css` and `pm7.js`
  URLs are served.
- **oxanswer/panel**: `pm7-input` (6), `pm7-card` (6).

So the surface that must exist in the replacement is: button (primary, secondary,
outline, ghost, destructive, sizes), input, select, checkbox, card, table, plus the
overlay set the panel wants next (dropdown, dialog, toast, tabs, date input). No
consumer uses a PM7 menu, dialog, tab, accordion, tooltip or slider script.

## Prior art and scoring

Numbers from the GitHub and npm APIs on 2026-12-09 (commits are those since
2026-09-09; the API caps a page at 100). Two independent searches (the templ
docs component-library index and a go-search sweep of server-rendered kits)
surfaced no other maintained kit with the shadcn contract; the long
tail is single-digit-star repos (`LarsArtmann/templ-components`: 9 stars) and
Preline (licence `NOASSERTION`, rejected on licence).

| | Basecoat | shadcn-templ 2.0 (ex templUI) | templUI v1 | DaisyUI 5 | Flowbite 5 | Franken UI |
|---|---|---|---|---|---|---|
| Last release | 1.4.5, 2026-12-08 | 2.0.2, 2026-12-01 (2.0 stable 2026-10-30 after 16 betas) | 1.13.4, 2026-10-30, **deprecated** in go.mod, docs archived | 5.8.3, 2026-11-26 | 5.0.0, 2026-12-05 | 2.1.2 (npm 2026-01-18); last push 2026-06-14 |
| Commits, 90 days | 88 | 100+ | ~12 (v1 branch) | 77 | n/a | 0 |
| Contributors / bus factor | 16; lead has 316 commits; effectively 1-2 | ~27; `axadrn` 2104 of ~2300; 1; main is "issues only, no outside PRs" | same as left | 100+; lead 2719; 1 lead, wide community | company | 2 |
| Stars | 4,524 | 1,816 | (same repo) | 43,150 | 9,412 | 2,604 |
| Licence | MIT | MIT | MIT | MIT | MIT (Pro tier paid) | MIT |
| CSP | Clean: no `eval`, no inline script or style. Docs demos use inline `onclick`; we attach the same calls from a script (12 lines) | Not verified in this spike | Not verified | Trivially clean: CSS only | Popper sets styles through CSSOM; not verified | UIkit JS; not verified |
| JS | Vanilla, modular, 79 KB (21 KB gzip) for all 21 widgets | Vanilla port of Base UI, per component | per component | none (dropdown, modal, tabs are CSS tricks; no menu keyboard model, no toast logic, no date picker) | Vanilla, data attributes | UIkit + Lit |
| Go / templ fit | Plain classes + `data-variant`; thin templ wrappers; **no Tailwind needed**, the CDN CSS is precompiled | Real templ components; needs Tailwind 4 CLI over the templ tree and its copy-in CLI; DOM contract tied to Base UI | same | Tailwind CLI mandatory; class soup in markup | Tailwind plugin | uk- classes |
| Tokens | **shadcn contract** (`--background` ... `--sidebar-*`, `.dark` class) | shadcn contract | shadcn contract | own (`--color-base-*`, `--radius-box`) | own | own (`--uk-*`) |
| Covers (table, dropdown, dialog, toast, tabs, sidebar, forms, date) | all: table, dropdown-menu, native `<dialog>`, toast, tabs, sidebar, form controls, date-picker, select, combobox, command | all | all | table, forms, drawer; no behaviour | all (some Pro) | most |
| Weighted score /100 | **85** | 77 | 68 | 72 | 64 | 50 |

Only Basecoat was run in the spike. For the other kits the registry numbers are measured; the CSP, JS and token cells come from their docs and package layout, and "not verified" marks the ones not even read that far. The ranking does not hinge on them: the token and build columns decide it.

Weights: liveness and bus factor 20, shadcn-token fit 20, CSP and JS cleanliness
15, Go/templ fit and no consumer build 15, coverage of what go-panel uses 15,
migration cost 10, licence 5. Each criterion 0-5.

The brief named the templUI 0.x/1.x line: it is deprecated since 2026-10-30 in
favour of shadcn-templ 2.0, which is now stable (the "beta" caveat no longer
applies) but is one maintainer five weeks into a rewrite that accepts no outside
PRs, and whose output is Tailwind utility classes baked into each component. That
is the opposite of "ship precompiled CSS, consumers need nothing".

## Decision

**Adopt Basecoat (`basecoat-css`, MIT), vendored precompiled, the same way PM7 is
vendored today, with go-panel owning thin templ wrappers and the token bridge.**

1. It is the only candidate that satisfies every hard constraint with no build
   step: the npm package ships `basecoat.cdn.min.css` (all components, Tailwind
   already compiled) and per-widget minified JS. We embed those bytes. No Node, no
   Tailwind CLI, no consumer build.
2. It speaks the shadcn variable contract natively (see "Sharing tokens with the
   sites"), including the `.dark` class on `<html>` that our theme cookie already
   sets.
3. It is active and semver'd (88 commits in 90 days, 6 releases in the last two
   days), and what we embed is plain CSS and vanilla JS: if the project stalls we
   own a frozen, readable artifact, which is exactly where PM7 left us, minus the
   surprise.
4. Markup is semantic HTML plus `data-variant` / `data-size`; no utility classes
   are required, so a templ wrapper is a few lines and our `Resource` output stays
   in Go.
5. Its widgets cover what PM7 never gave us (dropdown with a real menu keyboard
   model, native dialog, toast, tabs, date picker, select, command) without a
   second JS framework.

Rejected: shadcn-templ 2.0 (single maintainer, Tailwind in the build, DOM coupled
to Base UI, rewrite of every wrapper), templUI v1 (deprecated), DaisyUI (no
behaviour, own token names, Tailwind build, so the token-sharing goal fails),
Flowbite (own tokens, Pro gating), Franken UI (stale).

## Spike (this branch)

`/admin/spike/` in the example app: Places list rendered through Basecoat, fed by
the same `placesLister` the Resource uses, behind the same auth, security headers
and theme/skin cookies. `resource.Panel.RenderStandalone` and
`shell.StandaloneDocument` render a tokens-only document (our `:root` rules, none
of the chrome CSS) so the candidate is judged against our tokens without go-panel's
own `.btn` / `.badge` winning the cascade. Shots (1440 and 390, graphite and iris,
light and dark, current vs spike) are in `docs/adr/assets/ADR-008/`; all 46 are in
`~/tmp/gp-ui-spike/`.

| Current | Spike |
|---|---|
| ![current graphite dark](assets/ADR-008/current-places-graphite-dark-1440.png) | ![spike graphite dark](assets/ADR-008/spike-spike-graphite-dark-1440.png) |
| ![current graphite light](assets/ADR-008/current-places-graphite-light-1440.png) | ![spike graphite light](assets/ADR-008/spike-spike-graphite-light-1440.png) |
| ![current iris light](assets/ADR-008/current-places-iris-light-1440.png) | ![spike iris light](assets/ADR-008/spike-spike-iris-light-1440.png) |
| ![current iris dark 390](assets/ADR-008/current-places-iris-dark-390.png) | ![spike iris dark 390](assets/ADR-008/spike-spike-iris-dark-390.png) |

Open states (graphite dark): [dropdown](assets/ADR-008/spike-dropdown-graphite-dark-1440.png),
[dialog](assets/ADR-008/spike-dialog-graphite-dark-1440.png),
[toast](assets/ADR-008/spike-toast-graphite-dark-1440.png). Empty state:
[current](assets/ADR-008/current-empty-graphite-light-1440.png),
[spike](assets/ADR-008/spike-empty-graphite-light-1440.png).

Findings, measured:

- **CSP holds as shipped.** The spike response carries the unchanged
  `SecurityHeaders` CSP; zero console violations across all 46 loads including
  dropdown, dialog and toast interactions; no inline handler in our markup.
  Basecoat's docs wire dialog and toast with inline `onclick`; our 12-line
  `spike.js` does it with `data-gp-*` attributes and `addEventListener`.
- **Weight.** CSS 332 KB raw / 34 KB gzip (PM7: 133 / 23); JS all widgets 79 KB /
  21 KB gzip (PM7: 124 / 23, and unused). Net transfer roughly equal; per-widget JS
  can be loaded on demand later.
- **Both skins and both themes map with one 40-line bridge** (`gp-bridge.css`):
  every right-hand side is an existing go-panel token, so graphite, iris, light and
  dark follow with no per-skin rules. The result in the shots is on-token: surfaces,
  borders, accent, status text.
- **Token collision.** go-panel's `--accent` is the brand blue (fills, focus ring);
  in the shadcn contract `--accent` is the quiet hover surface. Basecoat's Tailwind
  theme compiles `--color-primary: var(--primary)` at `:root`, so the contract must
  be declared on `:root` (a descendant scope silently leaves buttons on Basecoat's
  neutral palette; the first spike run showed exactly that). The bridge had to read
  the fill from the literal `--pm7-primary`. The migration renames our token (below)
  instead of keeping the workaround. `--border` means the same in both.
- **Class-name collision.** go-panel defines unlayered `.btn`, `.badge` and
  `.sidebar*`; Basecoat's rules live in `@layer components`, so unlayered go-panel
  CSS always wins. Our styles must be retired or renamed before a page picks up the
  new look; this is also what makes a compatibility period cheap, because layered
  Basecoat never overrides existing unlayered rules.
- **Gaps Basecoat does not fill, and stay ours:** the six status roles as badge
  variants (it has primary, secondary, destructive, outline); the stacked mobile
  card layout of a list (a plain table scrolls sideways at 390, see the 390 shots;
  our cards are better); the empty state; sticky and sortable header affordances;
  `td` is `nowrap`, so long labels need our wrap rule; our dark `--border-control`
  equals `--border`, so inputs lose their edge in dark (a go-panel token issue the
  spike made visible).
- **No Tailwind utilities ship in the CDN build.** Layout helpers (grid, gap,
  alignment) are ~25 lines of our own CSS, which we want anyway.

## Sharing tokens with the sites

Yes, with one rename. The sites already alias their brand variables onto the
shadcn names (checked in oxdrum-site and electric-site `globals.css`:
`--background: var(--paper)`, `--primary: var(--ink)`, `--muted-foreground`,
`--border`, `--destructive`, `--card`). Basecoat reads exactly that contract, so a
panel skin and a site theme can be the same short alias block over each product's
own palette. Required changes on our side:

1. Move the token blocks out of `styles.templ` into one tokens source, emitted as
   `tokens.css` (today they are mixed with component CSS inside the 782-line
   `layoutStyles`; the spike had to cut them out with a parser).
2. Rename go-panel's `--accent` / `--accent-text` / `--accent-soft` (brand blue)
   to the shadcn meanings: `--primary` for the fill, `--accent` for the hover
   surface; keep the old names as aliases for one release (hard rule 7).
3. Keep the status roles (`--positive` ... `--neutral`) as go-panel extensions;
   shadcn has none besides `--destructive`.
4. Declare the contract on `:root` / `:root.dark` (and `:root[data-skin=...]`).

A site and a panel then differ only by their alias values; the sites' Radix/CVA
components and Basecoat's classes are different implementations of the same look,
which is the right boundary.

## Migration plan

Estimates are focused-engineer days including review and the golden updates; they
assume Basecoat is adopted as decided. Decision gate before phase 1: the operator
looks at the shots.

| Phase | What | Days |
|---|---|---|
| 0 | Land this ADR; keep the spike branch as the reference | 0.5 |
| 1 | **go-panel internals, behind a compatibility layer.** Extract `tokens.css` and rename `--accent` (aliases kept); vendor Basecoat CSS/JS plus its licence; embed; serve `pm7.css` and `pm7.js` URLs unchanged (consumers link them): `pm7.css` becomes `pm7-compat.css` (the `.pm7-*` classes and `--pm7-*` variables re-expressed on the new tokens), `pm7.js` becomes an empty file (go-panel does not use it, no consumer uses a widget). Retire go-panel's own `.btn`/`.badge` in favour of Basecoat's plus status variants. Add templ wrappers (`components.Button`, `Dropdown`, `Dialog`, `Toast`, form controls) and the 12-line event glue as `admin.js` data attributes. Update golden files and `theme_canon_test`. | 6-8 |
| 2 | **Release** go-panel (a `feat:` while 0.x bumps patch; note it in the changelog as visual). Soak on the example app and one consumer staging. | 1 |
| 3 | Consumer PRs, one per repo, each bumps go-panel, re-vendors where vendored, and replaces `pm7-*` classes with the new ones | |
| 3a | go-nerv: `pm7-table` (12), `pm7-button` and variants (about 22), `pm7-input`/`select`; the asserted static URLs stay; 5 templates, 2 tests; re-vendor | 1.5 |
| 3b | go-grad: ~10 Go files with inline templates (admin pages, cabinet overview, salesbot page); `--pm7-muted-foreground` (25) and `--pm7-menu-shadow` (3) token uses; standalone staff-invite page links `pm7.css` | 2-3 |
| 3c | go-job: one standalone registration page (own copy of the card idiom); re-vendor | 0.5 |
| 3d | oxanswer/panel: 5 templ files, `pm7-input` / `pm7-card` | 0.5 |
| 4 | Remove `pm7-compat.css` and the stub `pm7.js` (a 0.x minor, announced), drop `--accent` aliases | 1 |

Total about 12-15 days, of which 6-8 are the go-panel internals; consumers are
mostly mechanical once the compatibility layer exists. The file lists per
consumer are kept out of this public file (consumer repos are private) and are in
the PR discussion.

What breaks per consumer without the compatibility layer: every `pm7-*` class and
`--pm7-*` variable (the counts above), the linked `pm7.css`/`pm7.js` URLs in
standalone pages (go-job registration, go-grad staff invite, go-nerv's asserted
paths), and the `vendor/` copies in go-job and go-nerv. With the layer, nothing
breaks on upgrade; the consumer PR is cosmetic and can land in any order.

### Risks

- **Basecoat is effectively one maintainer** (316 of its commits are the lead's)
  and ships fast (6 releases in 2 days). Mitigation: we embed a pinned file, never
  track `latest`; a release is a deliberate bump with the golden diff as review.
- **Weight** rises about 11 KB gzip on CSS. Mitigation: later, per-component CSS
  import needs a Tailwind step we do not want; accept.
- **Token rename** touches every consumer that reads `var(--accent)` (grep before
  phase 1); aliases cover one release.
- **Visual drift on iris**: its primary button is ink (`--btn-primary-bg`), not
  the accent; the bridge must pick the per-skin button token, decided in phase 1.
- **Dark input edge** (token issue, above) must be fixed in the same phase or the
  forms look flatter than today.
- **Focus and keyboard**: Basecoat's dialog is the native element and its menu has
  a roving-focus model; both need a pass against our existing a11y tests.

### Rollback

Phase 1 is one go-panel release; rollback is pinning the previous version in the
consumer (consumers pin versions, hard rule 7) or reverting the release commit; the
compatibility layer means no consumer is half-migrated. After phase 3 a consumer
rolls back by pinning go-panel to the last pre-phase-4 release, which still serves
the compat classes. Phase 4 is the only irreversible step and is last.

## Consequences

- One vendored CSS/JS pair stays embedded; its provenance and licence travel with it.
- `DESIGN.md` is rewritten against the shadcn contract in phase 1 (tokens table, the
  "tokens that do not exist" list, the new button/badge/card rows).
- PM7 UI is removed from the dependency story entirely in phase 4.
- The spike code (`RenderStandalone`, `StandaloneDocument`, `example/spike*`) is
  throwaway: it is not part of the public API and is removed or promoted to a real
  tokens-only document in phase 1.

## Amendments (plan 2026-12-10)

The implementation plan of 2026-12-10 keeps this ADR's scoring and decision and
changes five points. The spike rendered Basecoat on a tokens-only document and
never inside the real `Layout`; the plan was written against the real chrome.
Where an amendment contradicts the text above, the amendment wins.

**Ruling zero: Basecoat is the component library, not the style** (owner,
2026-12-10). Basecoat supplies markup structure, behaviour (JS), accessibility and
states. go-panel's own look stays: graphite, iris and oxfoundry tokens, spacing,
radii, type, density and the layout of every page. Where a Basecoat default differs
from today's rendering, our value wins through the token bridge or our own rule.
The spike shots show Basecoat's look; they are evidence that the tokens map, not a
target. A pixel change in any migration step needs a reason other than "Basecoat
looks like this": a defect fixed or an owner request. Recorded in `DESIGN.md`
(Component library, not style).

1. **The accent rename is two steps, and the new brand name is `--brand`.** The
   "Sharing tokens with the sites" item 2 above (rename `--accent` to `--primary`,
   keep aliases for one release) cannot be implemented: one name cannot carry two
   values in one release.
   - Step 1: `--brand`, `--brand-text` and `--brand-soft` take today's `--accent`,
     `--accent-text` and `--accent-soft` values; the old names stay as deprecated
     aliases of them, so a consumer's `var(--accent)` stays brand blue.
   - Basecoat's hover surface comes from the override `--color-accent:
     var(--bg-elevated)` (with `--color-accent-foreground`), never from `--accent`.
   - `--primary` is the per-skin primary-button fill (graphite: the old accent
     value; iris: its ink), which is why `--brand` and not `--primary` carries the
     brand colour: iris keeps ink buttons and coloured links.
   - Step 2 is the removal release: `--accent` becomes the shadcn hover surface and
     the aliases and the `--color-accent` override are deleted.
   - `--radius` stays `.375rem` (the control radius, 176 consumer uses); tokens.css
     sets Basecoat's radius scale explicitly. This is the one permanent deviation
     from the shadcn contract.
2. **Basecoat's `.sidebar` rules are stripped at vendor time.** The "class-name
   collision" finding understated it: `.sidebar:not([data-sidebar-initialized])`
   hides the shell's `<aside class="sidebar">`, and `.sidebar:not([aria-hidden])`
   turns it into a fixed overlay. The vendored CSS is produced by a deterministic
   tool (`tools/vendorui`, `strip --class sidebar`) and a test asserts the output
   has no `.sidebar` selector. Chrome (sidebar, rail, groups, tooltips, profile
   block, theme toggle, drawer) stays go-panel's, with its class names unchanged.
   Shipped for the bell in d2c0d0d (A1, `feat(shell): embed Basecoat 1.4.5`).
   The same pass strips every bare element rule (`vendorui strip --drop-bare`):
   Basecoat's `@layer base` is Tailwind's preflight and its components layer has
   `details summary`, and layered or not they restyle a consumer's own `ul`,
   `<details>`, headings and inputs. v0.24.3/v0.24.4 shipped that regression
   (list markers, disclosure triangles and heading sizes changed in OxAnswer);
   `TestVendoredBasecoat_HasNoBareElementRules` now fails on any such rule.
   The one attribute-only component rule that goes with them is
   `[role=radiogroup]{display:grid}`: go-panel renders no radio group, and the
   `.field`/`.fieldset` radio-group layout rules (class-scoped) stay.
3. **The cascade is an explicit `@layer` order**, first line of `tokens.css`:
   `@layer properties, theme, base, components, utilities, gp-compat, gp-tokens;`
   (outcome of A5: only custom properties are layered, see below). Our tokens beat
   Basecoat's theme defaults; our unlayered rules beat Basecoat's components, and
   consumer CSS (unlayered) beats every layer. "Unlayered go-panel CSS always wins" in the Findings above holds only until
   that move; the order statement replaces it.
4. **The compatibility `pm7.css` is generated, not hand-written.** `vendorui keep`
   extracts the 15 used `.pm7-*` rules and the `--pm7-*` blocks from the old file,
   wraps them in `@layer gp-compat`, and gives every `var()` a literal fallback so a
   standalone page that links only `pm7.css` renders as it does today. The URL
   stays; `pm7.js` becomes an empty stub. This replaces the hand-built
   `pm7-compat.css` in Migration plan phase 1.
5. **Bell first.** Phase 1 does not start with tokens. The first change embeds
   Basecoat (hashed asset URLs, token bridge onto all three skins in light and
   dark, CSP clean) and moves the notifications bell onto it, which doubles as the
   coexistence gate: Basecoat CSS and JS run inside the real `Layout` under the
   unchanged CSP. Shipped in d2c0d0d and released as v0.24.3. The remaining phase 1
   work follows in separate releasable steps: delivery and caching, CSS moved out of
   templ, generated compat, tokens and skins, wrappers, overlays; then the single
   visual release, the consumers one PR each, and the removal release.

Also fixed by the plan: the login page's inline `<script>` moves to an embedded
`login.js`, so no inline script remains and the CSP needs no nonce; `'unsafe-eval'`
is dropped only after no consumer uses `hx-on`.

`example/spike*`, `resource.Panel.RenderStandalone` and `shell.StandaloneDocument`
stay out of main; the spike branch is the reference, and the Basecoat licence text
it carries is now vendored with the assets.

## Outcome of task A4 (pm7.css generated, pm7.js reduced)

- `static/pm7.css` is now generated by `vendorui keep` from `pm7-upstream/pm7.css`
  (the upstream copy, a tool input that is not embedded): the 21 classes in
  `tools/vendorui/pm7keep.go`, the token and root blocks, the `@keyframes` they
  use, plus the page defaults (reset, focus ring, scrollbars) every page inherits.
  122 KB became 27 KB. A4 left it unlayered: an unlayered pm7 rule beats the skins'
  lower-specificity rules, and v0.24.7 shows the iris and oxfoundry active sidebar
  item as a white pill because of it.
- `static/pm7.js` keeps its URL but is a 0.9 KB hand-written file. The Context
  above says pm7.js "does nothing for us"; that was wrong in one respect: on load
  it adds the sparkle markup (`.pm7-button__6stars`) to every primary button, and
  the rules in pm7.css animate it on hover. The owner's rule is that our look stays,
  so that one behaviour is kept (CSP-clean, no inline script) instead of stubbing the
  file empty. Nothing in go-panel, go-grad, go-job, go-nerv or oxanswer reads a
  `PM7` global or a `data-pm7*` attribute.

## Outcome of task A5

- The layer order above is in `tokens.css`, and the token contract (the old
  `bridge.css`) is folded into it. `--brand*` are the interaction colour; `--accent*`
  are aliases of them. Skins set `--brand*` and `--primary`.
- **Deviation from the plan: `gp.css`, the skins and `pm7.css`'s rules stay
  unlayered; no `gp-components` layer.** Measured against v0.25.0 (computed style of
  every element in six skin x theme combinations on seven pages, then the pixel
  matrix): every arrangement that layers pm7's class rules against the panel's rules
  changes pixels. pm7 in the last layer wins every tie (sidebar item padding, weight,
  border). pm7 low loses the `!important` contest (layers reverse for important: the
  white active-sidebar pill went indigo), the specificity contest against the panel's
  `*{padding:0}` (`.pm7-card` lost its padding on `/admin/today`) and the focus
  contest (a focused `.pm7-input` lost pm7's border colour in graphite). A layer cannot
  say "wins on specificity, loses ties". So the plan's `gp-components` layer and
  `gp-compat` last position are not built; the rules keep today's cascade, by
  construction. What is layered: `gp-tokens` (tokens.css and the skins' token blocks)
  and `gp-compat`, the `--pm7-*` custom properties that `vendorui keep --preset pm7`
  now splits out (`SplitVars`): unlayered, pm7's variable blocks would beat the
  layered tokens. `properties` is named because a layer the statement lacks is
  appended after all others and wins. Revisit when pm7 is gone (Phase C).
- **Basecoat's unlayered theme defaults.** Basecoat ships `:root{--background:oklch..}`
  and `.dark{..}` outside any layer; they beat `gp-tokens`. The vendoring step now
  wraps them in `@layer theme` (`strip --layer-vars theme`).
- **`--destructive` stays `var(--btn-danger-bg)`**, not `var(--negative)` as B.2
  says: graphite's danger fill (#b91c1c) differs from its status red (#a3231a), and
  the rule is that pixels stay. `--hover-mix` is declared but not read for the same
  reason.
- **typeset.css is not adopted.** On `/admin/prose/` it changes 40 of 50 elements: h1
  30px to 26.25px, paragraph line-height 22.5px to 26.25px, link weight 400 to 500,
  strong 700 to 600, the code face. Our prose look stays.
- Dark `--border-control` (and so `--input`) was the hairline `--border` (#2b2b2b,
  1.16:1 on `--bg-raised`); it is #737373 now (3.48:1). The one planned pixel change:
  dark graphite control edges (filter chips, inputs).

