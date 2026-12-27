package shell_test

import (
	"bytes"
	"context"
	"flag"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/shell"
)

var update = flag.Bool("update", false, "update golden test files")

// renderLayout is a test helper that renders Layout with the given context and
// nav slice, returning the full HTML string. Used by all sidebar tests.
func renderLayout(t *testing.T, ctx context.Context, nav []shell.NavItem) string {
	t.Helper()
	var b bytes.Buffer
	empty := templ.ComponentFunc(func(_ context.Context, _ io.Writer) error { return nil })
	if err := shell.Layout("T", nav, empty).Render(ctx, &b); err != nil {
		t.Fatalf("render: %v", err)
	}
	return b.String()
}

// TestCollapsedCSSExists confirms the .sidebar.collapsed CSS rule is present
// in the rendered layout.
// Falsification: remove the .sidebar.collapsed block from css/gp.css →
// this test fails with "no .sidebar.collapsed CSS rule rendered".
func TestCollapsedCSSExists(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar.collapsed") {
		t.Fatal("inert-collapse bug: no .sidebar.collapsed CSS rule rendered")
	}
}

// TestCollapsedClassSSR confirms the SSR-rendered aside carries class="sidebar collapsed"
// when ChromeFromContext reports Collapsed=true.
// Falsification: remove the templ.KV call in layout.templ → class stays "sidebar".
func TestCollapsedClassSSR(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Collapsed: true})
	html := renderLayout(t, ctx, nil)
	if !strings.Contains(html, `class="sidebar collapsed"`) {
		t.Fatal("collapsed chrome state not SSR-rendered as class (FOUC not killed)")
	}
}

// TestExpandedClassSSR confirms that with Collapsed=false, the aside does NOT
// get the collapsed class (baseline behavior is preserved).
func TestExpandedClassSSR(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Collapsed: false})
	html := renderLayout(t, ctx, nil)
	if strings.Contains(html, `class="sidebar collapsed"`) {
		t.Fatal("expanded sidebar must not carry .collapsed class")
	}
	if !strings.Contains(html, `class="sidebar"`) {
		t.Fatal("expanded aside missing expected class=\"sidebar\"")
	}
}

// TestActiveItemAriaCurrent confirms the active nav anchor carries aria-current="page".
// Falsification: remove `if item.Active { aria-current="page" }` from layout.templ →
// this test fails.
func TestActiveItemAriaCurrent(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x", Active: true}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `aria-current="page"`) {
		t.Fatal("active nav item missing aria-current")
	}
}

// TestInactiveItemNoAriaCurrent confirms an inactive nav item does NOT get
// aria-current (backward-compat).
func TestInactiveItemNoAriaCurrent(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x", Active: false}}
	html := renderLayout(t, context.Background(), nav)
	if strings.Contains(html, `aria-current`) {
		t.Fatal("inactive nav item must not have aria-current")
	}
}

// TestBadgeRenders confirms a non-nil Badge closure produces a .sidebar-count pill element.
// Falsification: remove the badge render block from layout.templ →
// the span element with sidebar-count is absent.
func TestBadgeRenders(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x",
		Badge: func(context.Context) string { return "12" }}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `<span class="sidebar-count" data-gp-count="x">12</span>`) {
		t.Fatal("badge closure not rendered as .sidebar-count pill element")
	}
}

// TestBadgeEmptyStringNoPill confirms a Badge closure returning "" shows no pill: its
// element stays empty, for NavCount to fill, and the stylesheet hides an empty one.
// Falsification: print a space beside the text, or drop [data-gp-count]:empty from gp.css.
func TestBadgeEmptyStringNoPill(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x",
		Badge: func(context.Context) string { return "" }}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `<span class="sidebar-count" data-gp-count="x"></span>`) {
		t.Fatal("empty Badge string must render an empty element")
	}
	css, err := os.ReadFile("internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\[data-gp-count\]:empty\s*\{\s*display:\s*none`).Match(css) {
		t.Fatal("an empty badge is not hidden")
	}
}

// TestNavCount_ReachesEveryMenu: the answer of a refresh names the menu item by its ID,
// and the sidebar and the phone bar both carry that ID.
// Falsification: drop data-gp-count from navLink or phoneBar, or the quotes in NavCount.
func TestNavCount_ReachesEveryMenu(t *testing.T) {
	var b bytes.Buffer
	if err := shell.NavCount("chats", "8<").Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	if got, want := html.UnescapeString(b.String()), `<span hx-swap-oob="innerHTML:[data-gp-count="chats"]">8<</span>`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if !strings.Contains(b.String(), "8&lt;") {
		t.Error("the text is not escaped")
	}
	page := renderLayout(t, context.Background(), []shell.NavItem{barItem("chats", true, "7")})
	if n := strings.Count(page, `data-gp-count="chats"`); n != 2 {
		t.Errorf("%d menus carry the count's name, want the sidebar and the bar", n)
	}
}

