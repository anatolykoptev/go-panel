package resource_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// TestInbox_ContrastAA: every text of the inbox parts on the surface it lies on, in
// every skin and theme. The pairs are read off css/gp.css; a tinted surface needs its
// own text token, because the muted grey that is fine on a white pane is not on a tint.
//
// Falsification: set .gp-inbox a[aria-current] small back to --text-muted and the pair
// below with it, or set --text-on-soft to --text-muted in the dark block -> RED.
func TestInbox_ContrastAA(t *testing.T) {
	pairs := []struct{ what, fg, bg string }{
		{"time in our message, quiet lines of the open row", "--text-on-soft", "--brand-soft"},
		{"our message, the open row", "--text-primary", "--brand-soft"},
		{"how long the open row waits", "--warning", "--brand-soft"},
		{"soft button, chosen chip", "--brand-text", "--brand-soft"},
		{"their message", "--text-primary", "--bg-elevated"},
		{"time in their message", "--text-secondary", "--bg-elevated"},
		{"link in their message", "--brand-text", "--bg-elevated"},
		{"note", "--text-primary", "--warning-bg"},
		{"time in a note", "--text-secondary", "--warning-bg"},
		{"empty note field", "--text-muted", "--warning-bg"},
		{"chosen note chip", "--warning", "--warning-bg"},
		{"message that did not leave", "--text-primary", "--negative-bg"},
		{"its time", "--text-secondary", "--negative-bg"},
		{"its state", "--negative", "--bg-raised"},
		{"how long somebody waits", "--warning", "--bg-raised"},
		{"events, days, previews", "--text-muted", "--bg-raised"},
		{"quiet control", "--brand-text", "--bg-raised"},
		{"phone aside: heads of its groups", "--text-secondary", "--bg-base"},
		{"phone aside and sheet: links", "--brand-text", "--bg-base"},
		{"phone aside: how long they wait", "--warning", "--bg-base"},
		{"phone channel sheet: why a channel is off", "--text-muted", "--bg-base"},
	}
	for name, tokens := range combos(t) {
		for _, p := range pairs {
			fg, bg := mustHex(t, name, tokens, "var("+p.fg+")"), mustHex(t, name, tokens, "var("+p.bg+")")
			if r := wcagContrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s: %s: %s %s on %s %s = %.2f:1 < 4.5", name, p.what, p.fg, fg, p.bg, bg, r)
			}
		}
	}
}

// TestInbox_PanesByOwnWidth: the split view counts its own width, one pane until two
// fit and two until three do, and a skin's tile never frames a phone's pane.
//
// Falsification: turn a @container query into @media, move a width, or drop :root
// from the phone's .gp-split-panes rule (the skins' tile then outranks it).
func TestInbox_PanesByOwnWidth(t *testing.T) {
	css := renderedStyles(t)
	for _, want := range []string{
		".gp-split{container:gp-split/size;",
		"@container gp-split (width<44rem){",
		"@container gp-split (width<62rem){",
		"@container gp-split (min-width:44rem){",
		"@container gp-split (min-width:62rem){",
		":root .app .gp-split .gp-split-panes{border:0;border-radius:0;box-shadow:none}",
		".gp-split[data-open] .gp-split-list{display:none}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %s", want)
		}
	}
	// The aside opens for its own fragment and for a section in it.
	if !regexp.MustCompile(`\.gp-split-aside:is\(:target,:has\(:target\)\)\{visibility:visible\}`).MatchString(css) {
		t.Error("a link to a section of the folded aside does not open it")
	}
}

