# go-panel

Composable htmx admin-UI kit for Go. Sits on go-kit. GOTTH stack (Go + templ + htmx + pm7).

Pick what you need — each package is independently importable with no required entry point.
Mirrors [@krolik/landing-kit](https://github.com/anatolykoptev/landing-kit) philosophy.

**Before building a page in a consumer, read [CAPABILITIES.md](CAPABILITIES.md)**: what is already on by default, the exact call for each opt-in, what is not built yet (generated from code).

## Why this exists — read before hand-rolling an admin

**This is the fleet's ONE admin framework. Do not build a new admin "на коленке".**

Every service that grew its own hand-rolled admin (go-nerv, oxpulse-admin, go-grad all did)
re-invented the same sidebar + table + auth — and each re-introduced the same defects we
have already fixed here, once, with review:

- **`nav-hide ≠ access control`.** A hand-rolled sidebar hides a link by role and *thinks*
  it gated the page — the route stays reachable by direct URL. go-panel derives nav-hide
  from `RequiredRole` **and** enforces it at every route mount (`RoleAuthenticator`), so the
  two can't drift. (This exact hole was found and closed in the role-gating phase.)
- **FOUC on collapse.** localStorage-driven collapse renders expanded, then JS collapses
  post-load — a visible flash. go-panel persists collapse in a **server-readable cookie**
  and renders the collapsed state SSR. No flash.
- **A11y / keyboard / aria-current** — done once here, skipped in every hand-roll.
- **SQL-injection-safe filtering/sorting** — only author-declared `SQLExpr` constants reach
  SQL; URL bytes are bind args only. A hand-rolled table tends to string-concat.
- **ТСПУ-safe assets** — htmx/pm7 served from embedded FS, never a CDN. A hand-roll that
  pulls a CDN script breaks behind Russian DPI.
- **Per-render-N-queries badges** — live nav counts go through `CachedBadge(ttl, fn)`, not a
  COUNT(\*) on every page render.

Hand-rolling means re-deriving all of the above and re-shipping the bugs. **Register a
`Resource` instead** — you get the sidebar, the table (search/filter/sort/pagination/htmx),
CRUD, and auth for free, all review-gated. If the kit is missing something, **extend the kit**
(additive `NavItem`/`Resource` fields are backward-compatible) so every consumer benefits —
that is how the sidebar grew collapse → groups → nesting → drawer → badges → role-gating →
profile, each as one reusable phase rather than five private copies.

**Consumers:** go-job (live). **Migrating off their hand-rolled admins:** go-nerv,
oxpulse-admin, go-grad.

## Packages

| Package | Responsibility | Status |
|---|---|---|
| [`admintable`](./admintable/) | SQL-injection-safe `Spec` (sort) + `FilterSpec` (filter) + pagination | stable |
| [`auth`](./auth/) | Pluggable session: `HMACAuth` (single-user, per-login nonce) + `BcryptTOTPAuth` (multi-user, bcrypt + roles; TOTP 2FA in progress, not yet wired at login) | stable |
| [`i18n`](./i18n/) | `Strings`: every word the panel chrome speaks, English defaults + a Russian preset | stable |
| [`csrf`](./csrf/) | Double-submit CSRF tokens bound to session cookie (32-byte key floor) | stable |
| [`render`](./render/) | htmx fragment vs full-page, goldmark markdown | stable |
| [`resource`](./resource/) | **Core**: `Resource` declaration → list + CRUD form handlers (`Writer`, `OptionsFunc`) + nav entry + role-gating (`RequiredRole`) | stable |
| [`shell`](./shell/) | Layout + full sidebar + static assets (htmx, pm7 CSS/JS). See Sidebar below. | stable |
| [`tenant`](./tenant/) | Tenant-as-scope seam: a tenant is **any scope key** (a city, a company, a client). `Resolver`, `ScopeClause`, `Middleware`; `city_slug` is the first consumer | stable |
| [`mcp`](./mcp/) | Auto-expose a Resource as MCP read/list tools via go-mcpserver | stable |
| `media` | Upload + crop + imgproxy URL | planned |
| [`components`](./components/) | Pure-presentation widgets: stat cards, KPI strips, ring/bar/column charts, timeline, action queue, grouped lists, stepper, funnel bars, notices, occupancy board, unit strips, switches, settings frame, theme controls, sparkline. See the catalogue below. | grows with need |

## Component catalogue

Every exported component of [`components`](./components/), one row each. **Pick from
this table before writing any markup of your own** — the catalogue is enforced by
`components/catalogue_doc_test.go`, which fails when an exported component is not named in this section. Shared
primitives used across rows: `Tone`, `Variant` and `Trend` are the closed colour /
button-look / direction enums, and `Size` is the closed button-height enum (never pass
a CSS class); `PostAction` +
`HiddenField` are the CSRF-carrying POST-form primitive behind every mutating
control; the severity/state enums are `NoticeLevel`, `StepState`, `SpanTone`,
`UnitTone` and `TimelineKind`; `RingTone` is the ring-arc colour enum
(`RingToneYou` marks the caller's own data).

| Component | What it renders | Use it when | Go call |
|---|---|---|---|
| Grid | A responsive stat-card grid wrapping its children | Laying out dashboard tiles | `components.Grid(components.StatCardView(card1), components.StatCardView(card2))` |
| StatCard | One metric tile: label, value, delta arrow, sparkline; optionally one big link | A headline number on a dashboard | `components.StatCardView(components.StatCard{Label: "Revenue", Value: "12 300 ₽", Trend: components.TrendUp, Spark: series})` |
| KPIStrip | A slim bordered strip of divided KPI cells, scrolls on narrow screens | The metric row above a work queue | `components.KPIStrip([]components.KPI{{Label: "New", Value: "5"}})` |
| Sparkline | A server-side inline SVG sparkline — no JS, no chart library | A tiny trend beside a value | `components.Sparkline(values)` |
| Ring | A donut share of a real total, with optional centred value/total text | Comparing one value against the whole — your share, completion, coverage | `components.RingView(components.Ring{Value: 43, Total: 120, Size: 172, Tone: components.RingToneYou, Center: true})` |
| BarList | Horizontal rows scaled to a caller-declared shared total, never to the largest row | Comparing rows honestly against the same total — survey answers, named choices | `components.BarListView(components.BarList{Rows: []components.BarRow{{Label: "Yes", Count: 42, Highlight: true, Note: "you"}}, Total: 120})` |
| Columns | Vertical time-series bars scaled to the series maximum, with the current period accented | Counts over days, weeks or months | `components.ColumnsView(components.Columns{Series: []components.Column{{Label: "Mon", Value: 5}}, Current: 0})` |
| Timeline | Notes, status changes (From → To chips) and system events in time order | The history of one record on its detail page | `components.Timeline([]components.TimelineItem{{Kind: components.TimelineStatus, From: components.TimelineChip{Label: "new"}, To: components.TimelineChip{Label: "paid"}}})` |
| QueueList | A list of heterogeneous actionable rows, at most three actions per row | An action queue: leads, expiring placements, unpaid invoices | `components.QueueList([]components.QueueRow{{Title: "Lead #5", Actions: []components.RowAction{{Label: "Approve", Variant: components.VariantPrimary, Post: &post}}}})` — `components.QueueRowView(row)` re-renders one row for an htmx fragment |
| Grouped list | A titled white panel (`Group`) containing compact rows with a title, secondary line, value or action | A short read-only or lightly actionable list inside a detail page — never a hand-written table | `components.Group("Read most", "Pages read more than once")` wrapping `components.ListRows([]components.ListRow{{Title: "Page", Href: "/admin/pages/7", Value: "12"}})` — `components.ListRowView(row)` re-renders one row for an htmx fragment; `components.ActionGroup("Results", "Last 30 days", components.RowAction{Label: "Report", Href: "/report"})` puts one link at the right of the title |
| Stepper | An ordered lifecycle with a terminal outcome step and a hint line | Showing — and advancing — a record's workflow state | `components.StepperView(components.Stepper{Steps: []components.Step{{Label: "Paid", State: components.StepCurrent}}, Labels: components.StepperLabels{Done: "done"}})` |
| Funnel | Labelled bars scaled to the largest count, with exact numbers as text | Stage conversion of a pipeline | `components.FunnelView(components.Funnel{Bars: []components.FunnelBar{{Label: "Won", Count: 3, Tone: components.ToneGreen}}})` |
| Notice | A page-level severity message with an optional trailing link | A warning, a caveat, a blocked-action banner | `components.NoticeView(components.Notice{Level: components.NoticeWarn, Title: "Estimate", Text: "Totals exclude refunds"})` |
| Badge | A status chip: one word in a tone from the closed `Tone` set, escaped, unknown tone falls back to neutral | A status inside a custom page or detail section; in a list cell use `resource.BadgeCell(tone, text)` | `components.Badge(components.ToneGreen, "Active")` |
| Card | Bounded panel with optional title, subtitle, action and footer | Grouping related controls | `components.Card(components.CardOpts{Title: "Next contact"})` with children |
| Select | Native choices with optional groups | Picking a stage | `components.Select(components.SelectOpts{Name: "stage", Options: []components.Option{{Label: "Choose"}}, Groups: groups})` with `[]components.OptionGroup` |
| Lookup | A text field that finds one record by a search on the server; the choice is shown by name and the form posts its id (`LookupOption`, `LookupFound`, `LookupText`, `LookupPosted`) | Picking a customer out of thousands | `components.Lookup(components.LookupOpts{ID: "customer", Name: "customer", Label: "Customer", URL: "/admin/customers/find"})` in a `Field`; the URL answers with `components.LookupList(components.LookupFound{Options: []components.LookupOption{{Value: "7", Title: "Harbour Studio", Detail: "Dana Reyes"}}})` |
| Checkbox | Native checkbox with an optional wrapping label | Boolean form field | `components.Checkbox(components.CheckboxOpts{Name: "notify", Label: "Notify me"})` |
| Textarea | Multiline plain text | Team notes | `components.Textarea(components.TextareaOpts{Name: "note", Rows: 3})` |
| Alert | Status or urgent message with children | Rich feedback after an action | `components.Alert(components.AlertOpts{Title: "Saved"})` with children |
| TabsNav | Page navigation with a current link | Switching between related views | `components.TabsNav(components.TabsNavOpts{Label: "Reports", Tabs: tabs})` with `[]components.Tab` |
| PageHeader | Page title, optional subtitle and trailing actions | Dashboard or report heading | `components.PageHeader(components.PageHeaderOpts{Title: "Reports"})` with actions as children |
| Toolbar | Wrapping group of controls | Related buttons or filters | `components.Toolbar(components.ToolbarOpts{})` with controls as children |
| EmptyState | Empty view with an optional description and next step | A custom page without data | `components.EmptyState(components.EmptyStateOpts{Title: "No reports"})` with a link as a child |
| Stack | Vertical spacing with an optional width limit | Grouping sections or form fields | `components.Stack(components.StackOpts{Gap: components.SizeLg})` with sections as children |
| Button | A Basecoat button: `.btn` plus `data-variant` / `data-size` from the closed `Variant` / `Size` sets; `Href` makes it a link, `Disabled` drops the href and sets `aria-disabled` | Any button or button-shaped link in your own page markup | `components.Button(components.ButtonOpts{Variant: components.VariantPrimary, Type: "submit"})` with the label as children |
| Diff | An old → new change inline: old value struck through, new one bold, an arrow between; an empty side renders only the other | A changed value in a history or audit row; in a list cell use `resource.DiffCell(from, to)` | `components.Diff("draft", "live")` |
| Field | One control with its label, help line and error line (`role="alert"`), each carrying a stable id | Wrapping any input so its label, help and error are announced | `components.Field(components.FieldOpts{ID: "email", Label: "Email", Help: "We never share it", Required: true})` wrapping `components.Input(...)` |
| Input | A Basecoat input: `.input`, `type="text"` by default | A text/number/email field inside a `Field` | `components.Input(components.InputOpts{ID: "email", Name: "email", Type: "email"})` — pass `templ.Attributes{"aria-describedby": components.FieldDescribedBy(f), "aria-invalid": "true"}` via `InputOpts.Attrs` (set `aria-invalid` only when `components.FieldInvalid(f)`) |
| CopyButton | A button that copies a field's value and says so beside itself, or selects the value where a page may not copy | A one-time link or a code to hand over | `components.CopyButton(components.CopyButtonOpts{Field: "link", Label: "Copy"})` beside a readonly `Input` with the ID `link` |
| OccupancyBoard | A month-grid of lease spans per row, free gaps as links, zoom control | The time axis of positions over 6/12/18 months | `components.OccupancyBoard(components.Occupancy{Rows: []components.OccupancyRow{{Num: 1, Label: "Board 1"}}, Spans: []components.Span{{Row: 1, From: from, To: to, Tone: components.SpanHold}}, Start: start, Months: 6, Today: today, GapHref: "/admin/leases/new?row={row}&from={from}&to={to}", ZoomHref: "/admin/occupancy?months={months}", Labels: components.OccupancyLabels{}})` — free-gap links appear only when `GapHref` is set |
| UnitStrip | Numbered state tiles (free/hold/sold/…) wrapping inside a list cell | The state-today of many rows — a stacking-plan cell | `components.UnitStrip(components.UnitRow{Units: []components.Unit{{Num: 3, Tone: components.UnitSale}}, Labels: components.UnitLabels{}})` — `components.UnitLegend(labels)` once above the list |
| Switch | An on/off setting that posts on click and swaps in place | A boolean setting that flips without leaving the page | `components.SwitchView(components.Switch{Action: "/admin/toggle", Token: csrfToken, Fields: []components.SwitchField{{Name: "id", Value: "7"}}, On: true, Label: "Collector enabled"})` |
| Theme controls | Segmented skin choice with colour swatches, and a light/dark choice | The theme rows of a settings page: `shell.ThemeRows(ctx)` returns them ready-made, with the skin row present only when two or more skins are allowed | `shell.ThemeRows(ctx)` for a standard settings page; to render a control directly, build a `components.ThemeChoice` (`ThemeSkin` options, each with a light and dark `Swatch`) and call `components.ThemeSkinControlView(choice)` / `components.ThemeModeControlView(choice)` |
| Settings frame | Titled sections of label+control rows inside a sub-navigated settings layout | Any settings page | `components.SettingsLayoutView(components.SettingsLayout{Nav: []components.SettingsNavGroup{{Items: []components.SettingsNavItem{{Title: "General", URL: "/admin/settings"}}}}})` wrapping `components.SettingsSectionView(components.SettingsSection{Rows: []components.SettingsRow{{Label: "Enabled"}}})` — `components.SettingsRowView(row)` for one row |
| SplitView | A list, the open item and an aside as panes that scroll on their own: three, two, or one at a time by the room there is; `At(PaneOne)` / `At(PaneSeveral)` (`PaneWidth`) keep a control to one arrangement | A shared inbox or any list whose items are read and handled in turn | `components.SplitView(components.SplitViewOpts{List: list, Main: main, Aside: aside, Open: true, ListLabel: "Conversations", MainLabel: "Conversation", AsideLabel: "Customer"})` as the page's only content |
| Pane parts | The head of the list (`PaneTitle`, `PaneSearch` with `PaneSearchOpts`), of the open item (`PaneHead`), what scrolls (`PaneBody`) and a line with buttons in place of a composer (`PaneFoot`) | The inside of a `SplitView` pane | `components.PaneHead(components.PaneHeadOpts{Title: "Harbour Studio", State: "waits 3 h", Late: true, Back: "/admin/inbox", BackLabel: "Conversations", Aside: "Customer", Fact: components.TextLink{Label: "Room 5 to 14 January", Href: "#rooms"}})` |
| Aside parts | Titled blocks (`PaneSection`, `PaneSectionOpts`) of label and value (`PaneRow`, `PaneUnder`), steps that a phone shows as a bottom bar (`PaneActions`, `PaneAction`), things with lines and states (`PaneItems`, `PaneItem`, `PaneLine`), a `Checklist` of `CheckItem` and people (`ContactList`, `Contact`, `TextLink`) | What is known about the open item, beside it | `components.PaneItems([]components.PaneItem{{Title: "Room 5", Lines: []components.PaneLine{{Text: "14 December – 14 January"}, {Text: "Live, 19 days left", Tone: components.ToneGreen}}}})` |
| InboxList | Rows of name, time, last line and a quiet line, the open one marked, a thin heading over a group (`InboxRow.Group`) | The list pane of an inbox | `components.InboxList("Conversations", []components.InboxRow{{Href: "/admin/inbox/7", Title: "Harbour Studio", Time: "3 h", Late: true, Preview: "Could you send the price?"}})` |
| InboxRows | The rows of an InboxList without the list | A response that adds rows to a list | `components.InboxRows(rows)` |
| Thread | Messages of two sides (`LineSide`), notes, days and events (`LineKind`), opened at the newest line; the author stands once per run, with a warning under it when the reader must doubt the line (`Warn`), and hidden words say whose each line is (`ThreadLabels`) | A conversation, whatever channels it came through | `components.ThreadView(components.Thread{Label: "Messages", Lines: []components.ThreadLine{{Author: "Dana", Via: "Chat", Body: "Hello", Time: "11:28"}}})` — `components.ThreadLines(lines)` re-renders the lines alone |
| Pinned lines | One or two older lines over a `Thread`, each a link to where it stands | A line that still matters and is above the lines shown | `components.PinnedLines(components.PinnedLinesOpts{ID: "pins", Label: "Unanswered, above:", Lines: []components.PinnedLine{{Author: "Dana", Time: "3 Dec", Body: "Hello?", Href: "/talks/7?before=x#line-4"}}})`; give the `ThreadLine` the same `ID`, and `hx-swap-oob` in `Attrs` when a refresh answers with it |
| Composer | A message field with its button, and slots that each stand on their own: channels, subject, note, tools, steps, a start, a strip | Writing in a `Thread` | `components.ComposerView(components.Composer{ID: "composer", Message: components.ComposerForm{Post: post, FieldID: "reply", Name: "text", Label: "Message", Submit: "Send"}, Channels: []components.ComposerChannel{{Value: "chat", Label: "Chat", Selected: true}}})`; `ComposerSubject` for letters, `ComposerAway` for a channel written to in another program; `components.ChooseChannel("composer", 1)`, `components.InsertText("reply", text)` and `components.WriteNote("composer")` are attributes for a link or an `ActionItem` |
| Action groups | Sections of actions from a navigation tree, optionally folded under a summary | A list of destinations, with an optional setting and footer | `components.ActionGrid([]components.ActionSection{section}, "More")` or `components.ActionSectionView(section)` |
| Views inside a split | Set `SplitViewOpts.AsideViews` to keep actions in the customer's column | Show a form without covering the conversation, with Back restoring the previous view | Put the existing `Sheet` in `AsideViews`; the same links still work without scripts |
| Sheet | A menu at the control that opened it, on a phone a sheet at the bottom edge | A choice or a short form that belongs to one control | `components.Sheet(components.SheetOpts{ID: "stage", Title: "Stage", Close: "Done"})` around `components.ActionList("", []components.ActionItem{{Label: "Won", Post: &post}})`; opened by `components.Pick(components.PickOpts{Sheet: "stage", Label: "Stage", Value: "New"})`, by `Quiet`, or by any button with `components.SheetTarget("stage")` |
| Form in a sheet | A page's form in a modal dialog over the page it was opened from, at the right edge, on a phone from the bottom | A form of a few fields that belongs to the open item and also has a page of its own | `components.Sheet(components.SheetOpts{ID: "do", Title: "Order", Close: "Close", Form: true})`; opened by `components.Quiet(components.QuietOpts{Label: "New order", Href: "/orders/new", Attrs: components.OpenInSheet("do", "/orders/new")})` |
| Form foot | The end of a form: its buttons and one line over them; in a form sheet it stays at the bottom edge while the fields scroll | A form that also opens in a sheet and can be taller than it | `components.FormFoot(components.FormFootOpts{Summary: "12 January to 11 February, 240"})` around `components.Button(components.ButtonOpts{Variant: components.VariantPrimary, Type: "submit"})`, the last thing inside the `form` |
| Quick picks | A question with a row of answers, each a POST, one of them may open a `Sheet` | "When to write again": one tap instead of a date field | `components.QuickPicks(components.QuickPicksOpts{Title: "When to write again", Post: post, Name: "at", Picks: []components.QuickPick{{Label: "Tomorrow", Value: "1d"}}})` |
| Quiet and PickBar | A control in bold words without a frame: a link, a POST or a sheet's opener; `PickBar` puts `Pick` and `Quiet` in one row of chips | Secondary actions beside one filled button | `components.Quiet(components.QuietOpts{Label: "Write", Icon: components.IconWrite, Href: "/admin/inbox/new"})` |
| PostButton | A `Button` that posts, with its form around it | One state-changing button outside a queue row | `components.PostButton(components.PostButtonOpts{Label: "No answer needed", Post: post})` |
| Icon and IconButton | Line icons from the closed `IconName` set; the button is 44 px and always named | A control with no room for its word | `components.IconButton(components.IconButtonOpts{Icon: components.IconPhone, Label: "Call", Href: "tel:+15550100"})` — `components.Icon(components.IconBack)` alone is decoration |
| PostAction | Not visual itself: the real `<form method=post>` + hx-post primitive behind Stepper steps, queue actions and switches | Any state-changing action — never a bare GET link | `components.PostAction{URL: "/admin/x/approve", Token: csrfToken, Fields: []components.HiddenField{{Name: "id", Value: "7"}}, Target: "#row-7"}` |
| ButtonClassTwins | Not visual itself: the legacy `.btn-*` class → `.btn[data-variant=…]` / `.btn[data-size=…]` selector table, derived from the component's own `Variant` and `Size` tables | A CSS guard that must check a skin styles both the legacy class and the Button attribute form — never a hand-written twin list | `components.ButtonClassTwins()[".btn-danger"]` → `".btn[data-variant=destructive]"` |

`Pagination` is **not** here on purpose: the standard list pagination and the
sidebar badges are rendered by the framework itself (`resource` list chrome, a
`NavItem.Badge` callback) — you declare them, you never call them.

## Building a new admin on go-panel — checklist

1. **Scope with `tenant`.** A tenant is any scope key — a city, a company, a client.
   Declare `Scope: tenant.Scope{Column: "p.company_slug"}` on the resource and resolve
   the tenant at request entry with `tenant.PathResolver` (`/admin/tenant/{slug}/…`)
   or `tenant.SubdomainResolver`; the framework injects the WHERE unconditionally, but
   your `Lister` must apply `ListQuery.WhereConds` / `WhereArgs` to its SQL. Set
   `Config.TenantAuthorizer` as well: the default (`tenant.GlobalOnlyAuthorizer`) allows
   only the built-in global tenant and denies every other.
2. **A list of rows is a `resource.Resource`.** Always — even when the rows are
   computed (`Lister` is arbitrary SQL, `GROUP BY` included). Never hand-write a
   `<table>`.
3. **Filters per DESIGN.md §Interaction:** `hx-get` + `hx-target` + `hx-push-url` on a
   `<form>`, selectors are `<button type="submit">` — no inline handlers, bookmarkable
   without scripting.
4. **Pick from the component catalogue above before writing markup.** A timeline, a
   queue, a stepper, bars, a notice almost certainly already exist.
5. **Anything missing → upstream issue, not a local copy.** Extend the kit here
   (additive fields are backward-compatible) so every consumer gets the fix; a
   downstream copy is a second design system nobody maintains.

## Sidebar (shell)

The left-nav is **data-driven** — it renders from the `[]NavItem` that `Register` builds out of
your `Resource` declarations (Name/Title/Icon/Group/Badge/Visible/RequiredRole). You declare
data, not markup. Capabilities (all opt-in, zero-value = off, backward-compatible):

- **Icon-rail collapse** — 220↔56px, cookie-persisted, **SSR (no FOUC)**, `aria-current`.
- **Collapsible groups** — group headers click-to-collapse, per-group cookie state, SSR.
- **Nested submenus** — `NavItem.Children` (one level), active-parent auto-expand.
- **Mobile off-canvas drawer** — hamburger + backdrop + Esc below 768px; desktop unchanged.
- **Tooltips** — icon-rail wayfinding in collapsed mode (pure CSS, CSP-clean).
- **Live badges** — `Badge func(ctx) string` rendered as a pill (a page that refreshes itself keeps it
  in step with `shell.NavCount(id, text)` in its answer); wrap in `shell.CachedBadge(ttl, fn)`
  so a DB count isn't run on every render.
- **Role-gating** — `Resource.RequiredRole` enforces at the route (403 on direct URL via the
  `RoleAuthenticator` capability) **and** auto-derives nav-hide. `Visible func(ctx) bool` is an
  orthogonal cosmetic filter (feature flags / tenant tier) — never a security authority.
- **Profile block** — sticky-bottom name/role + logout; degrades to logout-only when the auth
  backend has no session role (e.g. `HMACAuth`).

`NavItem`/`Resource` carry function/slice fields → **not comparable** (never use as a map key
or with `==`).

## Language of the chrome (Strings)

Every word the panel prints itself — row actions, headings, empty states, validation messages, the
sidebar, the login and second-factor pages, 2FA enrollment, the Trash — lives in one
`resource.Strings` value. Unset, it is the English text the panel always had. Set only what you want
changed (an unset field falls back to its default), or start from the Russian preset:

```go
s := resource.RussianStrings()
s.New = "+ Добавить" // adjust one word

p := resource.New(resource.Config{
    Strings: s,
    ProfileName: func(ctx context.Context, userID string) string { return users.DisplayName(ctx, userID) },
    // ...
})
resource.Register(p, resource.Resource{
    // Captions for the filter groups (default: the raw Filter.Key, e.g. "STATUS").
    FilterGroupLabels: map[string]string{"status": "Статус"},
    // ...
})
```

Text that embeds a value (a title, a count) is a func field, so a language that declines nouns puts
the value where its grammar wants it. What the panel does not translate: your own `Resource.Title`,
column and field labels, cell values (you write those), and the plain-text bodies of HTTP error
responses (`bad request`, `render failed`).

`Config.ProfileName` turns the session user id shown in the sidebar into a display name. nil, or an
empty return, keeps showing the id; it is called once per full-page render and a panic inside it is
logged and ignored.

## Quickstart

```go
import (
    "github.com/anatolykoptev/go-panel/admintable"
    "github.com/anatolykoptev/go-panel/auth"
    "github.com/anatolykoptev/go-panel/resource"
    "github.com/anatolykoptev/go-panel/tenant"
)

a := auth.NewHMACAuth(auth.HMACConfig{
    Username: os.Getenv("ADMIN_USER"),
    Password: os.Getenv("ADMIN_PASSWORD"),
    HMACKey:  []byte(os.Getenv("ADMIN_HMAC_KEY")),
    BasePath: "/admin",
    Secure:   true,
})

p := resource.New(resource.Config{
    Title:    "My Admin",
    BasePath: "/admin",
    Auth:     a,
})

resource.Register(p, resource.Resource{
    Name:  "places",
    Title: "Places",
    Icon:  "📍",
    Group: "Content",
    Sort: admintable.Spec{
        Columns: []admintable.Column{
            {Key: "name",    Label: "Name",    Sortable: true, SQLExpr: "p.name"},
            {Key: "updated", Label: "Updated", Sortable: true, SQLExpr: "p.updated_at", NullsLast: true},
        },
        DefaultKey: "updated",
        DefaultDir: admintable.Desc,
    },
    Filter: admintable.FilterSpec{Filters: []admintable.Filter{
        {Key: "status", SQLExpr: "p.status", Match: admintable.Eq, Allowed: []string{"published","draft"}},
        {Key: "q",      SQLExpr: "p.name",   Match: admintable.ILike},
    }},
    Scope: tenant.Scope{Column: "p.city_slug"},
    // Optional: live count pill on the nav item, TTL-bounded.
    Badge: shell.CachedBadge(30*time.Second, func(ctx context.Context) string {
        return strconv.Itoa(store.CountPlaces(ctx))
    }),
    // Optional (BcryptTOTPAuth consumers): gate route + nav by role.
    // RequiredRole: "editor",
    Lister: func(ctx context.Context, q resource.ListQuery) ([]resource.Row, int, error) {
        return store.ListPlaces(ctx, q) // your pgxpool query
    },
})

mux.Handle("/admin/", p.Handler())
```

## Runnable example

```bash
go run ./example
# open http://localhost:8080/admin/  username: admin  password: demo
```

## Layering

```
go-kit (data primitives: admintable Spec/FilterSpec, embed, fileopt)
  ↑
go-panel (admin UI kit: admintable/auth/csrf/render/shell/tenant/resource/writer)
  ↑
apps — go-job (composes the kit). go-nerv / oxpulse-admin / go-grad migrating onto it.
```

## Architecture constraints

- **No framework entry point** — import only what you need.
- **No schema ownership** — `Lister` and `Writer` (CRUD) are app-supplied closures. The kit never assumes a schema.
- **Data-driven nav, not compositional** — you register `Resource`s; the kit builds the sidebar. You do not hand-write nav markup per page. (This is why a wholesale Tailwind/compositional sidebar lib is NOT vendored — it would force every consumer to drop declarative registration.)
- **`shell` is a pure presentation sink** — it imports neither `net/http` nor `auth`. The `resource` layer parses the request (cookies, session) and threads display state via one `ChromeState` context value. Role/auth logic never runs inside the template.
- **No CDN** — all static assets (htmx.min.js, pm7 CSS/JS) served from embedded FS. Safe behind ТСПУ.
- **Tenant scope is unconditional** — a Resource with `Scope.Column != ""` always gets the WHERE injected. Cannot be bypassed per-call.
- **SQL safety via admintable** — only author-declared `SQLExpr` compile-time constants + literal operators reach SQL. URL bytes are bind args only.
- **Non-SQL listers** — `ListQuery.Filters` carries the active, validated filter values
  (`map[key][]string`, declared filters only, closed sets already enforced; an empty `AnyOf` element is dropped, unlike in the generated SQL). A Lister that calls
  an upstream API reads it instead of `WhereConds`; give each `Eq`/`AnyOf` filter a non-empty
  `SQLExpr` (the column key you want back) to satisfy admintable validation, and ignore the SQL.
- **Role-gating is fail-closed** — set `RequiredRole` against an auth that can't enforce roles and `Register` panics; a hidden nav link is always backed by a real route gate.

## Development

```bash
make generate  # templ generate (edit *.templ → regen *_templ.go → commit BOTH)
make build     # go build ./...
make test      # go test -race ./...
make lint      # golangci-lint run ./...
make check     # lint + test
```

Releases run via the fleet's local release-please driver (GitHub Actions runner minutes are
billing-gated), not GHA. Extend the kit with **additive** `NavItem`/`Resource` fields to keep
every consumer backward-compatible.

## License

MIT