// TestBadgeNilNoPill confirms a nil Badge (zero value) produces no .sidebar-count element.
// This is the primary backward-compat test: existing callers with no Badge field set
// must see identical render output.
// Falsification: call item.Badge(ctx) unconditionally (nil dereference panic, or
// panic-recover turns it into empty string → still no pill, but test catches the panic).
func TestBadgeNilNoPill(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x"}}
	if strings.Contains(renderLayout(t, context.Background(), nav), `<span class="sidebar-count"`) {
		t.Fatal("nil Badge must render no pill (backward-compat)")
	}
}

// TestNoDataPm7SidebarOnAside is a fitness check: the shell <aside> must NOT
// carry data-pm7-sidebar, which would auto-instantiate PM7Sidebar and create
// dual state-machine authority over the sidebar (Decision 1, plan §Decision1).
// Falsification: add data-pm7-sidebar to the <aside> in layout.templ → FAIL.
func TestNoDataPm7SidebarOnAside(t *testing.T) {
	html := renderLayout(t, context.Background(), nil)
	if strings.Contains(html, "data-pm7-sidebar") {
		t.Fatal("fitness violation: aside carries data-pm7-sidebar (PM7Sidebar dual-authority, Decision 1)")
	}
}

// TestZeroValueNavItemBackwardCompat confirms that a NavItem with only the
// required ID/Label/URL fields (Badge=nil, Active=false, Group="", Icon="")
// renders identically to pre-Badge behavior: label present, no pill, no aria-current.
// Falsification: make Badge run even when nil → panic or spurious pill.
func TestZeroValueNavItemBackwardCompat(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x"}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, ">X<") {
		t.Fatal("nav item label missing (backward-compat regression)")
	}
	if strings.Contains(html, `<span class="sidebar-count"`) {
		t.Fatal("zero-value Badge produced a pill element (backward-compat regression)")
	}
	if strings.Contains(html, "aria-current") {
		t.Fatal("inactive zero-value item has aria-current (backward-compat regression)")
	}
}

// TestCachedBadgeDeduplicates confirms CachedBadge calls the underlying fn only
// once within the TTL window regardless of how many renders occur.
// Falsification: remove the expires check in CachedBadge → count > 1.
func TestCachedBadgeDeduplicates(t *testing.T) {
	var count int
	fn := shell.CachedBadge(5*time.Second, func(_ context.Context) string {
		count++
		return "42"
	})

	// Call three times within the TTL.
	for i := 0; i < 3; i++ {
		result := fn(context.Background())
		if result != "42" {
			t.Fatalf("call %d: expected '42', got %q", i+1, result)
		}
	}
	if count != 1 {
		t.Fatalf("expected fn called once within TTL, got %d calls", count)
	}
}

// ── Tooltip tests (Task 2.2) ──────────────────────────────────────────────

// TestTooltipAriaLabelAlways confirms that every sidebar link carries
// aria-label set to tooltipOf(item) (Tooltip when set, Label as fallback),
// regardless of collapsed/expanded state.
// Falsification: remove aria-label emission from layout.templ → FAIL.
func TestTooltipAriaLabelAlways(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "Items", Icon: "🗂", URL: "/admin/x",
		Tooltip: "Items overview"}}
	for _, collapsed := range []bool{false, true} {
		ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Collapsed: collapsed})
		html := renderLayout(t, ctx, nav)
		if !strings.Contains(html, `aria-label="Items overview"`) {
			t.Fatalf("collapsed=%v: sidebar link must carry aria-label=Tooltip value", collapsed)
		}
	}
}

// TestTooltipFallbackToLabel confirms that when NavItem.Tooltip is empty,
// aria-label falls back to Label.
// Falsification: hard-code aria-label="" → FAIL; remove fallback → FAIL.
func TestTooltipFallbackToLabel(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "Items", Icon: "🗂", URL: "/admin/x"}}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Collapsed: true})
	html := renderLayout(t, ctx, nav)
	if !strings.Contains(html, `aria-label="Items"`) {
		t.Fatal("empty Tooltip must fall back to Label for aria-label")
	}
}

// TestTooltipSpanPresent confirms every sidebar link always carries a
// span.sidebar-tooltip element containing tooltipOf(item); CSS controls
// visibility (hidden in expanded, shown on hover in collapsed).
// Falsification: remove the span.sidebar-tooltip from layout.templ → FAIL.
func TestTooltipSpanPresent(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "Items", Icon: "🗂", URL: "/admin/x",
		Tooltip: "Items overview"}}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Collapsed: true})
	html := renderLayout(t, ctx, nav)
	if !strings.Contains(html, `class="sidebar-tooltip"`) {
		t.Fatal("sidebar link must carry span.sidebar-tooltip")
	}
	if !strings.Contains(html, ">Items overview<") {
		t.Fatal("span.sidebar-tooltip must contain the tooltip text")
	}
}

