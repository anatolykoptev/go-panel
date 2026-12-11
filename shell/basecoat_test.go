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

// Tailwind emits Basecoat's shadcn defaults (`:root{--background:..}`,
// `.dark{..}`) outside any layer, where they beat the panel's token contract in
// @layer gp-tokens. The vendored file carries them in @layer theme.
//
// Falsification: re-vendor without `--layer-vars theme` -> RED, and dark
// surfaces turn Basecoat's oklch greys.
func TestBasecoat_ThemeDefaultsAreLayered(t *testing.T) {
	body := staticGet(t, "/third_party/basecoat.css").Body.String()
	for _, sel := range []string{":root{--radius", ".dark{--background"} {
		if !strings.Contains(body, "@layer theme{"+sel) {
			t.Errorf("third_party/basecoat.css: %q is not inside @layer theme", sel)
		}
	}
}
