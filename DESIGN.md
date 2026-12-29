# DESIGN.md — go-panel

The design system every admin built on go-panel inherits. Written from the code,
not from intent: every token, class and component named here was read out of
`shell/internal/assets/static/css/` (tokens.css, gp.css), `resource/list.templ` and `components/`.

Consumers (go-grad, go-job, go-nerv; oxpulse-admin and new admins to come) do not get to invent a second system.
If a page needs something this document does not name, the change belongs
**upstream in go-panel**, not in a hand-rolled block downstream. That rule is the
whole point of the file — see [The reuse rule](#the-reuse-rule).

## Register

**Product, not brand.** These are internal operator tools: an admin looking at
rows of live data, several times a day, usually alongside a terminal. Design
serves the data. Nothing here is marketing surface.

**Canon.** go-panel ships the fleet admin canon v2.1 (go-nerv `DESIGN.md`): Linear-class
structure on VS Code graphite, one restrained blue accent, surgical 1px rules,
air over chrome, colour reserved for status and interaction. Two themes share one
vocabulary: **graphite dark** (canon v2.1 verbatim, the default) and **graphite
light** (VS Code Light Modern family: hue-flat neutrals, the same single blue,
the same six status roles). The theme is the `sb-t` cookie, not the OS; a
missing or unrecognised cookie renders dark. Where a page and this file
disagree, the page is wrong.

## Component library, not style

Basecoat is the component library: markup structure, behaviour (JS), accessibility
and states. It is not the style. go-panel keeps its own visual language: the
graphite, iris and oxfoundry tokens, spacing, radii, type, density and page
layouts. Where a Basecoat default differs from today's look, ours wins, through the
token contract in `tokens.css` or our own rule. No restyling toward the shadcn look; a
visible pixel change needs a reason (a defect fixed or an owner request).

## Tokens

All go-panel CSS is embedded and linked from `{basePath}/static/css/` (`tokens.css`,
`gp.css`, then the skin's files; content-hashed, immutable URLs), never inlined;
`pm7.css` is linked at `{basePath}/static/pm7.css` for the `pm7-*` component
classes. No CDN, no external font host — deployments behind ТСПУ must work.
Bare `:root` is the light palette, `:root.dark` the dark one; a token declared
once as an alias (`--text-muted:var(--text-secondary)`) resolves per theme.

### Cascade layers and the token contract

The first rule of `tokens.css` is the cascade, and `Layout`, `StandalonePage`,
login and MFA link `tokens.css` first:

```
@layer properties, theme, base, components, utilities, gp-compat, gp-tokens;
```

Custom properties are layered, and one rule. `gp-tokens` is `tokens.css` and the skins' token
blocks; `gp-compat` is the `--pm7-*` blocks of `pm7.css`, below the tokens (an unlayered
variable block would beat them); `theme`, `base`, `components` and `utilities` are
Basecoat's. Every rule but one stays unlayered: `gp.css`, `brand.css`, `login.css`, the skins'
chrome and auth files and the class rules of `pm7.css`, linked in that order, compete on
specificity and source order exactly as before, and they beat Basecoat's layers as
before. Wrapping them in a layer was measured and rejected: a layer cannot say "wins on
specificity, loses ties", and pm7's class rules do both against the panel's (a focused
`.pm7-input` draws pm7's primary border over the panel's rule; the iris and oxfoundry
active sidebar item is a white pill because the skin's `!important` beats pm7's). The one
is the reset of margins and paddings, in `@layer base`: unlayered it beat Basecoat's own
paddings, and the text of an input, a select, a card or an alert touched the border. Consumer CSS is unlayered and beats the
tokens. Basecoat's own shadcn defaults (`:root{--background:..}`, `.dark{..}`) are moved
into `@layer theme` when the file is vendored (`strip --layer-vars theme`); left
unlayered they would beat the contract.

The shadcn contract is declared on `:root` in `tokens.css`, because Basecoat compiles
`--color-x: var(--x)` there: `--background --foreground --card --popover --primary
--secondary --muted --destructive --input --ring` with their `-foreground` pairs, the
radius scale (`--radius-sm/-md/-xl`), `--shadow-popover`, `--sidebar-w`,
`--sidebar-rail-w` and `--hover-mix`. `--primary` is the per-skin primary-button fill
(`--btn-primary-bg` is its alias); `--primary-foreground` is `--on-btn-primary`.
`--brand`, `--brand-text` and `--brand-soft` are the interaction colour (what
`--accent*` meant); `--accent*` stay as aliases for consumers until step 2 of the rename.
`--color-accent` is `--bg-elevated`: Basecoat's hover surface, not the brand blue.
`--sidebar-w`/`--sidebar-rail-w` are read by `.sidebar`. Not applied yet: `--hover-mix`
(the `--btn-*-hover` hex values stay, a computed mix would change them).

### Neutrals (hue-flat, never `#000` as a ground)

| Token | Dark | Light | Use |
|---|---|---|---|
| `--bg-deep` | `#141414` | `#f3f3f3` | page base, sidebar, table head, `<pre>` wells |
| `--bg-base` | `#181818` | `#f8f8f8` | main content column |
| `--bg-raised` | `#1f1f1f` | `#ffffff` | tables, the one container level |
| `--bg-elevated` | `#282828` | `#ececec` | row hover, inputs (dark), neutral badges |
| `--border` | `#2b2b2b` | `#d4d4d4` | structural 1px rules |
| `--border-subtle` | `#232323` | `#e5e5e5` | row dividers, sidebar edge |
| `--border-control` | `#2b2b2b` | `#858585` | edge of inputs, chips, secondary buttons (light reaches 3:1, WCAG 1.4.11) |
| `--track` | `#404040` | `#c8c8c8` | funnel / progress track (≥1.5:1 on every ground) |
| `--text-primary` | `#d6d6d6` | `#242424` | body, cell values |
| `--text-secondary` | `#9a9a9a` | `#595959` | labels, metadata, column heads (AA on every ground) |
| `--text-faint` | `#6a6a6a` | `#8a8a8a` | DECORATIVE ONLY (3.05 / 3.45 on raised) — never text that carries meaning |

### Accent — one blue, interaction only (≤10% of a screen)

| Token | Dark | Light | Use |
|---|---|---|---|
| `--accent` | `#0078d4` | `#005fb8` | fills (primary button, active nav), focus ring |
| `--accent-text` | `#4daafc` | `#005fb8` | links, active-state text |
| `--accent-soft` | `#04395e` | `#d6e6f7` | selected / active-chip background |

White on `--accent` is 4.53:1 (dark) / 6.31:1 (light). There is no second accent.

### Status roles (badges, notices, tones, deltas)

Solid dim background + bright text of the same hue. **No `rgba` badge or notice
backgrounds, no violet anywhere** — both are tested.

| Role | Dark text / bg | Light text / bg | Meaning |
|---|---|---|---|
| positive | `#52d99a` / `#113327` | `#0b6a3a` / `#d9f2e3` | done, active, up |
| warning | `#e8b04f` / `#332711` | `#7a4a00` / `#fbecc8` | pending, follow-up |
| negative | `#f28b82` / `#3a1d1a` | `#a3231a` / `#fbe3e0` | failed, overdue, down |
| info | `#4daafc` / `#0f2c44` | `#005fb8` / `#dbe9f8` | in flight, new |
| special | `#f0a15c` / `#38220f` | `#944000` / `#fbe5d2` | evaluation (orange; replaces purple) |
| neutral | `#9a9a9a` / `#282828` + 1px `--border` | `#595959` / `#ececec` + 1px `--border` | tags, unknown fallback |

Tokens: `--positive` `--positive-bg` … `--neutral` `--neutral-bg`.

### Legacy names (kept; resolve onto the canon)

| Legacy | Resolves to |
|---|---|
| `--bg-surface` | `--bg-raised` |
| `--text-muted`, `--text-label` | `--text-secondary` (their consumers — table heads, sidebar labels — are load-bearing and must hold AA) |
| `--accent-link`, `--accent-light` | `--accent-text` |
| `--accent-dim` | `--accent-soft` |
| `--accent-glow` | translucent accent wash (`rgba`), sidebar hover only — never a badge ground |
| `--green` / `-dim` / `-light` | `--positive` / `-bg` / `--positive` |
| `--yellow*` | warning · `--red*` negative · `--teal*` info |
| `--orange*`, `--purple*` | special (violet is retired) |
| `--badge-gray-fg` | `--neutral` |
| `--fit-*`, `--suc-*`, `--ou-*` | status roles (`suc-strong` info, `suc-moderate`/`longshot` neutral) |
| `--btn-primary-bg` | `--accent` (hover `#006abe` dark / `#00539f` light); `--btn-danger-bg` `#b91c1c` |

### Contrast (WCAG relative luminance, asserted by `resource/theme_canon_test.go`)

| Pair | Dark | Light |
|---|---|---|
| primary on deep / base / raised / elevated | 12.68 / 12.22 / 11.34 / 10.14 | 13.99 / 14.62 / 15.52 / 13.14 |
| secondary on deep / base / raised / elevated | 6.55 / 6.31 / 5.86 / 5.24 | 6.31 / 6.60 / 7.00 / 5.93 |
| accent-text on deep / base / raised / elevated | 7.43 / 7.16 / 6.65 / 5.95 | 5.68 / 5.94 / 6.31 / 5.34 |
| accent-text on accent-soft | 4.83 | 4.96 |
| white on accent / primary hover | 4.53 / 5.52 | 6.31 / 7.67 |
| positive · warning · negative · info · special · neutral on own bg | 7.70 · 7.47 · 6.41 · 5.79 · 7.09 · 5.24 | 5.66 · 6.39 · 6.10 · 5.11 · 5.76 · 5.93 |

`--text-secondary` on `--accent-soft` is 4.26 in dark: not an allowed pair (an
active chip uses `--accent-text`). A new pair is checked before it lands; the
test also derives pairs from every stylesheet rule that sets a background and a
colour.

### Type, spacing, geometry

`--font-sans` system stack · `--font-mono` (`ui-monospace, SF Mono, JetBrains
Mono, Menlo`) for instrument labels, badges, ids. **Floor: 11px, nothing smaller**
(tested). Body `.9375rem` / 1.5.

| Step | Size | Weight | Use |
|---|---|---|---|
| page title | 22px / 1.2, −.012em | 650 | `.page-header h2`, login title |
| section title | 17px / 1.35 | 600 | `.detail-section-title`, trash sections — sans, sentence case |
| body | 15px | 400 | prose, cell values, `.row-name` (600) |
| meta | 13px | 400 | `.row-sub`, `.page-header p`, secondary text |
| badge / chip | 12px | 500 | `.badge`, `.filter-chip` |
| micro | 11px mono caps, .06em | 600 | column heads, field labels, sidebar group labels |

Rhythm: 8 in a control, 16 in a group, 24 between groups, 40 between sections;
page gutter 32; content max-width 1400px. Radius **6px** controls
(`--radius`), **10px** surfaces (`--radius-lg`). Table cells `12px 16px`
(rows ≥44px). One focus treatment everywhere: 2px `--accent` ring, offset 2px.

### Tokens that DO NOT exist

There is no `--text`, no `--bg`, no `--fg`, no `--surface`. A `var()` naming one
is invalid at computed-value time, so the whole declaration is dropped and the
element silently falls back to inherited styling — no console error, no visual
error either if the fallback happens to look plausible. **Measured 2026-08-21:**
a period selector written with `background:var(--text);color:var(--bg)` rendered
its selected chip identical to the unselected ones.

Before using a token, confirm it: `grep -oE '\-\-[a-z0-9-]+:' shell/internal/assets/static/css/tokens.css | sort -u`.

## Components

### Index — look here before writing markup

Everything in this table already exists. Each row names the thing, where it is
described below (or in its own doc), and the one case it is for. If your need is
on the left, use the right; do not rebuild it.

| You need | Use | Described in |
|---|---|---|
| A list of rows: sort, filter, page, links, badges | `resource.Resource` + `resource.Register` | [The reuse rule](#the-reuse-rule) |
| Paging and filters for computed rows | `resource.PageSlice`, `resource.PagerView`, `resource.FilterBar` | [Computed rows](#computed-rows) |
| A table within a dashboard or preview | `resource.TableView(resource.TableSpec{...})` | [Embedded tables](#embedded-tables) |
| A link, inline code or custom cell | `resource.LinkCell`, `CodeCell`, `ComponentCell` | [Embedded tables](#embedded-tables) |
| Mode / period / status selector | `Filter.Filters` with `Allowed`, `Resource.Views`; labels via `FilterLabels`, `FilterGroupLabels`, `ViewsLabel` | Filter chips |
| A link from a list row to its record | `Row.ID` (plain first cell links to `{base}/{name}/{id}` when the resource has a `Detailer` or `FetchRow`); `Row.Href` overrides, for another resource's page | [Links and history](#links-and-history) |
| A link from a cell to another resource | `Resource.Relations` (BelongsTo; batch `ResolveLabels` / `ResolveTargets`), or `resource.CrossLinkCell`, `CrossLinkCellInt`, `FilterLinkCell` (these take `resource.BasePathFrom(ctx)`) | [Links and history](#links-and-history) |
| A record page | `Resource.Detailer` / `FetchRow` → `DetailSection` (`DetailItem`, `DetailTable`, `Content`, `RawHTML`) | Detail views |
| Create / edit / delete form | `Resource.Writer` + `FormSpec`; field kinds `FieldText`, `FieldTextarea`, `FieldNumber`, `FieldDate`, `FieldDateTime`, `FieldSelect`, `FieldCheckbox`, `FieldJSON`, `FieldLookup` (one record out of many, by typing); per-locale fields via `Field.Translatable`; inline error via `resource.NewSaveError` | `resource/form.go`, `resource/save_error.go` |
| Soft delete and undo | `Writer.Delete` + `Writer.Restore` (+ `Resource.TrashLister`): the Trash page and the undo toast appear on their own | `resource/trash.go` |
| A page that is not a list (dashboard, wizard, preview) | `Panel.MountPage` + `Panel.RenderPage` | [What NOT to do](#what-not-to-do) |
| Dashboard or report layout | `components.Stack`, `PageHeader`, `Toolbar`, `EmptyState` | [Page layout](#page-layout) |
| A POST target (a button that changes state) | `Panel.MountAction` (checks auth, role, CSRF, parses the form); the button is `components.PostAction` | [Interaction](#interaction) |
| A coloured status chip | `.badge` + `components.Tone` (closed set) | Badges |
| A bounded panel with actions or a footer | `components.Card` | Cards |
| Native choices, a boolean or multiline text | `components.Select`, `components.Checkbox`, `components.Textarea` | Form controls |
| A rich status or urgent message | `components.Alert` | Alerts |
| Related pages with an active link | `components.TabsNav` | Page tabs |
| A page-level message (estimate, blocked, caveat) | `components.NoticeView` | Notices |
| Metric tiles; a slim metric strip | `components.Grid` + `StatCardView`; `components.KPIStrip` (cell `KPI`); both take `Href` to open the list behind the number; `components.Sparkline` for a bare trend line | Stat cards |
| An action queue (leads, renewals, unpaid invoices) | `components.QueueList` / `QueueRowView` (`QueueRow`, `RowAction`) | Work-queue components |
| A shared inbox: conversations, the open one, the customer | `components.SplitView` with `InboxList`, `ThreadView`, `ComposerView` and the pane parts | [Inbox pages](#inbox-pages--componentssplitview) |
| A choice or a short form that opens from one control | `components.Sheet` with `ActionList` or `QuickPicks` | same |
| A lifecycle ("new → won", one step to advance) | `components.StepperView` (`Stepper`, `Step`, optional `Terminal`) | same |
| Labelled bars (funnel, share by stage) | `components.FunnelView` (`Funnel`, `FunnelBar`) | same |
| A share of a total as a donut; rows scaled to a GIVEN total; counts over time | `components.RingView` (`Ring`), `BarListView` (`BarList`, `BarRow`), `ColumnsView` (`Columns`, `Column`) | [Charts](#charts--componentsring--barlist--columns) |
| Notes, status changes and events on a record, newest first | `components.Timeline` (`TimelineItem`: note, status change, event) | same |
| Positions × months with bookings and free gaps | `components.OccupancyBoard` | Occupancy board |
| The state of places 1..N inside one list row | `components.UnitStrip` / `UnitLegend`, `resource.UnitStripCell` | Unit strip |
| Label/value metadata | `.dl-compact` | Definition list |
| A titled white panel grouping a page section; a short read-only list inside it | `components.Group`; `components.ListRows` / `ListRowView` (`ListRow`) | Group and list rows |
| A settings area (profile, security, appearance, your own pages) | `Panel.MountSettings`, `MountSettingsAction`; primitives `components.SettingsSection`, `SettingsRow`, `Switch`, `SettingsLayout`; `shell.ThemeRows` | Settings area |
| A bell with unread count and a list of things waiting for the operator | `Config.Notifications` with a `resource.NotificationSource` (the bell, the dropdown and `{base}/notifications/` appear on their own) | [Notifications bell](#notifications-bell) |
| Two-factor sign-in for operators | `auth.BcryptTOTPAuth` + `resource.MountTOTPEnrollment` | `auth/doc.go` |
| A public registration, invite or magic-link form | `shell.StandalonePage` with templ children | [Public pages](#public-pages) |
| The product's mark and name in the sidebar header and on the login page | `resource.Config.Brand` (`shell.Brand{Mark, Name}`): mark at 26 px, name at 18 px / 600; unset = the plain title, byte-identical | `shell/brand.go`, `shell/layout.templ` |
| A sidebar entry, group, live count, role-hidden link | `Resource.Icon` / `Group` / `Badge` / `Visible` / `RequiredRole`; `Panel.AddNav` with `shell.NavItem` for a `MountPage` page; wrap a count in `shell.CachedBadge` | `shell/layout.templ`, `shell/badge.go` |
| Main pages at the bottom edge of a phone | `shell.NavItem.Bar` = `&shell.NavBar{Label, Icon, Menu}`, up to five entries | [Sidebar and chrome](#sidebar-and-chrome) |
| A shorter menu for one role | `Panel.SetNavView`; build the page for the rest from `Panel.SessionNav(ctx)` | `resource/nav_view.go` |
| Rows scoped to a company / city / workspace | `Resource.Scope` (a `tenant.Scope` naming the column) + the panel's `tenant.Resolver`; the value reaches the `Lister` as `ListQuery.Tenant`. Set `Config.TenantAuthorizer` too: the default allows only the built-in global tenant (slug `spb`) and denies every other | `tenant/doc.go`, `resource.Config` |
| Another language for the chrome and forms | `Config.Strings` (`resource.RussianStrings()`, `DefaultStrings()`), `Config.Locales` | `i18n/`, `locale/` |
| The same resources as MCP tools | `mcp.Run` (`{name}_list`, `{name}_get`) | `mcp/mcp.go` |

A runnable page that renders the work-queue components, the settings primitives,
the occupancy board and the unit strip: `example/` (`/admin/showcase/`,
`/admin/today/`).

### Page layout

Use `Stack(StackOpts{})` for a vertical group. Its `Gap` uses the density tokens in
`tokens.css`. The default is `--gp-space-group` (16px), `SizeSm` uses
`--gp-space-control` (8px) and `SizeLg` uses `--gp-space-section` (24px,
16px on phones). Set `Narrow: true` to limit forms or prose to 65ch.

`PageHeader(PageHeaderOpts{Title: title, Subtitle: subtitle})` takes actions as
children. A direct child of Stack leaves spacing to its parent. Use
`Toolbar(ToolbarOpts{})` for a wrapping group of links or controls with native
tab order. Give each group a distinct aria-label when a page has several.
`EmptyState(EmptyStateOpts{Title: title, Description: hint})` takes a next step
as children. Resource lists already handle empty results.

All four accept `Attrs` for IDs, htmx and accessibility attributes. They own
class and style. Toolbar also owns role, and Stack owns data-gap and data-narrow.
See `example/showcase.templ` for a complete page.

### Table columns — `resource.ColumnKind` (ADR-009)

A list column is sized by what it is for, not by the text in it: the **primary**
column (first by default) takes the free width, never narrower than
`--col-primary-min`, two lines then an ellipsis with the full text in the tooltip;
**compact** columns (dates, ids, status) hug their content on one line;
**numeric** (`Align:"right"`) is compact, right-aligned with tabular figures;
**actions** hugs and right-aligns. Override with `Resource.ColumnKinds` keyed by
`Column.Key`. `Cell.Sub` is a muted second line under a cell (label + operator),
`Cell.Title` the tooltip, `resource.TimeCell(t)` a compact date ("Dec 13, 02:24")
with the ISO instant as its tooltip. Do not put `white-space:nowrap` or widths in
consumer cells: declare the kind. Inside Settings a page whose body holds a table
uses the full content width; forms and prose stay at 48rem.

### Embedded tables

Use `resource.TableView` for data inside another page. A standalone list with
sorting, filtering or writes still belongs in a `Resource`. Both use the same
column kinds, scroll region, mobile cards and cell renderer.

```go
resource.TableView(resource.TableSpec{
    Caption: "Recent invoices",
    Columns: []admintable.Column{
        {Key: "ref", Label: "Invoice"},
        {Key: "total", Label: "Total", Align: "right"},
    },
    Rows: []resource.Row{{Cells: []resource.Cell{
        resource.LinkCell(reference, invoiceURL),
        {Value: formattedTotal},
    }}},
})
```

Use `Label` when the surrounding page already has a visible heading. The
scroll region takes its name from `Label`, then `Caption`, then the first
column label. Optional `Empty` and `Pager` components replace the translated
empty message and supply navigation below the scroll area, respectively.
Embedded tables have no automatic routes. Set `Row.Href` for a row link.

A table whose rows are compared by their figures sets `PhoneFigures`. On a
phone each row is then a card: the first cell, the right-aligned cells side by
side with their column labels above, and the other cells below. Rows are divided
by a hairline and draw no card of their own. The header row is visually hidden
there. Resource lists ignore the field.
`PhoneLabels` renames a column on the phone (by key; "" shows no label), and
`gp-phone-only` marks words a cell needs there but not under a desktop heading.
`QueueRow.Alert` is a second line in the danger colour.

Cells render the first applicable choice in this order.

1. A non-nil `Cell.Content` renders in the request context. Use
   `ComponentCell(c)` in place of rendering a component into a buffer.
   `LinkCell(text, href)` escapes text and uses templ URL sanitization.
   `CodeCell(text)` escapes inline code. Components can carry `Title` and `Sub`.
2. `HTML: true` renders trusted `Value` verbatim, including in column one.
   Audit existing first-column HTML before upgrading. A detail link used to
   cause that value to be escaped. Keep untrusted text in plain cells.
3. Plain `Value` is escaped. Only this form gets the automatic first-column
   detail link. To link a rich cell, include the link in its component.

### Tables — `.crm-table`

The one table style. One `--bg-raised` surface (radius 10) over a `--bg-deep`
head, `micro` headers in `--text-secondary`, `1px` `--border-subtle` row
separators, `--bg-elevated` row hover and the row name turning `--accent-text`,
numeric columns tabular, last row borderless. Sticky headers are not implemented: the
`.crm-table-scroll` wrapper is itself a scroll container.

**`tfoot` is not styled.** A totals row written as `<tfoot><th>` inherits nothing
— `.crm-table thead th` is scoped to `thead`. Put totals in a `tbody` row with
its own class, or add the `tfoot` rules here first.

**`.crm-table--static`** is the modifier for a detail-page table whose rows do
not navigate. The base `.crm-table` sets `cursor:pointer` and an accent-tinted
row hover because list rows link somewhere; a static table drops both (cursor
default, hover transparent) so a non-interactive row does not pretend to be a
link. Rendered by `DetailSection.Table` on the detail page.

**A table inside a card does not draw a card.** `.crm-table` paints
`--bg-raised`, a `1px --border` and `--radius-lg`; so does `.pm7-card` (and
`.detail-section` did before the canon dropped its card). Nested, they put two outlines a few pixels apart on an identical
background — the inner one reads as an artefact rather than a boundary, and
only the containers holding a table get it, so they look heavier than their
neighbours for no reason a reader could name. Inside either container the table
therefore drops its background, border and radius, its outer cells lose their
side padding so the columns line up with the container's own text, and the
`thead` loses its `--bg-deep` strip (which reads as a floating bar once there
is no frame to clip it — the header cells already carry the same
mono/uppercase/muted treatment as a section label, so an underline is the whole
separation needed).

The condition is **structural**, not a modifier: it hangs off the nesting, not
off `.crm-table--static`. That modifier answers a different question ("do these
rows navigate"), and a consumer dropping a plain `.crm-table` into a
`.pm7-card` — a dashboard summary, a cabinet overview, a billing preview — has
done nothing wrong and must not inherit a doubled frame for it. CSS cannot say
"any ancestor that draws a border", so the card containers are named
explicitly; **a new card container has to be added to that selector list.**

### Filter chips — `.filter-chip` / `.filter-chip.active`

Quiet pill, `9999px` radius, 1px `--border`, transparent background,
`--text-secondary`, 12px. `.active` is `--accent-soft` + `--accent-text` + an
`--accent` border (solid-accent chips shout; retired). This is the selector affordance: period
pickers, status filters, mode switches. Do not hand-roll a pill.

Resource lists build their filter bar from two declarations.

- **`Filter.Filters` with an `Allowed` set** — one chip per allowed value.
- **`Resource.Views`** — one chip per named mode, delivered to the `Lister` as
  `ListQuery.View`. Use it for a mode a `WHERE` clause cannot express; the
  motivating case is an aggregate whose `GROUP BY` grain the operator picks.

One GET form holds the search fields and chip groups. The selected chip
has a checked input and an active label. `AnyOf` filters and computed groups
with `MultiSelect: true` use checkboxes. Other chip groups use radios.
Only keys outside those groups travel as hidden fields, including sort and
page size. Submitting resets the page. Every change submits; the submit button shows only
without script, or when the bar has no `Target`. On a phone the search comes first
and each chip group is one line that scrolls, opened at the chosen chip.

Plain `.filter-chip` links straight in a `.filter-bar`, without a `.filter-group`, are the
tabs of a record or a choice of period. They wrap in rows on every width.

The form, sort links and pager share the swap target as their htmx sync
scope. A later request replaces an in-flight request. Sort and page clicks
read live filter inputs before the swap. The bar belongs inside the region.

### Computed rows

In a Resource Lister, apply `q.Filters`, `q.View` and `q.Sort` to scoped rows,
then call `page, total := resource.PageSlice(rows, q)`. The total counts all
matching rows before slicing. An offset past the end returns an empty page.

For a custom region on a mounted page, pass the local request path and query
to both controls. The application validates filters and orders its data.
`Pager.ListQuery()` fills only Limit and Offset using Resource paging bounds.

```go
pager := resource.Pager{BaseURL: r.URL.RequestURI()}
page, total := resource.PageSlice(matches, pager.ListQuery())
pager.Total = total
bar := resource.FilterBarOptions{
    BaseURL: pager.BaseURL,
    Groups: []resource.FilterGroup{
        {Key: "q", Label: "Name"},
        {Key: "status", Label: "Status", Options: []resource.View{
            {Key: "open", Label: "Open"}, {Key: "done", Label: "Done"},
        }},
    },
}
```

Render `@resource.FilterBar(bar)` above the content for `page` and
`@resource.PagerView(pager)` below. Groups without options render search
inputs. Positive `Page` and `PageSize` override URL values. Navigation drops
`append` and `restorable`. A stale page links back to the last available
page whenever rows remain. Both controls require a root-relative local URL.

Leave `Target` empty for ordinary navigation. For htmx set the same selector
on both controls and return the entire matching region, including its wrapper
and both controls, on a fragment request. Plain GETs still return the full page.

### Badges — `.badge` + `.badge-blue` / `-green` / `-red` / `-gray` / `-orange` / `-purple` / `-yellow`

Mono 12px, radius 6, padding `2px 8px`, a canon status pair (solid dim
background, bright text of the same hue). The legacy colour classes map onto
roles — blue→info, green→positive, red→negative, yellow→warning,
orange and purple→special, gray→neutral — and the role names
(`.badge-positive|-warning|-negative|-info|-special|-neutral`) are aliases.
`.tone-*` has the same aliases. For closed enums only — a badge
built from an open string is how markup gets injected. Build the markup from a
`switch` over known values, never by interpolating the value.

### Notices — `components.NoticeView` / `.notice` + `.notice-info|-warn|-danger|-muted`

The page-level message block: a warning that a total is incomplete, a caveat
that a figure is an estimate, a banner saying an action is blocked.
`components.Notice{Level, Title, Text, LinkHref, LinkText}`.

- Renders **nothing** when `Text` is empty, so a caller computing a conditional
  message needs no guard of its own and can never leave an empty coloured box.
- `NoticeDanger` and `NoticeWarn` carry `role="alert"`; `NoticeInfo` and
  `NoticeMuted` carry `role="note"`, so a footnote does not interrupt a screen
  reader.
- `LinkHref` is sanitised by templ. Do not wrap a computed URL in
  `templ.SafeURL` — that asserts a safety the component cannot check.

**No side stripe.** The block this replaced was hand-written in three consumers
as a `pm7-card` with `border-left:3px solid var(--red)`. A coloured left border
carries nothing to a screen reader and reads as an accident at narrow widths; a
full 1px border (the status pair mixed 40/60) over the solid status background
states the same severity with the whole element. No `rgba`.

### Group and list rows — `components.Group` / `components.ListRow`

`Group(title, subtitle)` is the one container: a `--bg-raised` rounded panel
(radius 14, **no border**), padding 24px (18px at ≤640px), the title a
sentence-case heading and one muted subtitle line. Never nested.
`ActionGroup(title, subtitle, action)` is the same panel with one link at the
right of the title, for what is done with the section as a whole.

`ListRow{Title, Href, Secondary, Value, Action}` is one row of the plain
grouped list inside it: title (medium weight, becomes a link when `Href` is
set), an optional muted second line, and one trailing thing — a right-aligned
tabular `Value`, or a `RowAction` control. When both are set the action wins:
a row states a figure or offers a control, never both. A row with an `Href` ends in a muted chevron that is itself a link target (also next to an action control). Dividers are hairlines
inset to the text column, the last row borderless. Titles wrap at word
boundaries (`overflow-wrap:break-word`) — never an ellipsis, never per-letter;
at ≤640px the trailing value stacks under the title. This is what a short
read-only list uses instead of an outlined `.crm-table` (the table stays for
matrix data); an interactive queue with badges and several actions is still
`QueueList`.

### Cards — `components.Card`

Use a single `.card` for a bounded block on a non-list page. Prefer spacing and
rules when the content already reads as a group. Avoid nested cards. Pass
`Title`, `Subtitle` and a templ `Action` for the optional header, put the body
in children and supply a templ `Footer` for closing actions. `SizeSm` tightens
the spacing. Legacy pages can keep `.pm7-card`.

### Form controls

Wrap `Select` and `Textarea` in `Field` with the same ID. Pass help and error
references through `Attrs` using `FieldDescribedBy` and `FieldInvalid`, as for
`Input`. `SelectOpts.Options` come first, followed by `Groups` in caller order.
Use an empty-value option for a prompt. Set `Selected` and `Disabled` on each
option, or disable a whole group. `TextareaOpts.Value` is escaped body text.
`CheckboxOpts.Label` wraps the input. Leave it empty when using a Field label.

All three controls reserve Input's class, id, name, type and value keys.
Checkbox also owns checked. Use `Attrs` for htmx, ARIA and extra native flags.

A value to hand over, such as a one-time link, stands in a readonly `Input` with a
`CopyButton`. It says beside itself that the value is copied, or that it is only
selected where the browser does not let a page copy.

### One record out of many: `components.Lookup`

A `Select` is for choices that fit on a screen. When a form picks one record out of
hundreds, use `Lookup` inside a `Field` with the same ID.

- **It posts one id** under `Name`. The text has a name of its own, `LookupText(Name)`,
  so what was only typed is never taken for a choice: the field refuses it, and the
  server must too. Read both with `LookupPosted`; text wins over an id. Look the id up,
  as it comes from the browser.
- **The search is yours.** `URL` gets the text by GET and answers with `LookupList`: ten
  records at most and a `Note` that says how many more there are. `Detail` is the second
  line that tells similar titles apart. `Found` can hold recent records to choose from
  before anything is typed.
- **A refused form** is drawn with `Chosen`, or with `Typed` and with `Found` holding what
  matches it.
- **The list stands in the form, not over it.** It pushes the fields below down, so a
  sheet scrolls instead of cutting it, and nothing lies under a phone's keyboard.
- **Keys:** the arrows move, Enter takes, Escape closes the list and only then a sheet.
  The focus stays in the field; how many were found is said to a screen reader.
- **Without a script** the text is posted with the form, and the refused form shows what
  matches as radio buttons.
- All words are options; set them in the page's language.

In a resource form it is a field kind: `FieldLookup` with `Search`, which answers the
text, and `Record`, which finds one id. The panel mounts the search under the resource's
role, checks the posted id with `Record`, draws the refused form and brings the words.

### Alerts

`Alert` takes an optional title and rich children. The default is a polite
status. Reserve `VariantDestructive` for urgent feedback announced as an alert.
Keep `NoticeView` for a severity-coded page message with an optional link.

### Page tabs

Use `TabsNav` for links between pages. Supply a landmark label and mark the
active `Tab` with `Current` for `aria-current="page"`. Links wrap at narrow
widths and retain native navigation, keyboard and history behaviour.

### Stat cards — `components.StatCardView` + `components.Grid`

`components.StatCard{Label, Value, Spark []int}` rendered through
`components.Grid(...)`. The `Spark` field draws a sparkline. Do not write a
number-plus-label block by hand; this is it.

**A tile that opens its list: `StatCard.Href` / `KPI.Href`.** Set `Href` to a
same-origin path (`/admin/leases?status=due`) and the whole card is one
`<a class="stat-card stat-card-link">` (a KPI cell: `<a class="kpi-cell
kpi-cell-link">`); the label, value and delta form its accessible name. Do not
wrap a card in your own `<a>` and restyle it downstream. The check is the one
`UnitStrip` uses: a value that is not a single-slash path (`https:`,
`javascript:`, `//host`, `/\host`, control characters) renders the plain card, so
a bad link degrades to a tile, never to an unsafe `href`. A linked card keeps
card styling (no underline, inherited text colour), gets a `--bg-elevated`
hover with an `--accent` border, a 2px `--accent` `:focus-visible` ring, and
fills its grid cell height. With `Href` empty the markup is unchanged.

### Buttons — `.btn` + `-primary` / `-secondary` / `-ghost` / `-danger`

Sizes `-sm` / `-lg`, `-block`; `disabled` / `aria-disabled="true"` restyles and blocks
the pointer; `:focus-visible` draws the `--accent` ring. Disabled is an explicit pair (`--bg-elevated` + `--text-secondary`), never opacity. 36px high on desktop,
44px at ≤767px. One primary per row or region. Danger is for a confirmed
destructive step, not a decoration — a reversible delete is a ghost link.
Use `components.Input` for native inputs, `select.select` for a native dropdown
and `textarea.textarea` for multiline text. Writer forms use `Field.Placeholder`
as the select's empty option or a visible hint beside a checkbox. A required
checkbox must be checked. Basecoat owns its checked colours.

For an optional date and time in a page form, keep the label outside the wrapper.

```html
<label for="due">Remind me</label>
<span class="gp-local-time">
  <input id="due" class="input" name="due" type="datetime-local" data-gp-empty="No reminder">
</span>
```

Only fields with this wrapper and a localized `data-gp-empty` opt in.
Generated Writer and showcase forms keep the native display. The closest
`lang` sets the date and time format. The displayed hour stays the same in
every time zone. The native control handles editing, submission, partial
input, seconds, forced colors and pages without JavaScript.

The wrapper keeps a full-width picker in a page form. Compact side rows
keep their existing controls. The text on a disabled or read-only field
uses the muted color directly, so the picker and its text stay legible
together. For a custom or legacy control, set `--gp-local-time-inset` on
the wrapper to the combined start border and padding. Use `0` for a flush,
borderless field.

After assigning `input.value` in a script, refresh the display with
`input.dispatchEvent(new Event('input', {bubbles: true}))`.

Text controls and selects (including legacy `.pm7-input` controls) take their
fill from `--pm7-input` (`--bg-elevated` in dark, white in light) and text from
`--text-primary`, radius 6, focus ring offset 2px.

In a form (a generated one, `components.Field`, the password page) a field is as wide
as its column and as high as the skin's buttons (`--field-height`), 44px with 16px text
at ≤767px or under a finger. A textarea keeps its `rows`. In a filter, a table or a
composer a control keeps the size that place gives it.

### Public pages

`shell.StandalonePage` renders a complete document with the login page's
stylesheets, typography, brand row and centered card. Put the form or confirmation
inside the card as templ children.

```templ
@shell.StandalonePage(shell.StandaloneOptions{
	Title: "Accept invitation",
	StaticBase: "/public/static",
	Brand: brand,
	Skin: shell.SkinIris,
}) {
	@inviteForm()
}
```

`Title` sets the document title and, when present, the card heading. The brand
row appears when `Brand.Mark` is set. Mount `shell.StaticHandler()` under
`StaticBase` (default `/admin/static`) with the prefix stripped. The skin defaults
to graphite. Set `Theme` to `shell.ThemeLight` or `shell.ThemeDark` to override the
skin default. The document language comes from the i18n context.

The page loads no scripts. The application owns routing, form submission,
CSRF protection and decisions about who may register or accept an invitation.

### Sidebar and chrome

`shell.Layout` draws the page: a collapsible sidebar (full or icon rail, cookie
`sb-c`), nav groups that fold (`sb-g`), the profile block, the theme toggle and a
content slot; the login page is `shell.LoginPage`, the second factor
`shell.MFAPage`. Nothing here is built by a consumer, it is configured:

- **Entries.** A `Resource` adds its own (`Icon`, `Group`; `Badge` is a live count
  or label, wrap a database count in `shell.CachedBadge(ttl, fn)`). A `MountPage`
  page adds its entry with `Panel.AddNav(shell.NavItem{ID, Label, Icon, URL,
  Group, Tooltip, Badge, Visible})` and renders with the same `ID` as
  `activeID` so it is highlighted.
- **Role.** `RequiredRole` on a resource, page or action gates the route (403)
  and hides the entry from roles that cannot open it (`RoleAuthenticator`, which
  `BcryptTOTPAuth` implements; `HMACAuth` has no roles, and a role on a panel
  using it panics in `Register`). `Visible` only hides the link; it is never a
  gate.
- **Profile.** With `BcryptTOTPAuth` the block shows the operator's name (resolve
  it with `Config.ProfileName`) and role (worded by `Config.RoleLabel`); `Panel.SetProfile` sets `SettingsURL`
  and `LogoutURL`. With `HMACAuth` it is a bare Sign out link.
- **Phone bar.** `NavItem.Bar` puts an entry in a row of links at the bottom edge
  below 768px: icon, short label, the entry's own `Badge`. The sidebar draws the same icon. Off until an item sets
  it, at most five. It hides while a `SplitView` has an item open and on a page
  whose content carries `data-gp-fullscreen`. `NavBar.Menu` says that the entry's
  page leads to everything the sidebar offers: the drawer and its button then go
  on a phone, so that page must also offer settings and sign-out
  (`shell.BarOnly()` shows them only while the bar replaces the sidebar).
- **Grouped actions.** Use `components.ActionGrid` for sections of `ActionList`
  on a menu page. A nonempty summary folds secondary groups together.
  `ActionSectionView` can include a `SettingsRow` and footer actions, so a
  phone menu can also offer the theme and sign-out in order.
- **A shorter menu.** `Panel.SetNavView` reshapes what one session's sidebar draws.
  It is not a gate: the pages it drops keep their address and their role check.
- **Language and theme.** `Config.Strings` (`resource.RussianStrings()`), cookie
  `sb-t` for light/dark, `Config.Skin` / `Config.Skins` for graphite and iris
  (see [Skins](#skins)).

### Notifications bell

On when `Config.Notifications.Source` is set (`resource.NotificationSource`:
`Unread`, `List`, `MarkRead`, `MarkAllRead`, all scoped by the signed-in identity);
the data lives in the consumer's store. Decision record:
[ADR-007](docs/adr/ADR-007-notifications.md).

- **Where.** A 32 px bell button in the profile row, left of the settings gear
  (same `.sidebar-gear` box, so it follows every skin); in the icon rail it is an
  ordinary rail item linking to the page; a single-user sidebar shows it as a
  row above Settings. A panel without a source emits no markup and no CSS.
- **Pip.** The Basecoat `.badge` (`data-variant="destructive"`) pinned to the bell by `.gp-bell-badge`, mono 11 px,
  coloured `--negative` on `--negative-bg` (Basecoat's soft destructive tint is unreadable in dark with the
  bridge's solid `--destructive`; `TestCanon_BellBadgeAA` pins the pair in every skin and theme). "99+" above
  99, nothing at zero or when the source failed. Its text is `aria-hidden`; a `.gp-sr` sibling carries
  "3 unread" inside the button's name, and the wrapper `#gp-bell-state` is `aria-live="polite"`.
- **Panel.** An APG disclosure, not a menu: the bell button is the invoker (`popovertarget="gp-notif-pop"`) of
  `#gp-notif-pop`, a native `popover="auto"` in the top layer (it escapes the sidebar's `overflow:hidden` and,
  on a phone, its transform). The browser owns open, Escape (focus returns to the bell) and outside click;
  `admin.js` (about 30 lines) fetches the list by htmx on every open (never stale), closes the panel when Tab
  leaves it, and, when a list swap replaces the focused control (Mark read), moves focus to the same row's
  first control (or to the replacement View all when it was focused). No menu roles, no `aria-haspopup`, no Basecoat dropdown-menu: that primitive is for command
  menus (the user menu), and its arrow-key, Tab-closes and click-closes rules fought a list of links and
  buttons. Surface, border, radius and shadow are Basecoat's popover tokens through the token contract in `tokens.css`. Fixed beside
  the sidebar, 24 rem wide, `max-height` capped, `overflow:clip` (`.gp-np-list` is the only scroller); a
  bottom sheet under 768 px. Level = a 16 px icon, a 2 px left stripe in the status role (`--info`,
  `--warning`, `--positive`, `--negative`) and a screen-reader word, never colour alone; no row tint, read or
  unread (the unread row is the bold title).
- **Keyboard.** Enter or Space on the bell opens it and focus stays on the bell. Tab walks Mark all read, then
  each row's primary control and its Mark read, then View all; Shift+Tab back to the bell keeps it open; Tab
  past View all, Escape or an outside click closes it. In the phone sheet (under 768 px), which covers the
  bell, focus moves into the panel on open (Mark all read, else View all) and Shift+Tab back to the bell closes
  it. No arrow keys and no type-ahead. Mark read and Mark
  all read keep the panel open. A row's focused control shows the `:focus-visible` ring. In the phone drawer
  the first Escape closes only the panel and the second closes the drawer. Without JS the initial "View all"
  link and the rail item reach the page.
- **Click.** An unread row with a same-origin URL is a POST (`notifications/open`)
  that marks it read and redirects; a read row is a plain link; a row with no
  safe URL is text with a "Mark read" button. Only same-origin paths are ever
  followed or linked.
- **Page.** `{base}/notifications/`: the same rows, "Mark all read", Prev/Next
  (`?page=`), 20 per page.
- **Refresh.** The pip polls `{base}/notifications/badge/` every 45 s
  (`NotificationsConfig.PollInterval`, floor 15 s) through `hx-trigger`; no
  websocket. Mark actions answer an htmx request with the refreshed dropdown plus
  an out-of-band pip.
- **Safety.** All three mark routes are `MountAction` (auth, CSRF, form cap); the
  identity is the session's `UserID` (`""` for `HMACAuth`), never a form field.

### Definition list — `.dl-compact`

`<dl class="dl-compact"><div><dt>…</dt><dd>…</dd></div>…</dl>`: mono 11px label
over a 14px value, for record metadata.

### Work-queue components — `components.QueueList` / `QueueRowView`, `FunnelView`, `StepperView`, `Timeline`, `KPIStrip`

Pure templ, auto-escaped, importing only templ + stdlib (enforced by
`components/boundary_test.go`). Colour is always a closed `components.Tone`
(`ToneNeutral`, `Blue`, `Green`, `Red`, `Orange`, `Purple`, `Yellow`, `Gray`;
an unknown value renders neutral, never a stray class) and always accompanied by
text. A button look is a closed `components.Variant` (`VariantSecondary`,
`Primary`, `Ghost`, `Danger`). A control that changes state is a
`components.PostAction{URL, Token, Fields, Target, Swap}`: a real
`<form method=post>` with `hx-post` on top (works without JS, answers 303), and
the CSRF token comes from `Panel.CSRFToken(r)` (an empty token renders no
`_csrf` field, so the POST is refused with 403). `/admin/showcase/` in
`example/` renders each of them.

- **`QueueList(rows)` / `QueueRowView(row)`**: an action queue, rows not table.
  `QueueRow{ID, Badge, BadgeTone, Meta, Title, Subtitle, Href, Secondary,
  Actions}`; at most three `RowAction{Label, Variant, Href | Post}` render (more
  is a toolbar, not a queue; one primary per row). Set `ID` so an htmx response
  can re-render one row with `QueueRowView` (a `PostAction` row targets
  `closest .queue-row` by default).
- **`StepperView(Stepper{Label, Steps, Terminal, Hint, Labels})`**: an ordered
  lifecycle. `Step{Label, State, Tone, Post}`, state `StepDone`, `StepCurrent`,
  `StepNext`, `StepUpcoming`; a step with `Post` is a button, otherwise a
  `<span>`. `Terminal` is a detached outcome (lost, cancelled). `Labels` is the
  screen-reader text (set all three for a non-English UI).
- **`FunnelView(Funnel{Bars, Note})`**: labelled bars, `FunnelBar{Label, Count,
  Percent, Tone}`. Length is `Count` relative to the largest bar; the caller owns
  the printed `Percent`.
- **`Timeline(items)`**: `TimelineItem{Kind, Label, Body, From, To, Author,
  Time}` with kind `TimelineNote`, `TimelineStatus` (From to To chips),
  `TimelineEvent`. The caller orders the items, newest first.
- **`KPIStrip(cells)`**: `KPI{Label, Value, Delta, Trend, Note, Spark, Href}` in
  one bordered strip; use it above a queue, `Grid` of `StatCardView` for a
  dashboard. `Trend` is `TrendUp|Down|New|None` (arrow plus text plus colour).
- **`Sparkline(values []int)`**: the bare inline-SVG trend line `StatCard.Spark`
  and `KPI.Spark` draw; oldest to newest, any length.

### Inbox pages — `components.SplitView`

A list, the open item and an aside, each scrolling on its own. The page itself never
scrolls: the split view must be the direct child of `#content`, which then takes the
height of the window.

| Room (width of the split view) | What shows |
|---|---|
| under 44rem | one pane: the list, or with `Open` the item; the aside covers it |
| from 44rem | list and item; the aside covers the item |
| from 62rem | all three |

- **The item is an address, the aside a fragment.** An open item is its own page
  (`Open: true`). The folded aside is `#gp-aside`, or the id of a section in it, so
  `PaneHeadOpts.Fact` can lead to that section. Both work without a script.
- **On a laptop the sidebar starts as its rail** beside a split view, so that three
  panes fit. The operator's own choice wins and nothing is stored.
- **Work in the aside.** Supply `AsideViews` with the page's sheets to keep
  choices and forms in the customer column. Three panes keep the list and
  conversation visible. With room for two the conversation stays next to the
  form, and with room for one the form gets the screen. Back returns focus to
  the opening control. The view change keeps the conversation and its draft
  mounted. Switching forms keeps unsent edits with each form link on this
  page. An accepted submission clears that draft. Reloading the page or
  navigating to a different customer ends the lifetime of these drafts.
  Include every sheet addressed by a split control in `AsideViews`.
  Menu buttons in this mode need JavaScript. Form links still work as
  separate pages without it.
  Add `data-gp-when-idle` to an `OpenInSheet` link in the main pane to hide
  that link while a loaded form is open in the aside.
  Keep this option empty for native popovers and modal forms. Compare
  `/admin/inbox/?c=1&show=aside` with `/admin/inbox/?c=1` in the example.
- **Form rows.** In the aside, use `Field` with `Input`, `Select` or `Textarea`.
  A short value sits beside its label. Put `"data-gp-wide": true` in the
  control's `Attrs` for a long name. A single select then shows the full
  option across lines. Dates use the closest `lang` attribute and spell out
  the month. The native control takes over on focus and submits its original
  value. Link the help and error text with `FieldDescribedBy`.
  Set `data-gp-fields` on a `form.gp-form` in the aside to use this layout in
  an inline sheet, a loaded sheet or the base pane. Use `FormFoot` for its sticky
  footer. For a date directly in a `Field`, set `"data-gp-empty"` in `InputOpts.Attrs` to the
  localized empty text. The readout shows this text when the field is empty
  and formats a date using the closest `lang`. Partial input, forced colors
  and pages without JavaScript use the native display.
- **One filled button per screen: the composer's.** The likely next step is
  `VariantSoft` or `Main: true` (a tint). Everything else is `Quiet` or outlined.
- **Late is a word and a colour.** `Late` adds `--warning` to text that already says
  how long. In a head a long `Sub` is cut first, down to a few letters, then the `State`. A tone in
  `PaneLine` puts a dot before a line that names the state.
- **Thread.** Theirs left on `--bg-elevated`, ours right on `--brand-soft`, a note
  right on `--warning-bg` with its own words, never colour alone. Author and channel
  stand once per run; a change of side, author, channel or day starts a new one. The
  thread is laid out from its bottom, so it opens at the newest line. It is a
  `role="log"`: after a refresh a screen reader hears only the lines that are new.
  Every line also says whose it is in hidden text; `Thread.Labels` translates it.
- **A refresh keeps the reader's place.** One small element asks the server; the answer
  carries the lines, the heads and the rows with `hx-swap-oob`. Give `PaneBody` an id
  and swap its `innerHTML`, so the pane stays scrolled where it was. The focus moves to
  the same link or button in the new content. `shell.NavCount` brings the menu's count
  along. Never replace the composer or an open sheet, and answer 204 when nothing
  changed or something could not be read.
- **Pinned lines.** `PinnedLines` stands between the head and the thread for the rare
  line that matters and is further up than the page shows. One or two, two rows of
  text each, on a phone the label over one row of text; the rest open under a count. The link goes to the
  line's own id, which the thread outlines. Empty, the strip takes no room.
- **Composer.** Each row is a slot (`Strip`, `Steps`, channels, `Start`, `Subject`,
  `Tools`), drawn only when given. `Start` leaves as soon as something is typed. Enter
  sends and Shift+Enter breaks the line where there is a
  mouse; on a touch screen Enter breaks the line; in a `Letter` channel Ctrl or Cmd +
  Enter sends. A disabled channel says why. A form on its way takes no second
  submit. A submit handler of the page that runs after `admin.js` and cancels the
  submit has to remove `data-gp-sending` from the form, or the form stays locked. In a
  pane under 30rem high the composer takes its phone form, and scrolls from its bottom
  when even that does not fit, so the button stays in reach.
- **A channel is never a dead control.** One that cannot be used is `Blocked`: it can
  be chosen, and its reason stands in place of the field with the `Way` out. One that is
  written to in another program has `Away`: the link takes the typed text along, and
  `Submit` records that it is done. `Submit` names the target of any channel that is not
  the usual one. `First` asks for the channel before there is a field, with one button
  per channel and one of them filled. The typed text survives every change of channel.
- **Ready texts are inserted, never sent.** `InsertText` puts the text at the cursor
  and keeps the draft.
- **Phone.** Controls are 44 px high. The row above the field shows the next steps,
  and the channel and tools while the field is in use; Tab reaches both. Chips that do
  not fit take a second row. Three buttons in a `PaneFoot` stand under each other. With
  `ChannelsOpen` a few short channels keep their row there, and the tools beside them
  are words. A `Sheet` with `Stay` remains open after a choice. A sheet closes when Tab
  leaves it.
- **A standalone form.** Outside `AsideViews`, `Form` makes a `Sheet` a modal dialog. The page behind is dimmed
  and inert, and only Close, Escape or the page the answer leads to end it, so a press
  beside it does not lose what was typed. On a wider screen it stands at the right edge.
  `OpenInSheet` loads a page's form into it; the link stays a link without a script,
  with a modifier key and when the page cannot be fetched. A refused form puts the
  focus on its first invalid field; closing gives it back to the opener. A submit that
  gets an error or no answer keeps the form, frees its button and says over it that
  nothing was confirmed (`Unconfirmed`): it may have been saved, so it is
  never sent again by itself. After an ended session it says so (`SignedOut`), with a
  link that opens the login page in a new tab. Keep the sheet outside every part of the
  page that a refresh swaps, or the refresh takes the form away. `FormFoot` keeps the buttons on the screen: the fields
  scroll over it, its line says what is about to be saved, and that alert stands in it.
- **Text on a tint** uses `--text-on-soft`, not `--text-muted`: the muted grey falls
  below 4.5:1 on `--brand-soft`.

### Lists on phones, emphasis, chip labels

A list `<table class="crm-table" data-stack="cards">` becomes stacked cards at
≤767px (each cell prints its `data-label` column header; the header row goes, and
its sort links stand above the cards as one line of chips). A list people open every day
should set `Row.Compact` instead: one or more `InboxRow`s, each a whole-row link
with a title, one short value at the end and one muted line. The compact form has
no Edit, Delete or `RowActions`, so offer them on the page it opens.
`Resource.FilterNote` puts a line between the filters and the rows. `Row.Emphasis` bolds a row (unread). `Resource.FilterLabels`
separates a filter chip's text from the value it submits.

### Detail views — `.detail-page` / `.detail-section` / `.detail-items`

Rendered by the framework from `Resource.Detailer` / `FetchRow`. Canon layout:
no card per section — a 17px sans section title over its content, sections 40px
apart; items are a field grid (`repeat(auto-fit,minmax(180px,1fr))`, gap 16/24)
of `micro` label over a 15px value. See
`docs/adr/ADR-004-detailer-show-view.md`. The title stays visible for every body.
Use `DetailSection{Content: c}` to pass a component directly in place of a
buffer rendered into `RawHTML`. A non-nil component wins, followed by trusted
`RawHTML`, then the `DetailItem` summary and `DetailTable` together.
`DetailTable` uses `TableView` with escaped values and optional cell links.
For richer cells, pass `TableView(spec)` as the section's `Content`.

## Interaction

**htmx, no inline handlers.** The admin CSP (`shell.SecurityHeaders`:
`script-src 'self' 'unsafe-eval'`, no `'unsafe-inline'`) drops inline event
handlers, so `onclick` is dead on arrival. Filters use `hx-get` + `hx-target` +
`hx-push-url` on a `<form>`; a selector is a `<button type="submit" name=…
value=…>`, which keeps the page bookmarkable and working without scripting.

### Navigation, fragments and the Back button

Every page is a full document that works on a plain GET (typed URL, bookmark,
middle-click, no JS). htmx only upgrades the in-page moves of a list.

- **Full page vs fragment.** A list URL (`{base}/{name}?…`) returns the full
  page (`shell.Layout`). The same list, requested by htmx, returns only the
  list region: sort headers, filter form and pagination issue `hx-get` to
  `{base}/{name}/rows`, which swaps `#<name>-region`. A request to `/rows`
  without `HX-Request` answers `303` to the list page with the same query, so a
  copied or reloaded `/rows` URL is never a bare table.
- **The address bar and Back.** The `/rows` response carries an `HX-Push-Url`
  header naming the list page URL, so each sort, filter or page move pushes a
  real, bookmarkable history entry and Back returns to the previous state. When
  htmx misses its history cache on Back it re-requests the page URL with
  `HX-History-Restore-Request: true`; the server treats that as a full-page
  request, so Back never lands on a layout-less fragment. Load more
  (`append=1`) appends rows in place and pushes nothing.
- **Your own page** (`Panel.MountPage`) is always the full page: render it with
  `Panel.RenderPage(w, r, title, activeID, content)`, which adds the sidebar,
  theme and security headers. Navigation to it is an ordinary link; do not
  hand-roll `hx-push-url` or a history shim for it. If a part of such a page
  must swap in place, branch on `render.IsHTMX(r)` and write the part alone
  with `render.Fragment` (it always writes the bare component), keeping the
  full page as the plain-GET answer.
- **A state change** is a `Panel.MountAction` route. A plain form post gets a
  `303` redirect (post/redirect/get); an htmx post can answer with a fragment
  for `hx-target`, or an `HX-Redirect` header (`render.IsHTMX(r)` tells the
  two apart). The button is `components.PostAction`: a real
  `<form method=post>` with `hx-post` on top, so it works without JS.

**CSRF** is `csrf.FormField = "_csrf"` on every mutating POST; the token comes
from `Panel.CSRFToken(r)`. `Writer` saves and deletes, `MountAction` and
`MountSettingsAction` verify it for you; a handler under `MountPage` must check
it itself (`MountPage` never does, whatever its `Method`).

**File uploads** use a POST form with `enctype="multipart/form-data"`, a hidden
`_csrf` field and a named file input. For htmx add `hx-encoding="multipart/form-data"`.
Set `ActionSpec.Upload` when mounting the action, for example:

```go
Upload: &resource.UploadPolicy{
    MaxBytes:       8 << 20,
    MaxMemoryBytes: 1 << 20,
    Fields:         []string{"file"},
},
```

The positive body limit includes fields and boundaries. File data beyond the
memory budget spills to disk (zero sends all nonempty files to disk).
`Fields` must list at least one allowed file input. Text fields remain available.
Oversized uploads return 413, malformed forms or unexpected file fields return
400, and a missing or invalid body token returns 403. In the handler, use
`r.FormFile("file")` or `r.MultipartForm.File` for multiple files. Check required
files, validate contents, save what you need and close open files before returning.
The panel removes temporary files when the action ends.

### Links and history

- **Row → record:** set `Row.ID`. When the resource has a `Detailer` or
  `FetchRow`, a plain first cell becomes a link to `{base}/{name}/{id}` (the
  framework builds the path; the `Lister` never hardcodes `/admin`). Set
  `Row.Href` only when the record page belongs to a different resource. It is
  URL-sanitised, never passed through `templ.SafeURL`.
- **Cell → another resource:** declare `Resource.Relations` (`ForeignKey`, a
  batch `ResolveLabels`, or `ResolveTargets` when the key is not the target's
  ID), or call `resource.CrossLinkCell(basePath, resource, id, label)`,
  `CrossLinkCellInt`, `FilterLinkCell` (opens another list pre-filtered) with
  `resource.BasePathFrom(ctx)`.
- **Tile → list:** `StatCard.Href`, `KPI.Href`, `UnitStrip` tile `Href`: same-origin
  paths only.
- **Detail page:** has a back link to its list; an unknown id is a 404 and
  `ErrDetailNotFound` from the `Detailer` produces the same.

## The reuse rule

**A list of rows is a `resource.Resource`. Always.**

Declaring one gets you, for free and consistently with every other screen:
sortable headers, filter chips, pagination, cross-links between resources
(`Relations`), sidebar entry with an optional live badge, role gating, tenant
scoping, CSRF, the Trash integration, and this stylesheet.

```go
resource.Register(panel, resource.Resource{
    Name: "revenue", Title: "Revenue", Icon: "💰", Group: "Money",
    Sort:   admintable.Spec{Columns: []admintable.Column{...}},
    Filter: admintable.FilterSpec{Filters: []admintable.Filter{...}},
    Lister: func(ctx context.Context, q resource.ListQuery) ([]resource.Row, int, error) { ... },
})
```

`Lister` returns whatever rows you compute. It is **arbitrary SQL** — an
aggregate with a `GROUP BY` is as valid a resource as a plain table. "My rows are
computed, not stored" is not a reason to leave the framework.

### What NOT to do

Writing `<table>`, `<tr>` or a pill `<a>` into a `strings.Builder` in a consumer
repo. If you find yourself doing it, one of these is true:

1. **It IS a list.** Declare a Resource. This is the common case.
2. **The framework is missing a primitive.** Add it here — the fix then lands on
   every panel at once. Do not work around it downstream; a workaround is a
   second design system that nobody maintains. `Resource.Views` exists because
   this rule was broken once and then honoured: a report needed a period
   selector, `FilterSpec` could only emit `WHERE`, and the page was hand-built
   downstream before being brought back in.
3. **It genuinely is not a list** (a dashboard, a preview, a wizard). Then mount
   a page with `Panel.MountPage`, build it from the components above, and use
   only tokens that exist.

Case 2 is the one that gets skipped under time pressure. It is also the only one
that compounds.

## Copy

Sentence case for labels. No restated headings. Say what a number is when it is
not obvious — an estimate must say it is an estimate, on the page, next to the
number.

## Accessibility

Contrast is asserted for every token pair above and for every stylesheet rule
that sets a background and a colour; a new pair needs checking.
Every interactive element must be a real `<button>` or `<a>` — the filter chip is
a `<button>` for exactly this reason. Wide content scrolls inside its own
container: `.main` sets `overflow-x:auto`, the page body must never scroll
sideways.


## Skins

A skin is an opt-in re-valuing of the tokens above plus structural overrides.
**Graphite** (everything documented so far) is the default and the zero value.
**Iris** is the second skin: light-first, drawn in pen.dev for the go-grad
sales manager. Source: `shell/internal/assets/static/css/skins/iris*.css`.
**OxFoundry** (`shell.SkinOxfoundry`) is the third, for the Ox product family:
canvas `#F2F4F7`, borderless white groups at radius 14, Inter only (display sizes
use Inter with -0.015em tracking; Inter Display is not shipped), sentence-case
labels, a soft accent tint for the selected nav item. Off by default like every
skin. Source: `shell/internal/assets/static/css/skins/oxfoundry*.css`.

### Opting in

```go
resource.New(resource.Config{
    Skin:         shell.SkinIris, // "" / unknown = graphite
    DefaultTheme: "",             // optional: shell.ThemeLight|ThemeDark; "" = the skin's default
    // ...
})
```

`Skin` rides `ChromeState` (set by `chromeStateFrom`, and by a small middleware
for the login and MFA routes the authenticators mount) and is emitted as
`data-skin="iris"` on `<html>`. Resolution is total, like `themeClass`: any
unknown value is graphite. Theme resolution: a recognised `sb-t` cookie, else
`DefaultTheme`, else the skin default (graphite dark, iris **light**). The theme
toggle keeps working in both skins.

**Backward compatibility is pixel-for-pixel.** A panel that never sets `Skin`
renders the same pixels as before skins existed (layout, login, MFA; the goldens in
`shell/testdata/` pin the HTML and the stylesheet links), links no skin stylesheet
and requests no fonts. Iris CSS, tokens and `@font-face` are linked only for a
skinned page, every rule under
`:root[data-skin=iris]` / `:root.dark[data-skin=iris]`. `.btn-soft` is the one
shared addition and lives in `css/gp.css` (a static asset), so the HTML stays identical.
A consumer's own `LoginTempl` is its own page and is not skinned.

### Settings area and the theme choice

The settings *area* (the GitHub / Linear / Stripe shape) is **on by default**: every
panel mounts it at the first `Handler()` call, with no call from the consumer.
`{base}/settings` redirects (302) to the first page the operator may see, each
page is `{base}/settings/<id>/`, and a left sub-navigation lists them in two
groups (a horizontally scrolling row at ≤767px). A **gear** button in the sidebar's
profile row, right of the operator's name, opens it (see [The gear](#the-gear)).

- **Account rows come with the authenticator.** `*auth.BcryptTOTPAuth` exposes its
  store (`AccountStore()`), so profile e-mail, change password and sign out
  elsewhere work with no wiring; `HMACAuth` has no per-operator identity and gets
  Appearance only. A store that cannot back a row (no `auth.EpochStore`, no
  `CSRFKey` of 32 bytes) simply does not get it, and the default logs why.
- **Opt out:** `p.MountSettings(resource.SettingsConfig{Disabled: true})`. No route,
  no link.
- **Extend, never double-mount.** `MountSettings` may be called any number of
  times before `Handler()`: pages are appended, a `Store` fills in an area that had
  none, a duplicate page ID panics. `Panel.AddSettingsPage(page)` registers one
  page and mounts the default area first when nothing has. An explicit
  `MountSettings(SettingsConfig{})` with no `Store` means no account rows even
  though the authenticator could supply one. The default yields (logs, never
  panics) to a Resource or `MountPage` already named `settings`.
- The sidebar's gear (and the single-user sidebar's Settings item) point at the area
  (`ProfileConfig.SettingsURL` when the consumer left it empty).

| Group | Page | Shown when |
|---|---|---|
| «Личные» | `profile`: «Вы вошли как …», name, e-mail, role (read-only), Выйти | a per-operator session (BcryptTOTPAuth) |
| | `security`: change password; two-factor status + Включить / Отключить / Новые коды; «Выйти на всех устройствах, кроме этого» | password needs `Store`; 2FA needs `MountTOTPEnrollment`; sessions needs a store implementing `auth.SessionRevoker` |
| | `appearance`: «Тема» (skin cards with swatches) and «Режим» (Светлая / Тёмная) | always; «Тема» only when more than one skin is allowed |
| «Рабочее пространство» | pages the consumer registers (`SettingsPage`), in registration order | the page's `RequiredRole` |

```go
p.MountSettings(resource.SettingsConfig{
    Store: accountStore, // profile e-mail, password change, sessions (the BcryptTOTPAuth store)
    Pages: []resource.SettingsPage{{
        ID: "collection", Title: "Сбор данных", RequiredRole: auth.RoleOwner,
        BodyFunc: func(r *http.Request) templ.Component { return collectionBody(p.CSRFToken(r)) },
    }},
})
```

A consumer page's POSTs are mounted with `Panel.MountSettingsAction(pageID, ActionSpec{Path: "toggle", ...})`:
the route is `{base}/settings/<pageID>/toggle`, and it **inherits the page's `RequiredRole`** (an
action naming a different role panics), plus the guard and CSRF, so a page's writes are never weaker
than its reads. Role gating happens twice for reads: the route is `guard`ed (403 for a wrong role)
and the nav only lists pages the role may open.

**Primitives** (package `components`, styled in `css/gp.css` for both skins, replacing
hand-rolled `set-section` / `set-row` / `sw` (go-nerv's own `nerv.css` defines those names, so go-panel's classes are namespaced `gp-set-*`, `gp-sw*`, `gp-seg-*`; a consumer migrates by swapping its markup for the components, not by overriding CSS)): `SettingsSection{Title, Subtitle, Rows, Body}`
with `SettingsSectionView`, `SettingsRow{Label, Hint, Control}` (a zero row is skipped, a
section with nothing to show renders nothing), `Switch{Action, Token, Fields, On, Label, ...}`
with `SwitchView` (a `role="switch"` button in a CSRF form, optional htmx swap),
`SettingsLayout` / `SettingsLayoutView` (the frame). `shell.ThemeRows(ctx)` returns the two
appearance rows for a consumer that wants them on its own page.

**Password change and sign-out-elsewhere** need a store implementing `auth.EpochStore`
(`PgxAccountStore` does); a store that does not gets neither row (fail closed, no racy fallback).
Both POSTs: CSRF, then a per-account throttle (`SettingsConfig.RateLimiter` / `PasswordRate`,
default in-process 5 per 15 min, fail-closed on a limiter error; with a limiter that implements
`auth.BlockedChecker`, which the default does, only FAILED current-password checks count), then the
current password verified with bcrypt (constant-time; the stored row's ID must equal the session's;
a store outage is an error, not "wrong password"). The password change then applies the minimum
policy (`auth.MinPasswordLength` 10 characters, `auth.MaxPasswordBytes` 72). No password or hash
is logged, echoed or put in an error.

The write is a **conditional, atomic epoch stamp**: `UPDATE … SET password_changed_at = now() [, password_hash = …]
WHERE id = $1 AND (password_changed_at IS NULL OR password_changed_at <= <the calling session's iat>) RETURNING password_changed_at`.
The caller's iat comes from the validated session (`auth.Session.IssuedAtMs`). Zero rows means the
session was revoked after `Require` admitted it, or another change won: nothing is written, nothing
is minted, the operator is sent to login. That closes two races a read-then-write cannot: a stolen
session held in flight cannot restamp the epoch and mint itself a fresh session above the victim's
password change, and two concurrent password changes cannot both succeed.

`password_changed_at` revokes every session issued before it, the caller's included, so the handler
replaces the caller's session with `BcryptTOTPAuth.RefreshSession(w, r, epoch)`: identity from the
request's own signed cookie (no userID parameter), issue time `epoch + 1ms` from the RETURNING value,
never a later re-read. If the replacement cannot be minted the page says «Пароль изменён, войдите
заново» rather than showing success. A per-device session list needs server-side session storage:
phase 2.

**Skins** come from one registry, `shell/skins.go`: name, label per language, default
theme, swatch colours (held to the real tokens by `TestSkinRegistry_SwatchesMatchTheRealTokens`)
and the `<head>` CSS. `resolveSkin`, the cookie whitelist, the options and the layout's CSS
derive from it; a new skin is one entry plus its CSS. `Config.Skins` lists the skins operators
may choose (the default `Config.Skin` is always offered, first; an unknown name panics in `New`).
The choice is cookie **`sb-k`** (not `sb-s`: that is the submenu cookie), one year, written by
`admin.js` on change followed by a reload (a skin's CSS exists only in a page rendered in that
skin). It is read in one place, `Panel.skinFor`, and must EQUAL an offered skin's name; anything
else, including a registered but not offered name, falls back to the panel default. The value
never reaches markup (the rendered `data-skin` comes from the registry). Every page resolves it
through `chromeStateFrom` (`RenderPage`, list, detail, forms, validation re-render, Trash); login
and MFA get it from `withSkin`, which is on for a panel that is skinned **or** offers a choice;
`RenderError` follows it when the caller passes the request's context. The light/dark toggle is
independent (`sb-t`); the Режим radios and the sidebar toggle share `setTheme`, so they stay in step.

### Consumer pages in the frame, and the gear

A consumer page the framework body cannot express still sits inside the frame:

| Need | Hook |
|---|---|
| A page whose body you render | `SettingsPage{ID, Title, BodyFunc}` (above) |
| A page served at its OWN route (own handler, own status codes, own gate) | `SettingsPage{ID, Title, URL: "/admin/queue/", RequiredRole}`: a sub-nav entry only, no `/settings/<id>/` route; `RequiredRole` hides the link, the route keeps its own gate |
| A count on that entry | `SettingsPage.Badge func(ctx) string` (contract of `NavItem.Badge`; wrap a count in `shell.CachedBadge`) |
| Render any body inside the frame (a POST result, a form that re-renders with errors) | `Panel.RenderSettings(w, r, activeID, status, title, subtitle, body)`; `title == ""` leaves the heading to the body |
| A Resource (a list of rows) inside the frame | `Resource.SettingsPage = "<id>"` of a `URL` entry equal to its list path: list, detail and forms render in the frame with that entry active, and the Resource adds no sidebar item. `Register` order does not matter; at the first `Handler()` it panics unless the entry is URL-backed, its URL is the Resource's list path and its `RequiredRole` equals the Resource's |
| Header actions on that list | `Resource.Header` (the list header slot), not a second mechanism |

#### The gear

`shell.ProfileConfig` carries it: with `SettingsURL` set (the area does it) the
profile row ends in a 32 x 32 button with a 16 px SVG gear (stroke 1.75,
`currentColor`, never a glyph), hover `--accent-glow`, focus ring as every sidebar
control. It is `.active` (`--accent-soft` ground, `--accent-text`; no `aria-current`, the
sub-navigation entry carries it) on any page of the area, on a `URL` entry's page and on
anything rendered through `RenderSettings`. `ProfileConfig.SettingsBadge func(ctx)
string` draws a `--warning` count pip on its top-right corner and names it:
`aria-label`/`title` become `Strings.SettingsWaiting` ("Settings, 2 waiting").
Collapsed (icon-rail) mode hides the profile row, so the same entry is also drawn
as an ordinary rail item (`.sidebar-rail-only`, tooltip and badge kept). The
single-user sidebar shows that rail item always. `ProfileConfig.LegacySettingsRow`
brings back the pre-gear separate row. Goldens: the `i18n` goldens carry the gear;
`chrome_zero_golden.html` moved by CSS only.

**Roadmap (phase 2, not built):** profile editing with confirmation, a device list, notification
channels, interface language, an audit log, and a shared staff / roles / invitations primitive.

### Iris tokens

Light is `:root[data-skin=iris]` (and the base of dark); dark overlays it.

| Token | Light | Dark | Role |
|---|---|---|---|
| `--bg-deep`, `--bg-base` | `#eef0f6` | `#0f1120` | canvas: page and sidebar ground |
| `--bg-raised` (`--bg-surface`) | `#ffffff` | `#171a2c` | tile (radius 20, no border, `--shadow-tile`) |
| `--bg-elevated` | `#f4f5fa` | `#1e2236` | row hover, disabled |
| `--border` / `--border-subtle` | `#e4e7ef` / `#ebedf4` | `#262a40` / `#20243a` | hairlines, ghost button and chip edge |
| `--border-control` | `#7c8299` | `#6b7190` | input edge (3:1) |
| `--track` | `#c5cadb` | `#3a3f5c` | funnel track |
| `--text-primary` | `#141729` | `#eceef6` | ink |
| `--text-secondary` | `#4b516a` | `#b4b9cf` | ink-2 |
| `--text-muted` (`--text-label`) | `#62687f` | `#9aa0b8` | ink-3: captions, column heads, counts |
| `--text-faint` | `#8a90a8` | `#6a708b` | decorative only |
| `--accent` | `#5046e4` | `#8b84ff` | focus ring, active nav icon, bars |
| `--accent-text` | `#3b32c4` | `#b9b4ff` | links, active chip text |
| `--accent-soft` | `#edecfd` | `#24224a` | active chip, `.btn-soft` |
| `--btn-primary-bg` / `-hover` / `--on-btn-primary` | `#141729` / `#2a2f4a` / `#fff` | `#eceef6` / `#fff` / `#0f1120` | primary = ink fill, one per screen |
| `--night`, `--on-night`, `--on-night-2` | `#151932`, `#fff`, `#b8bdda` | `#2a2e63`, `#fff`, `#b8bdda` | focus tile: `.card-focus` |

Status roles (ink text / soft background / signal dot):

| Role | Light | Dark |
|---|---|---|
| positive (ok) | `#17714a` / `#e5f5ec` / `#2e9e6b` | `#5dd3a0` / `#10301f` / `#4cc38a` |
| warning (wait) | `#8f5a07` / `#fcf2df` / `#c98410` | `#f0b54d` / `#33280e` / `#f0b54d` |
| negative (urgent) | `#c22b38` / `#fdecee` / `#e5484d` | `#ff8c94` / `#3a1a22` / `#ff6b73` |
| info (iris) | `#3b32c4` / `#edecfd` / `#5046e4` | `#b9b4ff` / `#24224a` / `#8b84ff` |
| special (orchid; replaces purple/orange/teal) | `#7b3fa0` / `#f5e9fa` / `#a55cc4` | `#e0a8f0` / `#36203f` / `#c77ddb` |
| neutral | `#4b516a` / `#e9ecf4` / `#7d839c` | `#b4b9cf` / `#262a40` / `#8e94ad` |

Type: Manrope Variable (`--font-display`: titles, big numbers, 700/800) and Inter
Variable (`--font-sans`: UI), self-hosted latin + cyrillic woff2 under
`/admin/static/fonts/` (`shell/internal/assets/static/fonts/`, OFL licences beside
them). Radii: control 10 (`--radius`), tile 20 (`--radius-lg`).

### What changes structurally

- Sidebar sits on the canvas; the active item is a white pill with `--shadow-pop`,
  ink text and an iris icon; counts are muted plain numbers; group captions are
  small muted caps.
- Tiles (`.pm7-card`, `.stat-card`, `.kpi-strip`, `.crm-table`, `.occ-board`, ...)
  lose their border and gain `--shadow-tile`; a table nested in a card still draws no second frame.
- Badges are a 7px dot plus a coloured word (`.badge-*` keep working).
- Buttons: ink-fill primary, hairline ghost (`.btn-secondary`), `.btn-soft`
  (accent-soft fill, accent-text) for row actions, danger stays red. Control height 40, 44 on phones.
- Filter chips: white pill; active is accent-soft with iris text.
- `.pm7-card.card-focus` is the dark focus tile (use once per page; `.card-focus-sub`
  for its secondary line). Graphite renders it as a plain card.

### Contrast

`resource/skin_iris_test.go` derives its pairs from the token set (naming
convention, not a list): text tokens on every ground and `--accent-soft`, each
status role on its `-bg` and the grounds, `--on-*` on their surface, button fills
under their label (all >= 4.5), and `--border-control`, `--accent` and every
`--*-signal` on the tile (>= 3). Every iris rule that sets a background and a
colour is checked too. Iris never leaks a graphite colour: every colour token
graphite defines must be defined by the iris block as well (tested).

Deliberate choices: `.btn-secondary` and `.filter-chip` use the hairline
`--border` (text-labelled controls are exempt from WCAG 1.4.11); inputs use
`--border-control`. `--warning-signal` is `#c98410`, darker than the drawn
`#e39b2d` (2.34:1) so the dot clears 3:1.

### Rollout

go-grad switches first (`Skin: shell.SkinIris`); go-nerv, oxpulse-admin and go-job
follow by flipping the same option; making iris the default is a later, separate,
visible change. Try it: `PANEL_SKIN=iris ADMIN_HMAC_KEY=... go run ./example`
(`/admin/today/` is the Today-style page; `PANEL_THEME=dark` overrides the default).

## Migrating from the navy palette (consumers: go-grad, go-job)

No API changed: a zero-value consumer compiles and behaves identically. Only
visuals change when the go-panel version is bumped.

Checked consumers (at the time of the migration; go-grad has since moved to
v0.23.21 and go-nerv, v0.23.18, also imports go-panel): **go-grad** (v0.23.17) — `var(--text-muted)`, `var(--red)`, `var(--pm7-*)`,
`.badge-*`, `.pm7-card` and `.crm-table` all still resolve; its two
`border-left:3px solid var(--red)` `pm7-card` blocks are go-grad's own and stay
side stripes until go-grad moves them to `components.NoticeView`. **go-job**
(pseudo-version v0.23.13-0.20260928083354-a6ff5313871b) was not verified.
(oxpulse-admin does not import go-panel.)

- **Grounds** go from navy (`#060b18` / `#0c1222` / `#131c31`) to hue-flat graphite
  (`#141414` / `#181818` / `#1f1f1f`); the accent from `#3b82f6` to VS Code blue
  `#0078d4` (fills) with `#4daafc` for links and active text.
- **Badges and notices** are solid status pairs now, so a badge on a mid-tone
  background no longer fails contrast. `badge-purple`, `badge-orange` and
  `tone-purple` still exist but render the orange "special" pair: violet is gone.
  If a page used purple to tell two things apart, give one of them another role.
- **Muted text is brighter.** `--text-muted` and `--text-label` now equal
  `--text-secondary` (`#9a9a9a`); table headers and labels are legible but no longer
  a dim third step. Use `--text-faint` only for decoration.
- **Bigger type, bigger rows.** Body 14→15px, nothing under 11px (labels were 9–10px),
  table rows ~44px, detail sections lose their cards and the field list becomes a grid.
- **Active filter chip** is a soft-blue chip with an accent border, not a solid blue one.
- **Hand-written colours** (`#3b82f6`, `rgba(59,130,246,…)`, `var(--purple)`, hardcoded
  badge backgrounds) in consumer templates will no longer match: replace them with
  the tokens above. A consumer that already pinned a theme cookie keeps its choice;
  light is now a coherent graphite light rather than a slate one.
- The embedded `pm7.css` is generated from the go-nerv canon-retuned build kept in
  `shell/internal/assets/pm7-upstream/pm7.css` (`make vendor-ui`, see ADR-008): pm7
  pages and the login screen follow the same graphite grounds.

### Occupancy board — `components.OccupancyBoard`

Positions (rows) x months (columns), one bar per `Span`, free gaps as links, a
today line, 6/12/18-month zoom. At ≤767px the board is replaced by a
per-position list (spans and gaps as text). `From` is inclusive, `To` exclusive;
the component never reads the clock (`Today` and `Start` are inputs). Tone is
fill + glyph + visible text (conflict is also hatched); overlapping spans are
stacked in lanes and flagged, never hidden. Uses only existing tokens
(`--positive*`, `--warning*`, `--special*`, `--negative*`, `--neutral*`).

### Unit strip — `components.UnitStrip` / `resource.UnitStripCell`

A wrapping row of small numbered tiles (30px, 4px gap) for ONE row of a list:
the state of places 1..N today. `resource.UnitStripCell(components.UnitRow{...})`
returns the markup for `Cell{HTML: true}`; `components.UnitLegend` lists the
tones once (put it in `Resource.Header`, which renders between the page title
and the filter bar). Use it when many rows each need a
glance; use `OccupancyBoard` when ONE row needs its time axis. Tones are the
closed `UnitTone` set: free (outlined `○`), hold (dashed `◌`), sale `●`,
renewal due `↻`, unverified `?`, conflict (hatched `!`). Hold, sale, renewal
and conflict reuse the `OccupancyBoard` glyphs and the status roles
(`--warning*`, `--positive*`, `--special*`, `--negative*`); unverified is
`--info*`; free is `--bg-raised` + `--border-control`. Tone is fill, glyph and
text (screen-reader label on the tile, visible in the legend); `Note` is short
visible text (truncated with an ellipsis past 10ch), `Title` the tooltip and
screen-reader name: it replaces the default "Place N · tone · note", so a custom
Title must include the state. A value outside the set renders as
unverified, never as free. `Href` is followed only when it is a same-origin
path (`/x`, not `//`, `/\`, a scheme or a control character); otherwise the
tile has no link. Linked tiles take the one focus ring. Inside the stacked-card
phone layout the strip simply wraps within the card.

### List furniture — `Resource.Header`, `RowActions`, flash, `BadgeCell`, `DiffCell`
- `Resource.Header func(ctx, *http.Request) templ.Component` renders one block
  between the page title and the filter bar: a legend, a caveat, a summary the
  table cannot hold. Full-page renders only; the htmx rows fragment swaps the
  table region below it.
- `Resource.RowActions` declares per-row POST buttons; a row opts in through
  `Row.Actions`. The framework renders a real `<form method="post">` with a
  session-bound `_csrf` token and, when `Confirm` returns text, a `data-confirm`
  attribute handled by `admin.js`. `Path` is relative to the panel base path and
  is mounted by the consumer with `Panel.MountAction`. Tone is the closed
  `components.Tone` set (red = destructive button).
- Flash: `resource.AddFlash(ctx, components.Notice)` (from a Writer hook) or
  `Panel.Flash(w, r, notice)` (from a handler) shows a notice once, above the page
  content with `role="status"`, on the next full-page render after the redirect.
  It rides a signed, HttpOnly, base-path-scoped cookie (2 minute expiry, at most
  4 notices, text clipped to fit) and needs `Config.CSRFKey`; without one nothing
  is shown. A request that is not a full-page render never consumes it.
  Over a split view a plain notice stands on the panes and fades after six seconds; a
  screen reader still finds it. A warning, or a notice with a link, stays in the page.
- `resource.BadgeCell(tone, text)` and `resource.DiffCell(from, to)` return the
  markup for `Cell{HTML: true}`; both escape their text, and the tone is closed.

### Charts — `components.Ring` / `BarList` / `Columns`

The three data-viz primitives. Pure SVG/CSS, no JS, no chart library
(CSP/ТСПУ-safe). Their classes (`gp-ring*`, `gp-barlist*`, `gp-columns`,
`gp-col-*`) live in `css/gp.css`, linked rather than inlined, so the chrome
golden files do not move when a chart does. Colours are canon tokens only:
`--track` for the track, `--text-faint` for other people's or past data (the
exact number is always printed or in the aria-label, so the grey is never the
only carrier), `--accent` for the caller's own data and the current period —
accent means "you", never a competitor.

- **`Ring{Value, Total, Size, Tone, Center}`** — a share of a total as a
  donut: arc = Value/Total of the circle, flat ends, starting at 12 o'clock.
  `RingToneYou` paints the arc in accent; `RingToneGrey` (competitors,
  assistants) in grey. Stroke interpolates the spec's two canonical sizes
  (22px at 172px, 6px at 40px). `Center` prints the big value over
  "of <total>"; small rings leave it off and carry the numbers beside them.
  Total 0 renders the empty track — no division by zero, no NaN.
- **`BarList{Rows, Total}`** — compares rows against a SHARED scale: width =
  Count/Total of the track, where Total is the real total the caller declares
  (120 answers, 15 visits), **never the largest row**. Scaling to the leader
  is the lie this component exists to kill: it made a 35% bar render full
  downstream while the label read "% of 120". `BarRow{Label, Count, Highlight,
  Note}` — one Highlight row per list (accent, "you"), `Note` a small muted
  suffix ("tied with you"). No dividers between rows.
- **`Columns{Series, Current}`** — counts over time, scaled to the SERIES MAX
  (a time series has no external total; the max is the honest scale). Value
  printed above each bar, label below, all grey except `Current` (the accent
  index; negative = none). One chart per page hero, at most.

Use `Funnel` for a stage funnel where the caller owns the percentages; use
`BarList` when a real total exists and the bars must not lie about it.