// TestTooltipCSSHiddenByDefault confirms the rendered CSS hides .sidebar-tooltip
// by default (expanded mode — tooltip invisible when sidebar is open).
// Falsification: remove .sidebar-tooltip{display:none} from css/gp.css → FAIL.
func TestTooltipCSSHiddenByDefault(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar-tooltip{display:none}") {
		t.Fatal("CSS must hide .sidebar-tooltip by default (expanded mode wayfinding off)")
	}
}

// TestTooltipCSSShowOnCollapsedHover confirms the CSS reveals .sidebar-tooltip
// on hover in collapsed mode — pure CSS, CSP-clean, no JS required.
// Falsification: remove the hover rule from css/gp.css → FAIL.
func TestTooltipCSSShowOnCollapsedHover(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar.collapsed .sidebar-item:hover .sidebar-tooltip") {
		t.Fatal("CSS must reveal .sidebar-tooltip on hover when sidebar is collapsed")
	}
}

// TestTooltipCSSFixedPositioning confirms the tooltip CSS uses position:fixed
// (not position:absolute) to escape the .sidebar{overflow:hidden} clip context.
// position:absolute is confined to the containing block and clipped by every
// overflow:hidden ancestor; position:fixed is clipped only by ancestors that
// establish a fixed-position containing block (transform/filter/perspective),
// none of which exist on .sidebar.
// Falsification: revert to position:absolute in css/gp.css → FAIL.
func TestTooltipCSSFixedPositioning(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, "position:fixed") {
		t.Fatal("tooltip CSS must use position:fixed to escape .sidebar{overflow:hidden} clip; position:absolute is always clipped")
	}
}

// TestTooltipCSSAnchorPositioning confirms the tooltip CSS uses CSS anchor
// positioning (anchor(right), anchor(top)) so each tooltip appears adjacent
// to its hovered sidebar item even though position:fixed positions relative
// to the viewport rather than the item.
// Without anchor(), all tooltips would stack at left:56px;top:0 (wrong).
// Falsification: remove anchor(right) from css/gp.css → FAIL.
func TestTooltipCSSAnchorPositioning(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, "anchor(right)") {
		t.Fatal("tooltip CSS must use CSS anchor positioning anchor(right) for horizontal placement adjacent to the hovered item")
	}
	if !strings.Contains(css, "anchor(top)") {
		t.Fatal("tooltip CSS must use CSS anchor positioning anchor(top) for vertical alignment with the hovered item")
	}
}

// TestTooltipAnchorNameOnNavItem confirms every sidebar nav link carries a CSS
// anchor-name inline style (anchor-name: --nav-<id>) enabling the tooltip to
// reference it via position-anchor, and that the .sidebar-tooltip span carries
// the matching position-anchor value.
// Falsification: remove the inline style from the <a> or <span> in layout.templ → FAIL.
func TestTooltipAnchorNameOnNavItem(t *testing.T) {
	nav := []shell.NavItem{{ID: "dash", Label: "Dashboard", URL: "/admin/dash"}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, "anchor-name: --nav-dash") {
		t.Fatal("nav item <a> must carry style=\"anchor-name: --nav-<id>\" for CSS anchor positioning")
	}
	if !strings.Contains(html, "position-anchor: --nav-dash") {
		t.Fatal("tooltip <span> must carry style=\"position-anchor: --nav-<id>\" referencing the item anchor")
	}
}

// TestLogoutTooltipWayfinding confirms the hardcoded Logout link carries both
// aria-label and a .sidebar-tooltip span with a CSS anchor-name, consistent
// with nav items.  Without this the Logout bare-arrow glyph has no collapsed-
// mode wayfinding — a gap singled out by the code-quality reviewer.
// Falsification: remove aria-label or the sidebar-tooltip span from the Logout
// link in layout.templ → FAIL.
func TestLogoutTooltipWayfinding(t *testing.T) {
	// Render with no nav so the only content is the fixed Logout link.
	html := renderLayout(t, context.Background(), nil)
	if !strings.Contains(html, `aria-label="Logout"`) {
		t.Fatal("Logout link must carry aria-label=\"Logout\" for collapsed-mode screen-reader wayfinding")
	}
	if !strings.Contains(html, "anchor-name: --nav-logout") {
		t.Fatal("Logout link must carry style=\"anchor-name: --nav-logout\" for CSS anchor positioning")
	}
	if !strings.Contains(html, `class="sidebar-tooltip"`) {
		t.Fatal("Logout link must carry span.sidebar-tooltip for collapsed-mode visual wayfinding")
	}
}

// ── End tooltip tests ─────────────────────────────────────────────────────

// ── Collapsible group tests (Phase 4) ────────────────────────────────────

