package shell_test

import (
	"regexp"
	"strings"
	"testing"
)

var sidebarClass = regexp.MustCompile(`\.sidebar(?:[^-\w\\]|$)`)

// The shell's own <aside class="sidebar"> must never meet Basecoat's sidebar
// rules: `.sidebar:not([data-sidebar-initialized]){display:none}` would hide the
// nav and `.sidebar:not([aria-hidden])` turns it into a fixed full-screen
// overlay. The vendored file is generated with `vendorui strip --class sidebar`.
//
// Falsification: re-vendor the unstripped basecoat.cdn.min.css -> 140+ matches -> RED.
func TestBasecoat_NoSidebarSelectors(t *testing.T) {
	rec := staticGet(t, "/third_party/basecoat.css")
	if rec.Code != 200 || rec.Body.Len() < 100_000 {
		t.Fatalf("third_party/basecoat.css not served (%d, %d bytes)", rec.Code, rec.Body.Len())
	}
	if n := len(sidebarClass.FindAllString(rec.Body.String(), -1)); n != 0 {
		t.Errorf("third_party/basecoat.css still has %d .sidebar class selectors", n)
	}
	// Stripping must not have eaten unrelated rules.
	for _, keep := range []string{".dropdown-menu{", ".badge", "--color-accent"} {
		if !strings.Contains(rec.Body.String(), keep) {
			t.Errorf("third_party/basecoat.css lost %q", keep)
		}
	}
}

var rootRule = regexp.MustCompile(`(?s):root\s*\{(.*?)\}`)

// declared returns the custom properties declared in the :root rules of css.
func declared(css string) map[string]bool {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	out := map[string]bool{}
	for _, m := range rootRule.FindAllStringSubmatch(css, -1) {
		for _, d := range regexp.MustCompile(`(--[\w-]+)\s*:`).FindAllStringSubmatch(m[1], -1) {
			out[d[1]] = true
		}
	}
	return out
}

// Basecoat compiles `--color-x: var(--x)` at :root, so the contract must be
// declared there; and go-panel's own meanings of --accent, --border and
// --radius must not be redeclared (consumers read them).
//
// Falsification: move the block under `body{}` or add `--accent:` to it -> RED.
func TestBridge_ContractOnRoot(t *testing.T) {
	rec := staticGet(t, "/css/bridge.css")
	if rec.Code != 200 {
		t.Fatalf("css/bridge.css not served: %d", rec.Code)
	}
	got := declared(rec.Body.String())
	for _, name := range strings.Fields(`--background --foreground --card --card-foreground --popover --popover-foreground
		--primary --primary-foreground --secondary --secondary-foreground --muted --muted-foreground
		--destructive --destructive-foreground --input --ring --color-accent --color-accent-foreground --radius-md`) {
		if !got[name] {
			t.Errorf("bridge.css does not declare %s in a :root rule", name)
		}
	}
	for _, name := range []string{"--accent", "--border", "--radius", "--radius-lg"} {
		if got[name] {
			t.Errorf("bridge.css redeclares %s: that token keeps go-panel's meaning", name)
		}
	}
}
