package shell_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/i18n"
	"github.com/anatolykoptev/go-panel/shell"
)

var barRE = regexp.MustCompile(`(?s)<nav class="gp-bar".*?</nav>`)

func barItem(id string, active bool, badge string) shell.NavItem {
	return shell.NavItem{
		ID: id, Label: "Long " + id, URL: "/admin/" + id, Active: active,
		Badge: func(context.Context) string { return badge },
		Bar:   &shell.NavBar{Label: id, Icon: components.IconChat},
	}
}

// A panel that sets no Bar renders no bar, and the viewport it always had.
// Falsification: drop the len(items) guard in phoneBar, or the one in viewport.
func TestPhoneBar_OffByDefault(t *testing.T) {
	html := renderLayout(t, context.Background(), []shell.NavItem{{ID: "a", Label: "A", URL: "/admin/a"}})
	if strings.Contains(html, "gp-bar") {
		t.Error("a bar is drawn with no NavItem.Bar set")
	}
	if !strings.Contains(html, `content="width=device-width, initial-scale=1"`) {
		t.Error("the viewport changed for a panel without a bar")
	}
}

// Every entry is a plain link with an icon, its short label and the sidebar's own
// count; the current one is marked. Falsification: drop any of them in phoneBar.
func TestPhoneBar_LinksIconLabelCount(t *testing.T) {
	nav := []shell.NavItem{barItem("chats", true, "7"), {ID: "side", Label: "Side", URL: "/admin/side"}, barItem("people", false, "")}
	ctx := i18n.With(context.Background(), i18n.Russian())
	html := renderLayout(t, ctx, nav)
	bar := barRE.FindString(html)
	if got := strings.Count(bar, "<a "); got != 2 {
		t.Fatalf("bar has %d links, want 2: %s", got, bar)
	}
	first, second, _ := strings.Cut(bar, "</a>")
	for _, want := range []string{`aria-label="Основные разделы"`, `href="/admin/chats"`, `aria-current="page"`, `class="gp-icon"`, "<span>chats</span>", `<b data-gp-count="chats">7</b>`} {
		if !strings.Contains(first, want) {
			t.Errorf("first entry lacks %s: %s", want, first)
		}
	}
	if !strings.Contains(second, `<b data-gp-count="people"></b>`) {
		t.Errorf("an empty count is no empty element, which the stylesheet hides: %s", second)
	}
	for _, no := range []string{"aria-current", "Side"} {
		if strings.Contains(second, no) {
			t.Errorf("second entry has %s: %s", no, second)
		}
	}
	if !strings.Contains(html, "viewport-fit=cover") {
		t.Error("the safe area is unknown to the page without viewport-fit=cover")
	}
}

// Falsification: drop the MaxBarItems bound in barItems.
func TestPhoneBar_AtMostFive(t *testing.T) {
	var nav []shell.NavItem
	for i := range 7 {
		nav = append(nav, barItem(fmt.Sprint("p", i), false, ""))
	}
	bar := barRE.FindString(renderLayout(t, context.Background(), nav))
	if got := strings.Count(bar, "<a "); got != 5 || strings.Contains(bar, "p5") {
		t.Errorf("bar has %d links, want the first 5: %s", got, bar)
	}
}

// The drawer goes only when an entry says its page replaces it: otherwise sign-out
// would be out of reach on a phone. Falsification: set data-menu always.
func TestPhoneBar_MenuIsDeclared(t *testing.T) {
	it := barItem("more", false, "")
	if strings.Contains(renderLayout(t, context.Background(), []shell.NavItem{it}), "data-menu") {
		t.Error("the drawer is replaced without NavBar.Menu")
	}
	it.Bar.Menu = true
	if !strings.Contains(renderLayout(t, context.Background(), []shell.NavItem{it}), "data-menu") {
		t.Error("NavBar.Menu does not reach the page")
	}
}