// TestCollapsedGroupSSR confirms that a group whose name appears in
// ChromeState.CollapsedGroups renders with data-collapsed="true" on the
// sidebar-group div (server-side, kills the flash-of-expanded-group).
// Falsification: remove the `data-collapsed="true"` emission from layout.templ
// OR stop reading CollapsedGroups in toNavGroups → attribute absent → FAIL.
//
// Note: CSS selectors also contain [data-collapsed="true"]; we check for the
// HTML-attribute form " data-collapsed=" (space-prefixed, no bracket) to
// distinguish element attribute from CSS selector text.
func TestCollapsedGroupSSR(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Content"},
		{ID: "posts", Label: "Posts", URL: "/admin/posts"},
	}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: map[string]bool{"Content": true},
	})
	html := renderLayout(t, ctx, nav)
	// " data-collapsed=" = HTML attribute; "[data-collapsed=" = CSS selector
	if !strings.Contains(html, ` data-collapsed="true"`) {
		t.Fatal("collapsed group must render data-collapsed=\"true\" server-side (no flash)")
	}
}

// TestNonCollapsedGroupNoAttribute confirms that a group NOT in CollapsedGroups
// does NOT render data-collapsed (baseline preserved; prevents false-collapsed state).
// Falsification: always emit data-collapsed on every group → FAIL.
func TestNonCollapsedGroupNoAttribute(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Content"},
		{ID: "posts", Label: "Posts", URL: "/admin/posts"},
	}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: nil, // no groups collapsed
	})
	html := renderLayout(t, ctx, nav)
	// " data-collapsed=" = HTML attribute (CSS selector form has no leading space)
	if strings.Contains(html, ` data-collapsed=`) {
		t.Fatal("non-collapsed group must not carry data-collapsed attribute")
	}
}

// TestGroupLabelIsButton confirms the group label renders as a <button> element
// with a data-group attribute and aria-expanded for accessibility.
// Checks are split: expanded-group → aria-expanded="true"; no tight string match
// so attribute ordering doesn't fragment the test.
// Falsification: revert group label to <div> → no <button> → FAIL.
//
// Note: aria-expanded="true" is expected here because the group is not in CollapsedGroups.
func TestGroupLabelIsButton(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Settings"},
		{ID: "cfg", Label: "Config", URL: "/admin/cfg"},
	}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `<button type="button"`) {
		t.Fatal("group header must be a <button> element")
	}
	if !strings.Contains(html, `class="sidebar-group-label"`) {
		t.Fatal("group button must carry sidebar-group-label class")
	}
	if !strings.Contains(html, `data-group="Settings"`) {
		t.Fatal("group button must carry data-group attribute with the group name")
	}
	if !strings.Contains(html, `aria-expanded="true"`) {
		t.Fatal("expanded group button must carry aria-expanded=\"true\" for accessibility")
	}
}

// TestCollapsedGroupButtonAriaExpanded confirms that a SSR-collapsed group button
// carries aria-expanded="false" and an expanded group carries aria-expanded="true".
// Falsification: remove the aria-expanded attribute from layout.templ → FAIL.
func TestCollapsedGroupButtonAriaExpanded(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Content"},
		{ID: "posts", Label: "Posts", URL: "/admin/posts"},
	}
	// collapsed → aria-expanded="false"
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: map[string]bool{"Content": true},
	})
	html := renderLayout(t, ctx, nav)
	if !strings.Contains(html, `aria-expanded="false"`) {
		t.Fatal("SSR-collapsed group button must carry aria-expanded=\"false\"")
	}
	if strings.Contains(html, `aria-expanded="true"`) {
		t.Fatal("collapsed group must not carry aria-expanded=\"true\"")
	}

	// expanded (not in CollapsedGroups) → aria-expanded="true"
	ctx2 := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: nil,
	})
	html2 := renderLayout(t, ctx2, nav)
	if !strings.Contains(html2, `aria-expanded="true"`) {
		t.Fatal("expanded group button must carry aria-expanded=\"true\"")
	}
	if strings.Contains(html2, `aria-expanded="false"`) {
		t.Fatal("expanded group must not carry aria-expanded=\"false\"")
	}
}

// TestActiveGroupForcedExpanded confirms that a group containing the active nav
// item is never rendered collapsed even when present in CollapsedGroups.
// Falsification: remove the "if item.Active { out[last].Collapsed = false }" guard
// in toNavGroups → collapsed=true survives → active wayfinding hidden → FAIL.
//
// JS contract: groupsApply() in admin.js mirrors this server guard by checking
// group.querySelector('.sidebar-item.active') before applying data-collapsed from
// the sb-g cookie. Both sides MUST stay in lockstep — if only one enforces the
// invariant, a page reload or htmx:afterSwap can collapse the active group and
// hide the current-page link (this test catches the server half; smoke-test the
// JS half manually by loading a page with sb-g set to the active group's name).
func TestActiveGroupForcedExpanded(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Content"},
		{ID: "posts", Label: "Posts", URL: "/admin/posts", Active: true},
	}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: map[string]bool{"Content": true},
	})
	html := renderLayout(t, ctx, nav)
	// Group contains active item → must NOT have data-collapsed attribute
	if strings.Contains(html, ` data-collapsed=`) {
		t.Fatal("group with active item must be forced expanded even when in CollapsedGroups (active wayfinding must not be hidden)")
	}
	// aria-expanded must be "true" (expanded)
	if strings.Contains(html, `aria-expanded="false"`) {
		t.Fatal("group button containing active item must carry aria-expanded=\"true\"")
	}
}

