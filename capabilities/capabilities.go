// Package capabilities is the single list of what go-panel does and whether each
// capability is ON by default, opt-in, or not built. CAPABILITIES.md is generated
// from Features (go run ./capabilities/cmd/gen), a test fails when the committed
// file differs, and another fails when a Proof names a test that does not exist,
// so the document cannot drift from the code or promise a behaviour nothing
// checks. Read CAPABILITIES.md before building a page in a consumer: a feature
// listed ON needs no code, and one listed opt-in names the exact call.
package capabilities

import (
	"fmt"
	"strings"
)

// Default says how a capability ships.
type Default string

// The three states.
const (
	On       Default = "on"        // active with no call from the consumer
	OptIn    Default = "opt-in"    // the consumer calls or configures something
	NotBuilt Default = "not built" // does not exist in go-panel yet
)

// Feature is one capability.
type Feature struct {
	// ID is a stable slug; ADR-006 and the doc link to it.
	ID string
	// Area groups rows in the document: Account and chrome, Lists and data,
	// Page components, Access and scope, Integrations, Not built.
	Area string
	// Name is the human label.
	Name string
	// Default is the shipping state.
	Default Default
	// Call is the exact call or field that turns it on (OptIn) or tunes it (On).
	// "-" when there is nothing to call.
	Call string
	// OptOut is how an ON capability is switched off. "-" when it cannot be.
	OptOut string
	// Why is the one-line reason an OptIn capability is not default, or what an
	// ON one needs to show up. Required for OptIn and NotBuilt.
	Why string
	// Proof is the name of a Test function that goes red when the capability's
	// default is wrong. Required for ON; checked to exist.
	Proof string
}

// The document's sections.
const (
	AreaAccount      = "Account and chrome"
	AreaLists        = "Lists and data"
	AreaComponents   = "Page components"
	AreaAccess       = "Access and scope"
	AreaIntegrations = "Integrations"
	AreaNotBuilt     = "Not built"
)

// Areas lists the document's sections in order.
var Areas = []string{AreaAccount, AreaLists, AreaComponents, AreaAccess, AreaIntegrations, AreaNotBuilt}

