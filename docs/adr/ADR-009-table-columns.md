# ADR-009 — List tables: our engine, Filament/TanStack column model

- Status: **Accepted** (2026-12-09): engine stays go-panel's; the visual layer is decided by ADR-008 (Basecoat UI)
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

Out of scope here. The table's look (header, row height, hover, dividers, caption,
footer, markup hooks) is decided by ADR-008 (Basecoat UI migration). This ADR
keeps only the Go column API and the CSS that sizes columns by kind, written over
the existing tokens so it carries over. An earlier iteration ported templUI's
table styles; it was dropped in favour of ADR-008, so no templUI code or
attribution ships.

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