// TestGroupItemsNested confirms that nav items belonging to a group are rendered
// inside a .sidebar-group-items container (required for CSS max-height transition).
// Falsification: remove the sidebar-group-items wrapper div from layout.templ → FAIL.
func TestGroupItemsNested(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Content"},
		{ID: "posts", Label: "Posts", URL: "/admin/posts"},
		{ID: "pages", Label: "Pages", URL: "/admin/pages"},
	}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `class="sidebar-group-items"`) {
		t.Fatal("group items must be wrapped in a .sidebar-group-items container for CSS transitions")
	}
}

// TestGroupCollapseCSSExists confirms the CSS rules for collapsed groups are
// rendered (max-height transition borrowed from pm7).
// Falsification: remove the group collapse CSS from css/gp.css → FAIL.
func TestGroupCollapseCSSExists(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar-group[data-collapsed") {
		t.Fatal("group collapse CSS rule must be present (pm7-borrowed max-height transition)")
	}
	if !strings.Contains(css, ".sidebar-group-items") {
		t.Fatal("sidebar-group-items CSS rule must be present for transition container")
	}
}

func cssBlockForSelector(t *testing.T, html, selector string) string {
	t.Helper()
	start := strings.Index(html, selector+"{")
	if start < 0 {
		t.Fatalf("CSS selector %q missing", selector)
	}
	start += len(selector) + 1
	end := strings.Index(html[start:], "}")
	if end < 0 {
		t.Fatalf("CSS selector %q has no closing brace", selector)
	}
	return html[start : start+end]
}

func cssDeclaration(t *testing.T, block, property string) string {
	t.Helper()
	for _, decl := range strings.Split(block, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if ok && strings.TrimSpace(name) == property {
			return strings.TrimSpace(value)
		}
	}
	t.Fatalf("CSS declaration %q missing in {%s}", property, block)
	return ""
}

func paddingLeftValue(t *testing.T, shorthand string) string {
	t.Helper()
	parts := strings.Fields(shorthand)
	switch len(parts) {
	case 1:
		return parts[0]
	case 2, 3:
		return parts[1]
	case 4:
		return parts[3]
	default:
		t.Fatalf("invalid padding shorthand %q", shorthand)
		return ""
	}
}

// TestOxfoundrySidebarGroupLabelAlignsWithItems confirms the oxfoundry group
// label uses the same left inset as a sidebar item, and that the skin removes
// the collapse caret (oxfoundry groups do not collapse).
// Mutation: shell/internal/assets/static/css/skins/oxfoundry*.css CSS line
// `:root[data-skin=oxfoundry] .sidebar-group-label{padding:1rem .75rem .25rem}`
// reverted to the base `.sidebar-group-label` inset -> the equality assertion goes RED.
func TestOxfoundrySidebarGroupLabelAlignsWithItems(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Skin: shell.SkinOxfoundry})
	css := pageCSS(t, renderLayout(t, ctx, nil))

	itemPadding := cssDeclaration(t, cssBlockForSelector(t, css, ":root[data-skin=oxfoundry] .sidebar-item"), "padding")
	labelPadding := cssDeclaration(t, cssBlockForSelector(t, css, ":root[data-skin=oxfoundry] .sidebar-group-label"), "padding")
	itemLeft := paddingLeftValue(t, itemPadding)
	labelLeft := paddingLeftValue(t, labelPadding)
	if labelLeft != itemLeft {
		t.Fatalf("oxfoundry sidebar group label left padding %q != sidebar item left padding %q (label padding %q, item padding %q)", labelLeft, itemLeft, labelPadding, itemPadding)
	}

	after := cssBlockForSelector(t, css, ":root[data-skin=oxfoundry] .sidebar-group-label::after")
	if got := cssDeclaration(t, after, "content"); got != "none" {
		t.Fatalf("oxfoundry sidebar group caret content = %q, want none", got)
	}
}

// TestOnlyCollapsedGroupGetsAttribute confirms that when multiple groups exist
// and only one is in CollapsedGroups, only that group carries data-collapsed.
// Falsification: apply data-collapsed to all groups → second group fails → FAIL.
func TestOnlyCollapsedGroupGetsAttribute(t *testing.T) {
	nav := []shell.NavItem{
		{Group: "Alpha"},
		{ID: "a1", Label: "A1", URL: "/admin/a1"},
		{Group: "Beta"},
		{ID: "b1", Label: "B1", URL: "/admin/b1"},
	}
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{
		CollapsedGroups: map[string]bool{"Alpha": true},
	})
	html := renderLayout(t, ctx, nav)
	// Alpha → collapsed
	if !strings.Contains(html, `data-group="Alpha"`) {
		t.Fatal("Alpha group button must be present")
	}
	// Check HTML-attribute form (space-prefixed), not CSS-selector form (bracket-prefixed)
	if !strings.Contains(html, ` data-collapsed="true"`) {
		t.Fatal("Alpha group must have data-collapsed HTML attribute")
	}
	// Beta → not collapsed; count HTML attribute occurrences only
	occurrences := strings.Count(html, ` data-collapsed="true"`)
	if occurrences != 1 {
		t.Fatalf("expected exactly one data-collapsed=\"true\" HTML attribute, got %d", occurrences)
	}
}