// Features is the registry. Keep rows in Area order; the doc follows this order.
var Features = []Feature{
	{ID: "standalone-page", Area: AreaAccount, Name: "Public page with the login card and optional brand", Default: OptIn,
		Call: "shell.StandalonePage(shell.StandaloneOptions{Title, StaticBase, Brand, Skin, Theme})", OptOut: "-",
		Why: "The application supplies the route, form and access policy as needed.", Proof: "TestStandalonePage_PublicForm"},
	{ID: "settings-area", Area: AreaAccount, Name: "Settings area (Profile, Security, Appearance, consumer pages)", Default: On,
		Call: "resource.New(...) then Handler(); add pages with Panel.AddSettingsPage / MountSettings(SettingsConfig{Pages})", OptOut: "MountSettings(SettingsConfig{Disabled: true})",
		Why: "Account rows need an auth.AccountStore (BcryptTOTPAuth supplies its own); HMACAuth gets Appearance only.", Proof: "TestSettingsDefault_MountedWithoutAnyCall"},
	{ID: "settings-gear", Area: AreaAccount, Name: "Settings gear beside the operator's name (SVG, active state, optional count badge, rail fallback)", Default: On,
		Call: "ProfileConfig.SettingsBadge func(ctx) string for a count", OptOut: "ProfileConfig.LegacySettingsRow",
		Why: "Shown wherever the settings area is.", Proof: "TestSettingsGear_BesideTheNameWithBadge"},
	{ID: "notifications", Area: AreaAccount, Name: "Notifications bell, dropdown and /notifications page (unread pip, mark read, mark all read, polling)", Default: OptIn,
		Call: "resource.Config{Notifications: resource.NotificationsConfig{Source: yourSource}}; Source is a resource.NotificationSource (Unread, List, MarkRead, MarkAllRead)", OptOut: "NotificationsConfig.Disabled",
		Why: "Needs the consumer's notification store (go-panel keeps none), so there is nothing to show by default; once a Source is set the bell is on with no further call (ADR-007).", Proof: "TestNotifications_BadgeCountRendered"},
	{ID: "settings-frame-hooks", Area: AreaAccount, Name: "Consumer page in the settings frame (own route, badge, RenderSettings, Resource inside it)", Default: OptIn,
		Call: "SettingsPage{URL, Badge}, Panel.RenderSettings, Resource.SettingsPage", OptOut: "-",
		Why: "Needs a consumer page to host; nothing to show by default.", Proof: "TestSettingsPages_URLEntryRenderSettingsAndResource"},
	{ID: "phone-bar", Area: AreaAccount, Name: "Phone bar: up to five sidebar entries as links at the bottom edge, with icon, label and count", Default: OptIn,
		Call: "shell.NavItem{Bar: &shell.NavBar{Label, Icon, Menu}}", OptOut: "-",
		Why: "The application chooses its few main pages. Hides while a split view has an item open or a page carries data-gp-fullscreen.", Proof: "TestPhoneBar_LinksIconLabelCount"},
	{ID: "nav-view", Area: AreaAccount, Name: "A shorter sidebar for one role, with every page kept at its address", Default: OptIn,
		Call: "Panel.SetNavView(func(ctx, items) items); Panel.SessionNav(ctx) lists what the menu leaves out", OptOut: "-",
		Why: "The full registry is the default menu.", Proof: "TestNavView_ReshapesSidebarOnly"},
	{ID: "profile-block", Area: AreaAccount, Name: "Operator name and role in the sidebar", Default: On,
		Call: "Config.ProfileName func(ctx, userID) string for a display name; Config.RoleLabel func(role) string for the role", OptOut: "-",
		Why: "Needs a per-operator session (BcryptTOTPAuth); HMACAuth shows a bare Sign out.", Proof: "TestProfileBlock_DegradesToLogout_WhenNoSession"},
	{ID: "sign-out", Area: AreaAccount, Name: "Sign out", Default: On,
		Call: "ProfileConfig.LogoutURL to point it elsewhere", OptOut: "-",
		Why: "No opt-out today: an admin panel with no way out is a bug, not a choice.", Proof: "TestProfileBlock_DegradesToLogout_WhenNoSession"},
	{ID: "theme-toggle", Area: AreaAccount, Name: "Light / dark toggle (cookie sb-t)", Default: On,
		Call: "Config.DefaultTheme to choose the first-visit theme", OptOut: "-", Why: "-", Proof: "TestChrome_ZeroFields_GoldenStable"},
	{ID: "skin-picker", Area: AreaAccount, Name: "Skin choice in Appearance", Default: OptIn,
		Call: "Config.Skins = []string{...}", OptOut: "-",
		Why: "Needs the consumer to say which skins operators may pick; one skin offers no choice."},
	{ID: "password-change", Area: AreaAccount, Name: "Change password and sign out on other devices", Default: On,
		Call: "SettingsConfig.RateLimiter / PasswordRate to tune the throttle", OptOut: "Disabled, or a store without auth.EpochStore (fails closed)",
		Why: "Needs an account store implementing auth.EpochStore (PgxAccountStore does) and Config.CSRFKey of 32 bytes.", Proof: "TestSettingsDefault_PasswordRoutesMountedImplicitlyBehindCSRF"},
	{ID: "two-factor", Area: AreaAccount, Name: "Two-factor (TOTP) self-service enrollment", Default: OptIn,
		Call: "resource.MountTOTPEnrollment(p, TOTPEnrollmentConfig{...})", OptOut: "-",
		Why: "Needs a TOTPStore and an encryption key, and changes sign-in semantics: a consumer decides it."},
	{ID: "interface-language", Area: AreaAccount, Name: "Interface language", Default: OptIn,
		Call: "Config.Strings = resource.RussianStrings() (or your own)", OptOut: "-",
		Why: "English is the default; the right language is the consumer's data."},
	{ID: "record-locales", Area: AreaAccount, Name: "Per-record translation editing", Default: OptIn,
		Call: "Config.Locales = locale.Set{...} with Translatable fields", OptOut: "-",
		Why: "Needs the consumer's language list and translatable columns."},
	{ID: "page-layout", Area: AreaLists, Name: "Dashboard and report layout", Default: OptIn,
		Call: "components.Stack, components.PageHeader, components.Toolbar, components.EmptyState", OptOut: "-",
		Why: "Consumer pages supply the headings, controls and empty view.", Proof: "TestLayoutSlots"},
	{ID: "list-sort-filter-paging", Area: AreaLists, Name: "Sortable headers, filter chips, pagination, views", Default: On,
		Call: "declare Resource{Sort, Filter, Views, Lister}", OptOut: "-", Why: "-", Proof: "TestPaginationPreservesFilterParams"},
	{ID: "compact-rows", Area: AreaLists, Name: "Compact list rows on a phone instead of labelled cards", Default: OptIn,
		Call: "resource.Row{Compact: []components.InboxRow{{Title, Time, Preview}}}", OptOut: "-",
		Why: "The application picks the two or three values that matter.", Proof: "TestCompactRows"},
	{ID: "filter-note", Area: AreaLists, Name: "A line between the filters and the rows", Default: OptIn,
		Call: "Resource.FilterNote func(ctx, r) templ.Component", OptOut: "-",
		Why: "Nothing to show by default.", Proof: "TestFilterNote"},
	{ID: "computed-paging", Area: AreaLists, Name: "Pagination for computed rows", Default: OptIn,
		Call: "resource.PageSlice(rows, q) in a Lister, or resource.Pager{BaseURL, Target}, pager.ListQuery() and resource.PagerView(pager)", OptOut: "-",
		Why: "Filter and order rows first. Set pager.Total from PageSlice so stale pages can link back.", Proof: "TestComputedPager"},
	{ID: "computed-filters", Area: AreaLists, Name: "URL-backed filters for computed rows", Default: OptIn,
		Call: "resource.FilterBar(resource.FilterBarOptions{BaseURL, Target, Groups})", OptOut: "-",
		Why: "One GET form submits all live filters and resets the page. The application interprets the filters.", Proof: "TestComputedFilterBar"},
	{ID: "embedded-table", Area: AreaLists, Name: "Embedded responsive table", Default: OptIn,
		Call: "resource.TableView(resource.TableSpec{Columns: cols, Rows: rows, Caption: title})", OptOut: "-",
		Why: "The host page supplies the rows and columns.", Proof: "TestTableView"},
	{ID: "cell-content", Area: AreaLists, Name: "Typed cell content", Default: OptIn,
		Call: "resource.LinkCell(text, href), resource.CodeCell(text), resource.ComponentCell(c) or Cell.Content", OptOut: "-",
		Why: "The consumer supplies the component or link.", Proof: "TestCellContentPrecedence"},
	{ID: "detail-content", Area: AreaLists, Name: "Custom detail section body", Default: OptIn,
		Call: "resource.DetailSection{Content: c}", OptOut: "-",
		Why: "The consumer supplies the section component.", Proof: "TestDetailSectionContent"},
	{ID: "empty-states", Area: AreaLists, Name: "Empty list and empty trash states", Default: On,
		Call: "Strings.* to reword", OptOut: "-", Why: "-", Proof: "TestDefaultsRenderUnchanged"},
	{ID: "csrf", Area: AreaLists, Name: "CSRF on every write (Writer forms, MountAction, settings actions)", Default: On,
		Call: "Config.CSRFKey (32 bytes or more; Register panics without it when a Writer exists)", OptOut: "-",
		Why: "Not optional: a write without it is a vulnerability, not a feature.", Proof: "TestMountAction_MissingCSRF_Rejected"},
	{ID: "action-uploads", Area: AreaLists, Name: "Multipart uploads on POST actions", Default: OptIn,
		Call: "ActionSpec.Upload = &resource.UploadPolicy{MaxBytes: 8 << 20, Fields: []string{\"file\"}}", OptOut: "-",
		Why: "The app chooses the body limit and file fields, validates files and owns storage.", Proof: "TestMountAction_Upload"},
	{ID: "security-headers", Area: AreaLists, Name: "Content-Security-Policy and security headers on rendered pages", Default: On,
		Call: "-", OptOut: "-", Why: "Not optional.", Proof: "TestRenderPage_SetsSecurityHeaders"},
	{ID: "trash-undo", Area: AreaLists, Name: "Trash page and undo toast", Default: OptIn,
		Call: "Writer.Delete + Writer.Restore (undo toast), Resource.TrashLister (Trash page)", OptOut: "-",
		Why: "Needs the consumer's soft-delete data; a hard delete has nothing to restore."},
	{ID: "card", Area: AreaComponents, Name: "Panel with header and footer", Default: OptIn,
		Call: "components.Card(components.CardOpts{...})", OptOut: "-", Why: "Supply body content as children.", Proof: "TestCard_Slots"},
	{ID: "select", Area: AreaComponents, Name: "Native select with option groups", Default: OptIn,
		Call: "components.Select(components.SelectOpts{...})", OptOut: "-", Why: "Supply options and optional groups.", Proof: "TestSelect_OptionGroups"},
	{ID: "checkbox", Area: AreaComponents, Name: "Native checkbox", Default: OptIn,
		Call: "components.Checkbox(components.CheckboxOpts{...})", OptOut: "-", Why: "Choose a field name and label.", Proof: "TestCheckbox_LabelAndState"},
	{ID: "textarea", Area: AreaComponents, Name: "Multiline text field", Default: OptIn,
		Call: "components.Textarea(components.TextareaOpts{...})", OptOut: "-", Why: "Supply the field name and initial text.", Proof: "TestTextarea_EscapedBody"},
	{ID: "alert", Area: AreaComponents, Name: "Rich status or urgent message", Default: OptIn,
		Call: "components.Alert(components.AlertOpts{...})", OptOut: "-", Why: "Supply the message as children.", Proof: "TestAlert_Announcement"},
	{ID: "split-view", Area: AreaComponents, Name: "Inbox page: list, open item and aside, one at a time on a phone", Default: OptIn,
		Call: "components.SplitView(components.SplitViewOpts{List, Main, Aside, Open})", OptOut: "-", Why: "Supply the panes; it must be the page's only content.", Proof: "TestSplitView_Panes"},
	{ID: "thread", Area: AreaComponents, Name: "Conversation of two sides with notes, days and events", Default: OptIn,
		Call: "components.ThreadView(components.Thread{Label, Lines})", OptOut: "-", Why: "Supply the lines, oldest first.", Proof: "TestThread_Sides"},
	{ID: "composer", Area: AreaComponents, Name: "Message field with channels, a separate note and slots for steps", Default: OptIn,
		Call: "components.ComposerView(components.Composer{ID, Message})", OptOut: "-", Why: "Supply the form that sends; every other part is optional.", Proof: "TestComposer_PlainForm"},
	{ID: "sheet", Area: AreaComponents, Name: "Menu at its control, a bottom sheet on a phone", Default: OptIn,
		Call: "components.Sheet(components.SheetOpts{ID, Title, Close}) opened by components.Pick or components.SheetTarget", OptOut: "-", Why: "Supply the choices as children.", Proof: "TestSheet_NativePopover"},
	{ID: "tabsnav", Area: AreaComponents, Name: "Page navigation links", Default: OptIn,
		Call: "components.TabsNav(components.TabsNavOpts{...})", OptOut: "-", Why: "Supply a landmark label and destinations.", Proof: "TestTabsNav_PageLinks"},
	{ID: "role-gating", Area: AreaAccess, Name: "Role-gated resources, pages and actions", Default: OptIn,
		Call: "Resource.RequiredRole / PageSpec.RequiredRole / SettingsPage.RequiredRole with a RoleAuthenticator", OptOut: "-",
		Why: "Changes who can open what; the roles are the consumer's. Fails closed (panic at setup) without a RoleAuthenticator."},
	{ID: "tenant-scope", Area: AreaAccess, Name: "Tenant scoping of a resource's rows", Default: OptIn,
		Call: "Config.Resolver / TenantAuthorizer, Resource.Scope", OptOut: "-",
		Why: "Scope is the consumer's column; an unscoped default could expose another tenant's rows."},
	{ID: "mcp", Area: AreaIntegrations, Name: "Resources as MCP tools", Default: OptIn,
		Call: "mcp.Run(...)", OptOut: "-", Why: "Exposes data to agents: a deliberate decision with its own auth."},
	{ID: "semantic-search", Area: AreaIntegrations, Name: "Semantic (pgvector) search", Default: OptIn,
		Call: "semantic.New(...)", OptOut: "-", Why: "Needs pgvector and an embedder."},
	{ID: "breadcrumbs", Area: AreaNotBuilt, Name: "Breadcrumbs", Default: NotBuilt, Call: "-", OptOut: "-",
		Why: "Recommend: build, default ON with an opt-out (pure presentation, no data). Filament and Django admin ship it on."},
	{ID: "global-search", Area: AreaNotBuilt, Name: "Global search / command palette", Default: NotBuilt, Call: "-", OptOut: "-",
		Why: "Recommend: build; on for a resource that declares what is searchable, never unscoped across tenants. Filament and Nova ship global search on."},
	{ID: "audit-log", Area: AreaNotBuilt, Name: "Audit log of writes", Default: NotBuilt, Call: "-", OptOut: "-",
		Why: "Recommend: a Writer hook plus a consumer-supplied store, opt-in until a store exists (needs a table and a PII policy). Django admin keeps a LogEntry per change by default."},
	{ID: "health", Area: AreaNotBuilt, Name: "Health page", Default: NotBuilt, Call: "-", OptOut: "-",
		Why: "Recommend: leave to the consumer's own /healthz; the mature panels surveyed ship no default health page."},
}

