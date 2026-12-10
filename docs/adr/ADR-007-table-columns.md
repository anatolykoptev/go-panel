# ADR-007 — List tables: our engine, Filament/TanStack column model, templUI visual details

- Status: **Accepted** (2026-12-09): engine stays go-panel's; operator chose to take templUI's table look where PM7 has none
- Deciders: operator
- Relates: ADR-003 (framework core), DESIGN.md § Tables

## Context

A list column was sized by the browser from the longest word in it. On an API-keys
list (OxAnswer) the primary label wrapped one word per line in a narrow column
while three date columns took generous width, and the table was capped at 48 rem
inside Settings. Every consumer (go-grad, go-job, go-nerv, oxanswer) renders its
lists through `resource.Resource`, so the defect and its fix are shared.

The operator's rule: integrate a ready solution, never write from scratch. So the
question is whether a ready table can replace `listTable`.

## Candidates

| Candidate | Licence | Activity | Column model | Fit |
|---|---|---|---|---|
| templUI / shadcn-templ `components/table` | MIT | ~1.8k stars, 145 releases, active | none: bare `Table/Header/Row/Head/Cell` wrappers taking a class string | Tailwind classes (`cn-table-*`, utility merging); markup only |
| LarsArtmann/templ-components `display.Table` + `DataTable` | MIT | 9 stars, pushed 2026-12-09, single author | label, sortable, sort key; no kind, width, align, wrap, clamp, secondary line | Tailwind v4 + `tailwind-merge`; its own sort-URL builder; htmx optional |
| xraph/forgeui DataTable | MIT | 10 stars, last push 2026-05 | built on templUI, same gap | Tailwind; a whole framework as dependency |
| Client grids: AG Grid, TanStack Table, Tabulator | MIT / MIT / MIT (AG Grid Enterprise is commercial) | very active | the best column models | own the DOM and the data: sort, filter and paging move to the browser, a JS build and bundle are required, and the admin CSP and "no Node build, no CDN" rules (CLAUDE.md hard rules 1-2) fight a hydrated grid. go-panel sorts, filters and pages in Go (`admintable` + `ListQuery`) and swaps with htmx |

None of the templ candidates solves the defect: the missing piece is the column
model (which column grows, which hugs, how numbers align), and they do not have
it. Adopting one would also replace go-panel's single token stylesheet with
Tailwind utilities, add a Node/Tailwind build, and throw away what `resource`
already buys (Resource-declared columns, `admintable` sort URLs, filter chips,
Trash, stacked cards, role gating). The value of go-panel is the Resource, not
the `<table>` tag.

## Decision

Keep the table here and **port the column model** from the two mature references
instead of inventing one:

- Filament Tables: `grow()` (one column takes the free width, the rest hug),
  `alignEnd()`, `wrap()` + `lineClamp(2)`, `description()` (a second line under the
  cell), `width()`.
- TanStack Table: a column's size is a property of the column definition
  (`size/minSize/maxSize`), never of the content.

`resource.ColumnKind` (`primary | compact | numeric | actions`, default: first
column primary, `Align:"right"` numeric, rest compact), `Resource.ColumnKinds`
(keyed by `Column.Key`), `Cell.Sub` (second line), `Cell.Title` (tooltip) and
`TimeCell` implement exactly that, with the sizing in CSS custom properties
(`--col-primary-min`, `--col-compact-max`) on `.crm-table`. Backwards compatible:
a consumer that sets nothing gets the defaults; `Column.Width` and `Column.Align`
still win.

## Visual layer

Order of sources: (1) go-panel's PM7 tokens and conventions (card box, `--border`,
`--border-subtle`, mono caps header, `--row-hover-bg`) so the table reads as part
of the same family as cards, menus and inputs; (2) templUI's table
(`components/table`, MIT, `cn-table-*` in its vega style) only for what PM7 lacks:
the 2.5rem header height, the tighter cell padding, the hover/selected row pattern
(`bg-muted/50`), caption, footer, the overflow wrapper and the `data-slot` /
region markup. Tailwind utilities were compiled by hand into plain CSS over the
existing tokens (muted -> `--bg-deep`, muted-foreground -> `--text-secondary`,
foreground -> `--text-primary`); there is no second palette and no dependency.
Attribution: `THIRD_PARTY.md` and a comment on the CSS block. Row dividers only
and a borderless table were tried and dropped: beside PM7 cards they read as a
shadcn island.

## Not ported

- Sticky header: `.crm-table-scroll` is an `overflow-x:auto` container, which
  pins `position:sticky` to the wrapper, not the viewport; a real sticky header
  needs a different scroll structure. Deferred, not rejected.
- Column visibility toggles, reorder, resize, pinning: client state; no consumer
  asks for it.
- Selection and bulk actions: separate feature.

## Consequences

Every list gets a growing primary column and nowrap compact columns at once. The
`resource/testdata/i18n` goldens change (class attributes); consumers switch their
hand-built `crm-table` markup and per-cell `style="white-space:nowrap"` to the new
fields in their own version-bump PRs.