// ── End collapsible group tests ───────────────────────────────────────────

// ── Nested submenu tests (Phase 5) ────────────────────────────────────────

// TestChildrenRendersSidebarChildrenBlock confirms that a NavItem with two
// Children emits a .sidebar-children div containing both child labels.
// RED: production guard is `len(item.Children) > 0`; removing it renders the
// parent as a plain leaf with no .sidebar-children at all → FAIL.
func TestChildrenRendersSidebarChildrenBlock(t *testing.T) {
	nav := []shell.NavItem{{
		ID:    "tenants",
		Label: "Tenants",
		URL:   "/admin/tenants",
		Children: []shell.NavItem{
			{ID: "t1", Label: "Alpha", URL: "/admin/tenants/alpha"},
			{ID: "t2", Label: "Beta", URL: "/admin/tenants/beta"},
		},
	}}
	html := renderLayout(t, context.Background(), nav)
	if !strings.Contains(html, `class="sidebar-children"`) {
		t.Fatal("parent with Children must emit a .sidebar-children block")
	}
	if !strings.Contains(html, ">Alpha<") {
		t.Fatal("first child label 'Alpha' missing from .sidebar-children")
	}
	if !strings.Contains(html, ">Beta<") {
		t.Fatal("second child label 'Beta' missing from .sidebar-children")
	}
}

// TestLeafHasNoSidebarChildren confirms a NavItem with nil Children renders no
// .sidebar-children element (backward-compat: existing callers with no Children
// must see flat leaf output identical to pre-Phase-5 behaviour).
// RED: emitting .sidebar-children unconditionally → this test fails.
func TestLeafHasNoSidebarChildren(t *testing.T) {
	nav := []shell.NavItem{{ID: "x", Label: "X", URL: "/admin/x"}}
	html := renderLayout(t, context.Background(), nav)
	if strings.Contains(html, `class="sidebar-children"`) {
		t.Fatal("leaf item (nil Children) must not emit a .sidebar-children block (backward-compat)")
	}
}

// TestParentActiveChildAutoExpands confirms that when any child is active the
// server-side rendering carries data-has-active-child on the .sidebar-parent
// wrapper, signalling JS to keep the parent expanded regardless of the sb-s
// cookie. The parent must NOT carry data-collapsed="true" (it is always expanded).
// RED: removing the hasActiveChild server guard → data-has-active-child absent,
// JS may collapse the active-wayfinding link → FAIL.
func TestParentActiveChildAutoExpands(t *testing.T) {
	nav := []shell.NavItem{{
		ID:    "tenants",
		Label: "Tenants",
		URL:   "/admin/tenants",
		Children: []shell.NavItem{
			{ID: "t1", Label: "Alpha", URL: "/admin/tenants/alpha"},
			{ID: "t2", Label: "Beta", URL: "/admin/tenants/beta", Active: true},
		},
	}}
	html := renderLayout(t, context.Background(), nav)
	// " data-has-active-child=" = HTML attribute (space-prefix distinguishes from CSS comment text).
	if !strings.Contains(html, ` data-has-active-child="true"`) {
		t.Fatal("parent with an active child must carry data-has-active-child=\"true\" (JS guard)")
	}
	// Must NOT be collapsed server-side when a child is active.
	if strings.Contains(html, ` data-collapsed="true"`) {
		t.Fatal("parent with an active child must not be server-side collapsed")
	}
}

// TestParentWithNoActiveChildHasNoActiveChildAttr confirms that a parent whose
// children are all inactive does NOT carry data-has-active-child (baseline).
// Falsification: always emit data-has-active-child → this test fails.
func TestParentWithNoActiveChildHasNoActiveChildAttr(t *testing.T) {
	nav := []shell.NavItem{{
		ID:    "tenants",
		Label: "Tenants",
		URL:   "/admin/tenants",
		Children: []shell.NavItem{
			{ID: "t1", Label: "Alpha", URL: "/admin/tenants/alpha"},
		},
	}}
	html := renderLayout(t, context.Background(), nav)
	// " data-has-active-child" = HTML attribute (space-prefix distinguishes from CSS comment text).
	if strings.Contains(html, ` data-has-active-child`) {
		t.Fatal("parent with no active children must not carry data-has-active-child")
	}
}

