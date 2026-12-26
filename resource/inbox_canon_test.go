package resource_test

import (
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
		".gp-split{container:gp-split/inline-size;",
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