// Markdown renders CAPABILITIES.md. It is deterministic; the drift test compares
// it byte for byte with the committed file.
func Markdown() string {
	var b strings.Builder
	b.WriteString("<!-- GENERATED by `go run ./capabilities/cmd/gen`; edit capabilities/capabilities.go, not this file. -->\n\n")
	b.WriteString("# go-panel capabilities\n\n")
	b.WriteString("Read this before building a page in a consumer. **on** = works with no call from you; **opt-in** = the exact call is in the table; **not built** = does not exist yet, do not hand-roll it downstream (add it here). The reasoning behind each default is [ADR-006](docs/adr/ADR-006-default-on.md); the component catalogue is the README's, and the design system is [DESIGN.md](DESIGN.md).\n\n")
	for _, area := range Areas {
		var rows []Feature
		for _, f := range Features {
			if f.Area == area {
				rows = append(rows, f)
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", area)
		b.WriteString("| Capability | Default | Call or field | Opt out | Notes | Proof |\n|---|---|---|---|---|---|\n")
		for _, f := range rows {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", f.Name, f.Default, code(f.Call), code(f.OptOut), cell(f.Why), code(f.Proof))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func code(s string) string {
	if s == "" || s == "-" {
		return "-"
	}
	return "`" + strings.ReplaceAll(s, "|", "\\|") + "`"
}

func cell(s string) string {
	if s == "" {
		return "-"
	}
	return strings.ReplaceAll(s, "|", "\\|")
}