// TestChildrenUseSameNavLinkMarkup confirms children carry the .sidebar-item
// class and href attributes — they render via the same navLink templ as leaves.
// RED: rendering children without navLink (e.g. bare text) → no .sidebar-item
// on children → FAIL.
func TestChildrenUseSameNavLinkMarkup(t *testing.T) {
	nav := []shell.NavItem{{
		ID:    "tenants",
		Label: "Tenants",
		URL:   "/admin/tenants",
		Children: []shell.NavItem{
			{ID: "sub", Label: "Sub", URL: "/admin/tenants/sub"},
		},
	}}
	html := renderLayout(t, context.Background(), nav)
	if strings.Count(html, `class="sidebar-item pm7-sidebar-item"`) < 2 {
		t.Fatal("child must render via navLink producing a .sidebar-item anchor (same as leaf)")
	}
	if !strings.Contains(html, `href="/admin/tenants/sub"`) {
		t.Fatal("child anchor must carry its href")
	}
}

// TestSubmenuCSSExists confirms the Phase 5 submenu CSS rules are present in
// the rendered layout (caret, children block, collapsed transition).
// RED: removing the Phase 5 block from css/gp.css → FAIL.
func TestSubmenuCSSExists(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar-children") {
		t.Fatal("Phase 5 CSS: .sidebar-children rule must be present")
	}
	if !strings.Contains(css, ".sidebar-parent") {
		t.Fatal("Phase 5 CSS: .sidebar-parent rule must be present")
	}
}

// ── End nested submenu tests ──────────────────────────────────────────────

// ── Mobile off-canvas drawer tests (Phase 6) ─────────────────────────────

// TestMobileDrawerMarkupPresent is an SSR test confirming the mobile off-canvas
// drawer markup is present in the rendered chrome:
//  1. A hamburger button (class="sidebar-mobile-toggle") for opening the drawer.
//  2. A div.sidebar-overlay backdrop for closing the drawer via click.
//
// Falsification: remove either element from layout.templ → the corresponding
// Contains check fails → FAIL.
func TestMobileDrawerMarkupPresent(t *testing.T) {
	html := renderLayout(t, context.Background(), nil)
	if !strings.Contains(html, `class="sidebar-mobile-toggle"`) {
		t.Fatal("mobile drawer: hamburger button with class sidebar-mobile-toggle must be present in SSR output")
	}
	if !strings.Contains(html, `class="sidebar-overlay"`) {
		t.Fatal("mobile drawer: div.sidebar-overlay backdrop must be present in SSR output")
	}
}

// TestMobileDrawerHamburgerAriaLabel confirms the hamburger button carries
// an aria-label for screen-reader accessibility in collapsed mobile view.
// Falsification: remove aria-label from the button in layout.templ → FAIL.
func TestMobileDrawerHamburgerAriaLabel(t *testing.T) {
	html := renderLayout(t, context.Background(), nil)
	if !strings.Contains(html, `aria-label="Open navigation"`) {
		t.Fatal("mobile hamburger must carry aria-label=\"Open navigation\" for screen-reader accessibility")
	}
}

// TestMobileDrawerCSSPresent confirms the mobile overlay and media-query CSS
// rules are rendered (pm7-borrowed, re-namespaced).
// Falsification: remove the Phase 6 CSS block from css/gp.css → FAIL.
func TestMobileDrawerCSSPresent(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	if !strings.Contains(css, ".sidebar-overlay{") {
		t.Fatal("mobile drawer CSS: .sidebar-overlay rule must be present")
	}
	if !strings.Contains(css, "@media(max-width:767px)") {
		t.Fatal("mobile drawer CSS: @media(max-width:767px) responsive rule must be present")
	}
	if !strings.Contains(css, ".sidebar--open{") {
		t.Fatal("mobile drawer CSS: .sidebar--open rule must be present")
	}
}

// TestKPIStripPhoneGridCSS confirms the narrow-phone KPI strip wraps into a
// two-column grid with 1px rules instead of remaining a horizontal scroller.
// Mutation: shell/internal/assets/static/css/gp.css CSS line
// `.kpi-strip{display:grid;grid-template-columns:1fr 1fr;overflow:hidden;scroll-snap-type:none}`
// reverted to horizontal scrolling inside @media(max-width:640px) -> RED.
func TestKPIStripPhoneGridCSS(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	media := "@media(max-width:640px){"
	start := strings.Index(css, media)
	if start < 0 {
		t.Fatal("phone CSS: @media(max-width:640px) rule must be present")
	}
	phoneCSS := css[start:]
	for _, want := range []string{
		".kpi-strip{display:grid;grid-template-columns:1fr 1fr;overflow:hidden;scroll-snap-type:none}",
		".kpi-cell{border-left:0}",
		".kpi-cell:nth-child(even){border-left:1px solid var(--border-subtle)}",
		".kpi-cell:nth-child(n+3){border-top:1px solid var(--border-subtle)}",
	} {
		if !strings.Contains(phoneCSS, want) {
			t.Errorf("phone KPI grid CSS missing %q", want)
		}
	}
}

