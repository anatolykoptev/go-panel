# ADR-007 — Notifications bell and centre (`NotificationSource`)

- Status: **Accepted** (2026-12-09)
- Deciders: operator
- Relates: ADR-006 (on by default, exception 1), DESIGN.md § Notifications bell,
  `CAPABILITIES.md`

## Context

A paid job waiting for approval (OxAnswer's "Pending spend") only showed as a count
badge on the Settings gear: no text, no history, no way to say "seen". Every
mature admin has a notification centre; the first consumer needs one now, and the
next ones (go-grad leads, go-job replies) will hand-roll a second design system
if the framework has none (CLAUDE.md: add the primitive here).

## Prior art

- **Filament database notifications** (checked against its 4.x docs): one call
  (`databaseNotifications()`) turns on a bell in the topbar with an unread
  count, a slide-over list, mark one and mark all read, Livewire polling
  (default 30 s, `databaseNotificationsPollingInterval`), and per-notification
  actions that open a URL, optionally marking read (`markAsRead()`). Docs warn to
  validate user-controlled URLs.
- **Laravel Nova** notification centre: bell with a pip, a dropdown of recent
  items, "mark all as read", each item links to its resource.
- **django-notifications-hq**: unread count and list as a template tag/API,
  `mark_as_read` / `mark_all_as_read`, `unread` first; leaves the UI to the project.

## Decision

Ported:

- The bell with an unread pip, a dropdown of recent items, mark one / mark all
  read, a click that opens the URL, periodic polling for the count, a full page
  behind a "View all" link.
- Enabled by one setting and off by an explicit flag (ADR-006).
- Unread first in the list (django-notifications, Filament).

Not ported, and why:

- **Notification storage and a send API** (`sendToDatabase`, a table, a model).
  A service's data lives in its own database; go-panel gets a four-method
  `NotificationSource` and keeps nothing. Filament owns a table because Laravel
  owns the app; go-panel does not.
- **Slide-over, toasts, broadcast/websocket, notification actions as buttons.**
  A dropdown (a bottom sheet on a phone) and 45 s htmx polling cover the need with
  no new transport and no second CSP exception; one URL per item replaces an
  action list.
- **Per-user preferences and channels** (mail, push): a delivery concern of the
  consumer.

Shape:

- `resource.NotificationSource{Unread, List(page), MarkRead(ids), MarkAllRead}`,
  every call scoped by `ident`, the session's `UserID` (`""` for the single-operator
  `HMACAuth`), taken from the verified session and never from the request. `List`
  has an offset (the proposal had only a limit) because the page paginates, and
  returns unread first: ordering belongs to the store, which can index it.
- `Config.Notifications{Source, Disabled, PollInterval, MenuSize, PageSize, Clock}`.
  No source means no bell (it needs consumer data, ADR-006 exception 1). The
  feature is dropped, with a log line and no panic, when `CSRFKey` or the session
  cookie name is missing: a bell whose mark buttons cannot be CSRF-protected is
  not drawn.
- Routes under `{base}/notifications/`: the page, `menu/` and `badge/` fragments
  (GET) and `read`, `read-all`, `open` (POST through `MountAction`: guard, CSRF,
  form cap). A Resource or page named `notifications` costs the feature (logged).
- A URL is followed or linked only when it is a same-origin path; anything else
  renders the row as text. This is checked structurally, at render and again in the
  `open` redirect, so `//host`, `/\host` and `javascript:` never leave the panel.
- A source error or panic never takes a page down: the pip shows nothing (not a
  wrong number) and the dropdown says it could not load.
- The bell is added to the chrome only for pages behind the guard (`pageChrome`),
  never for the login screen.

## Consequences

- A panel without a source renders byte-identically (the goldens are untouched):
  no markup, no CSS, no script behaviour.
- `Unread` runs on every full page render and every poll: the consumer keeps it an
  indexed count (wrap it in a cache if it is not).
- Sidebar chrome gains a `profileRail` template that carries the rail-only bell and
  settings rows; the output for a panel with no bell is unchanged.
- OxAnswer wires a source over its pending-spend table in its own PR; nothing in
  go-panel names it.

## Addendum: styling reuse

The dropdown surface (background, border, radius, shadow) and header label come from the PM7 menu tokens and `.pm7-menu-label` already embedded in the panel, and the unread count is the shared `.badge .badge-negative`. `PM7Menu` itself is not used: its popup must live inside the trigger element, which the clipped sidebar would cut off, and it binds its items once while this list is swapped by htmx. templUI was evaluated and not ported (a second menu implementation beside PM7).