// The bar and an open conversation, or the client's own steps in it, share the
// bottom edge, so every rule that shows the bar must carry both exceptions.
// Falsification: drop either from the rule that displays .gp-bar.
func TestPhoneBar_LeavesTheEdgeToAConversation(t *testing.T) {
	css, err := os.ReadFile("internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	const guard = ":not(:has(.gp-split[data-open],[data-gp-fullscreen]))"
	shown := regexp.MustCompile(`([^{}\n]*\.gp-bar)\{[^}]*display:flex`).FindAllStringSubmatch(string(css), -1)
	if len(shown) != 1 || !strings.Contains(shown[0][1], guard) {
		t.Errorf("rules that show the bar = %q, want one with %s", shown, guard)
	}
}

// One entry, one drawing: the sidebar shows the bar's icon in place of the text
// one. Falsification: drop the Bar branch in navLink.
func TestPhoneBar_SidebarDrawsTheSameIcon(t *testing.T) {
	it := barItem("chats", false, "")
	it.Icon = "TEXTICON"
	html := renderLayout(t, context.Background(), []shell.NavItem{it})
	_, icon, _ := strings.Cut(html, `<span class="sidebar-icon">`)
	icon, _, _ = strings.Cut(icon, "</span>")
	if !strings.Contains(icon, `class="gp-icon"`) || strings.Contains(html, "TEXTICON") {
		t.Errorf("sidebar icon = %s", icon)
	}
}

// TestSheetCSS_SeenFromAnotherPane: on a phone the open aside hides the main pane,
// and a sheet that stands there would open unseen.
//
// Falsification: drop visibility:visible from the rule of an open .gp-sheet.
func TestSheetCSS_SeenFromAnotherPane(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	_, rule, _ := strings.Cut(css, ".gp-sheet:is(:popover-open,[open]){")
	rule, _, _ = strings.Cut(rule, "}")
	if !strings.Contains(rule, "visibility:visible") {
		t.Errorf("an open sheet inherits the hidden pane: %q", rule)
	}
}

// A side view uses the customer's grid cell. Reverting either visibility
// rule would leave the phone blank or put the conversation over its form.
func TestSheetCSS_AsideUsesOnePane(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	// Plain panes keep their native text, including after a form reset.
	const formPane = ".gp-sheet[data-gp-pane][data-gp-form]"
	if js := staticGet(t, "/admin.js").Body.String(); !strings.Contains(js, "'"+formPane+" '+fieldControl") {
		t.Error("script and style must scope sheet readouts to form panes")
	}
	const view = ">[data-gp-pane]:not([hidden])"
	const active = ".gp-split-aside:has(" + view + ")"
	for _, want := range []string{
		active + "{visibility:visible",
		active + ">:not([data-gp-pane]){display:none}",
		":has(>.gp-split-aside" + view + ")>.gp-split-main{visibility:hidden}",
		".gp-split-panes:has(>.gp-split-aside>[data-gp-pane][data-gp-form]:not([hidden]))>.gp-split-main [data-gp-opens][data-gp-when-idle]{display:none}",
		":is(" + formPane + ",.gp-split-aside .gp-form[data-gp-fields]:where(form)){",
		".field:has(>[aria-invalid=true])",
		".field:focus-within",
		".field>[data-gp-readout]",
		".field>[data-gp-readout][data-gp-blank]{color:var(--text-secondary)}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("the page is missing %s", want)
		}
	}
	// Both directions of travel must honour reduced motion.
	// A short transition on inherited visibility still leaves descendants
	// clickable for a frame per level after Back.
	reduced := regexp.MustCompile(`@media\s*\(prefers-reduced-motion:reduce\)\s*\{\s*\.gp-split-panes \*\{transition-property:none\}`)
	if !reduced.MatchString(css) {
		t.Error("reduced motion must hide inactive pane actions immediately")
	}
	for _, name := range []string{"gp-view-in", "gp-view-out"} {
		guarded := regexp.MustCompile(`@media\s*\(prefers-reduced-motion:no-preference\)\s*\{(?:[^{}]|\{[^{}]*\})*\{[^{}]*animation:` + name + `\b`)
		if !guarded.MatchString(css) || strings.Count(css, "animation:"+name) != 1 {
			t.Errorf("%s must run only when motion is allowed", name)
		}
	}
}

// Show exactly one date, even with a skin that sets the input color after gp.css.
func TestLayout_LocalTime(t *testing.T) {
	flat := strings.Join(strings.Fields(pageCSS(t, renderLayout(t, context.Background(), nil))), " ")
	for _, want := range []string{
		"padding-inline:var(--gp-local-time-inset)",
		":root .gp-local-time:has(>input[type=datetime-local][data-gp-empty]){",
		">input:is(:disabled,[readonly])+[data-gp-readout]{color:var(--text-secondary)}",
		".gp-local-time>[data-gp-readout]{ display:none;",
		"@media not (forced-colors:active){ &:not(:focus-within)>input:has(+[data-gp-readout]){color:transparent} &:not(:focus-within)>[data-gp-readout]{display:block} }",
		">input:disabled{color:GrayText}",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("missing local date rule %s", want)
		}
	}
}

// TestSheetCSS_TallForm: a form longer than the window scrolls inside the sheet, on a
// wide screen and on a phone, and its foot stays at the edge, clear of the focused field.
//
// Falsification: max-height:none in the wide sheet, or drop sticky from the foot.
func TestSheetCSS_TallForm(t *testing.T) {
	css := pageCSS(t, renderLayout(t, context.Background(), nil))
	const sheet = ".gp-sheet[data-gp-form]"
	const sheetFields = ":is(.gp-sheet[data-gp-form],.gp-form[data-gp-fields]:where(.gp-split-aside form))"
	for _, want := range []string{
		"max-height:calc(100dvh - 2rem);",
		sheet + "{bottom:var(--gp-kb,0px);max-height:calc(92dvh - var(--gp-kb,0px))}",
		sheetFields + " .gp-form-foot{position:sticky;bottom:0;",
		sheet + ":has(.gp-form-foot){padding-bottom:0;scroll-padding:4rem 0}",
		sheet + ":has(.gp-form-foot),\n" +
			".gp-split-aside>.gp-pane-body:has(form.gp-form[data-gp-fields] .gp-form-foot),\n" +
			".gp-split-aside>.gp-sheet[data-gp-pane]:not([data-gp-form]):has(form.gp-form[data-gp-fields] .gp-form-foot){scroll-padding-bottom:9.5rem}",
		sheet + ":has(.gp-form-foot>[data-gp-unsent]){scroll-padding-bottom:16rem}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("gp.css lacks %q", want)
		}
	}
}