// TestInbox_LowOrNarrow: in a low window the button that sends stays in reach, on a
// phone nothing is cut, and Tab reaches the row of the composer that waits.
//
// Falsification: put back any of the rules named in a message.
func TestInbox_LowOrNarrow(t *testing.T) {
	css := cssText(t, "css/gp.css")
	rule := func(selector string) string {
		t.Helper()
		m := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(selector) + `\{([^}]*)\}`).FindStringSubmatch(css)
		if m == nil {
			t.Fatalf("no rule for %s", selector)
		}
		return m[1]
	}
	if !strings.Contains(css, "@container gp-split (width<44rem) or (height<30rem){\n\t.gp-composer{") {
		t.Error("a low pane does not get the compact composer")
	}
	for _, c := range []struct{ selector, want, why string }{
		{".gp-composer", "min-height:0;", "the composer cannot shrink"},
		{".gp-composer", "overflow-y:auto", "the composer does not scroll"},
		{".gp-composer", "flex-direction:column-reverse", "a composer that scrolls opens at its top, without its button"},
		{".gp-thread", "min-height:2.5rem", "the thread can vanish"},
		{".gp-thread-lines", "overflow-wrap:anywhere", "a long name scrolls the thread sideways"},
		{".gp-line-by strong:not(:empty):has(+span)::after", `content:"\a0·"`, "a name that wraps leaves the dot at the start of a line"},
		{".gp-form-field>.gp-quiet", "margin-left:-.625rem", "the words of a quiet link stand right of the fields"},
		{".gp-line-by em", "display:block", "a warning breaks in its middle, or leaves a dot before it at the end of a line"},
		{".gp-line-by em", "color:var(--warning)", "a warning looks like the channel"},
		{".gp-composer-who", "max-width:50%", "a long receiver pushes the channels out"},
		{".gp-pick-bar", "overflow-x:auto", "chips that do not fit are cut"},
		{".gp-pick-bar>*", "flex:none", "chips are squeezed instead of scrolled"},
		{".gp-pick-bar :focus-visible", "outline-offset:-2px", "the scroller cuts the focus ring of a chip"},
		{":is(.gp-composer-steps,.gp-composer-first)>.gp-pick-bar", "margin-inline:-.625rem;padding-inline:.625rem", "the row of chips stops short of the edge of a phone"},
		{".sidebar-profile-name", "line-clamp:2", "a long name of the person signed in is cut after one line"},
		{".gp-pane-foot>div:has(>:nth-child(3))", "flex-direction:column", "three buttons share one line of a phone"},
		{".gp-composer-channels:not([popover])", "flex-wrap:nowrap", "open channels take several lines of a phone"},
		{".gp-split .gp-composer-line form:has(>textarea:placeholder-shown) :is(.btn:not([data-gp-for]),button.btn[data-gp-for][data-variant=primary])", "background-color:var(--bg-elevated)", "a button of one channel is filled while there is nothing to send"},
		{".gp-composer:has([data-gp-own]:checked) form:not([data-note])", "column-gap:0", "the field ends short of the button under it"},
		{".gp-bubble-link>span", "color:var(--text-secondary)", "a file that cannot be opened looks like a link"},
		{".gp-composer-subject:focus-within", "border-color:var(--brand)", "the subject shows no focus"},
	} {
		if !strings.Contains(rule(c.selector), c.want) {
			t.Errorf("%s: no %s in %s", c.why, c.want, c.selector)
		}
	}
	if !regexp.MustCompile(`\.gp-pick-bar\{[^}]*mask:[^}]*animation-timeline:scroll\(self inline\)`).MatchString(css) {
		t.Error("a chip is cut at the edge with no sign that the row scrolls")
	}
	for i := range 6 { // as many as ComposerChannel promises
		if !strings.Contains(css, fmt.Sprintf(`.gp-composer:not(:has([data-gp-way="%d"]:checked)) [data-gp-for="%d"]`, i, i)) {
			t.Errorf("the parts of channel %d show beside those of another", i)
		}
	}
	if strings.Contains(css, ".gp-picks div{flex:1 1 100%;flex-wrap:nowrap}") {
		t.Error("the answers of QuickPicks are cut on a narrow phone")
	}
	// An element with display:none cannot take the focus that would show it.
	if regexp.MustCompile(`:is\(\.gp-composer-steps,\.gp-composer-strip\)(~\.gp-composer-to)?\{display:none`).MatchString(css) ||
		strings.Contains(css, ".gp-composer-steps~.gp-composer-to") {
		t.Error("the waiting row of the composer is out of reach of Tab")
	}
}