// TestMobileDrawerNoDataPm7Sidebar is a fitness check confirming the mobile
// drawer does NOT use data-pm7-sidebar (would create dual state-machine authority
// per Decision 1; the existing fitness test covers the <aside>, this covers
// the overlay and toggle too).
// Falsification: add data-pm7-sidebar anywhere in the mobile drawer markup → FAIL.
func TestMobileDrawerNoDataPm7Sidebar(t *testing.T) {
	html := renderLayout(t, context.Background(), nil)
	if strings.Contains(html, "data-pm7-sidebar") {
		t.Fatal("fitness: mobile drawer markup must not introduce data-pm7-sidebar (PM7Sidebar dual-authority, Decision 1)")
	}
}

// ── End mobile off-canvas drawer tests ───────────────────────────────────

// ── Theme class totality tests (Fix 2) ────────────────────────────────────

// TestThemeClass_UnrecognisedViaContextWithChrome verifies F2b: an
// unrecognised theme value arriving through shell.ContextWithChrome DIRECTLY
// (bypassing the cookie path and chromeStateFrom entirely) renders
// <html class="dark">, not the raw value or light.
//
// This is the critical falsification: today's code (pre-fix themeClass that
// returns input verbatim) would render class="purple" here, which matches
// neither :root.dark nor :root.light, falling through to the bare :root
// LIGHT palette — the exact opposite of the documented "unrecognised = dark"
// guarantee. After Fix 2 (total themeClass), it renders dark.
//
// Falsification (F2b): in shell/chrome_state.go, revert themeClass to:
//
//	func themeClass(theme string) string {
//	    if theme == "" { return ThemeDark }
//	    return theme
//	}
//
// F2b → RED (class="purple" not class="dark").
func TestThemeClass_UnrecognisedViaContextWithChrome(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Theme: "purple"})
	html := renderLayout(t, ctx, nil)
	if !strings.Contains(html, `<html lang="en" class="dark">`) {
		t.Fatalf("unrecognised theme via ContextWithChrome must render class=\"dark\" (total themeClass); got HTML head:\n%s", html[:200])
	}
}

// TestThemeClass_RecognisedLightViaContextWithChrome confirms the positive
// case: ThemeLight via direct ContextWithChrome renders class="light".
func TestThemeClass_RecognisedLightViaContextWithChrome(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Theme: shell.ThemeLight})
	html := renderLayout(t, ctx, nil)
	if !strings.Contains(html, `<html lang="en" class="light">`) {
		t.Fatal("ThemeLight via ContextWithChrome must render class=\"light\"")
	}
}

// ── End theme class totality tests ────────────────────────────────────────

// TestChrome_ZeroFields_GoldenStable locks the HTML output produced when
// Layout receives a zero ChromeState (Collapsed=false, CollapsedGroups=nil,
// Profile=zero).  This is the baseline every subsequent Phase must not break.
//
// Run with -update to regenerate the golden file after an intentional change.
//
// Falsification: revert ChromeFromContext(ctx).Collapsed back to
// SidebarFromContext(ctx).Collapsed in layout_templ.go → compile error (symbol
// gone) → test fails to build.  Alternatively, removing the chromeCtxKey lookup
// so ChromeFromContext always returns zero means the Collapsed=true test above
// also fails (see TestCollapsedClassSSR).
func TestChrome_ZeroFields_GoldenStable(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{})
	got := normHash(renderLayout(t, ctx, nil))

	goldenPath := filepath.Join("testdata", "chrome_zero_golden.html")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatalf("mkdir testdata: %v", err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("golden file missing; regenerate with: go test ./shell/ -update\n%v", err)
	}
	if string(want) != got {
		t.Fatalf("rendered HTML differs from golden %s\nRefresh with: go test ./shell/ -update", goldenPath)
	}
}

// TestKPIValueScalesToItsCell confirms a KPI value is sized from its own cell, so four cells in a
// half-width card do not print "17 of 30" over the next cell (OxAnswer company cards, 2026-12-05).
// Mutation: a fixed font-size on `:root[data-skin=oxfoundry] .kpi-value` or on `.kpi-value`, or
// dropping `container-type:inline-size` from `.kpi-strip` -> FAIL.
func TestKPIValueScalesToItsCell(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Skin: shell.SkinOxfoundry})
	css := pageCSS(t, renderLayout(t, ctx, nil))
	if got := cssDeclaration(t, cssBlockForSelector(t, css, ".kpi-strip"), "container-type"); got != "inline-size" {
		t.Fatalf(".kpi-strip container-type = %q, want inline-size (values size from the strip's width)", got)
	}
	for _, sel := range []string{".kpi-value", ":root[data-skin=oxfoundry] .kpi-value"} {
		size := ""
		for rest := css; ; {
			i := strings.Index(rest, sel+"{")
			if i < 0 {
				break
			}
			rest = rest[i+len(sel)+1:]
			block, _, _ := strings.Cut(rest, "}")
			if strings.Contains(block, "font-size:") {
				size = cssDeclaration(t, block, "font-size") // the last rule with a size wins in the cascade
			}
		}
		if !strings.HasPrefix(size, "clamp(") || !strings.Contains(size, "cqi") {
			t.Fatalf("%s font-size = %q, want a clamp() on the cell's width (cqi)", sel, size)
		}
	}
}
