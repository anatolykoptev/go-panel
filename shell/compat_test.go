package shell_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// pm7.css is generated (tools/vendorui `keep`) from pm7-upstream/pm7.css: only
// the pm7 classes still in use, in @layer gp-compat. These tests read the
// committed bytes and derive their oracles from the markup, the upstream file
// and the keep list, never from a hand-written copy of them.

const (
	compatCSS   = "internal/assets/static/pm7.css"
	upstreamCSS = "internal/assets/pm7-upstream/pm7.css"
	compatJS    = "internal/assets/static/pm7.js"
	keepSrc     = "../tools/vendorui/pm7keep.go"
)

var (
	cssVarDef  = regexp.MustCompile(`(?:^|[\s;{])(--[A-Za-z0-9_-]+)\s*:`)
	cssBareVar = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*\)`)
	cssPrelude = regexp.MustCompile(`([^{};]+)\{`)
	cssClass   = regexp.MustCompile(`\.(-?[_a-zA-Z][_a-zA-Z0-9-]*)`)
	pm7Used    = regexp.MustCompile(`(?:^|[^\w-])(pm7-[a-z0-9][a-z0-9_-]*)`)
)

func readText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// keepList returns the classes of the pm7Keep const, the single source of the list.
func keepList(t *testing.T) map[string]bool {
	t.Helper()
	m := regexp.MustCompile("(?s)const pm7Keep = `([^`]*)`").FindStringSubmatch(readText(t, keepSrc))
	if m == nil {
		t.Fatalf("no pm7Keep const in %s", keepSrc)
	}
	out := map[string]bool{}
	for _, c := range strings.Fields(m[1]) {
		out[c] = true
	}
	if len(out) == 0 {
		t.Fatal("empty keep list")
	}
	return out
}

// selectorClasses returns every class named in a rule prelude of css.
func selectorClasses(css string) map[string]bool {
	out := map[string]bool{}
	for _, p := range cssPrelude.FindAllStringSubmatch(css, -1) {
		if strings.HasPrefix(strings.TrimSpace(p[1]), "@") {
			continue
		}
		for _, c := range cssClass.FindAllStringSubmatch(p[1], -1) {
			out[c[1]] = true
		}
	}
	return out
}

// A var() with no fallback and no definition drops its declaration silently.
// Falsification: strip the `--accent` fallback from pm7.css -> RED.
func TestCompat_EveryVarHasFallback(t *testing.T) {
	css := readText(t, compatCSS)
	defined := map[string]bool{}
	for _, m := range cssVarDef.FindAllStringSubmatch(css, -1) {
		defined[m[1]] = true
	}
	for _, m := range cssBareVar.FindAllStringSubmatch(css, -1) {
		if !defined[m[1]] {
			t.Errorf("var(%s) has no fallback and the file does not define it", m[1])
		}
	}
	if !strings.Contains(css, "var(--accent, ") {
		t.Error("the --accent fallback is gone")
	}
}

// Consumers read the --pm7-* names the upstream :root defines (and go-panel's
// tokens.css overrides). Every one must still be defined.
func TestCompat_CoversConsumerVars(t *testing.T) {
	out := map[string]bool{}
	for _, m := range cssVarDef.FindAllStringSubmatch(readText(t, compatCSS), -1) {
		out[m[1]] = true
	}
	n := 0
	for _, blk := range regexp.MustCompile(`:root\s*\{([^}]*)\}`).FindAllStringSubmatch(readText(t, upstreamCSS), -1) {
		for _, m := range cssVarDef.FindAllStringSubmatch(blk[1], -1) {
			if strings.HasPrefix(m[1], "--pm7-") {
				n++
				if !out[m[1]] {
					t.Errorf("%s is defined upstream and missing from pm7.css", m[1])
				}
			}
		}
	}
	if n < 50 {
		t.Errorf("only %d --pm7-* definitions found upstream: the oracle is broken", n)
	}
}

// Cover both framework markup and consumer classes retained by the vendor preset.
// Falsification: restore pm7-input in form.templ or remove its rules from pm7.css.
func TestCompat_CoversUsedClasses(t *testing.T) {
	used := map[string]bool{}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", "tools", "third_party", "pm7-upstream", "testdata", "vendor", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_templ.go") || name == "pm7.css" || name == "pm7.js" {
			return nil
		}
		switch filepath.Ext(name) {
		case ".templ", ".go", ".js":
		default:
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range pm7Used.FindAllStringSubmatch(string(b), -1) {
			used[m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !used["pm7-card"] {
		t.Fatal("markup scan missed pm7-card")
	}
	if used["pm7-input"] || used["pm7-button"] {
		t.Error("legacy inputs and buttons should only remain in consumer CSS")
	}
	upstream := readText(t, upstreamCSS)
	up, out := selectorClasses(upstream), selectorClasses(readText(t, compatCSS))
	// Some preset classes occur only in widget selectors the vendor tool
	// deliberately strips. Standalone consumer rules must always survive.
	keep := keepList(t)
	for _, m := range regexp.MustCompile(`(?m)^\s*\.([\w-]+)\s*\{`).FindAllStringSubmatch(upstream, -1) {
		if keep[m[1]] {
			used[m[1]] = true
		}
	}
	var names []string
	for c := range used {
		names = append(names, c)
	}
	sort.Strings(names)
	for _, c := range names {
		if up[c] && !out[c] {
			t.Errorf(".%s is used or retained and has upstream rules missing from pm7.css", c)
		}
	}
}

// The generated file names no class outside the keep list: a rule for another
// class means pm7.css is the full upstream file again.
func TestCompat_OnlyListedClasses(t *testing.T) {
	keep := keepList(t)
	for c := range selectorClasses(readText(t, compatCSS)) {
		if !keep[c] && c != "dark" && c != "light" {
			t.Errorf("pm7.css has a rule for .%s, which is not in the keep list", c)
		}
	}
}

// pm7.js adds the sparkle markup, pm7.css draws it: both halves must stay.
// Falsification: empty pm7.js -> RED; drop `star` from pm7keep.go and regenerate -> RED.
func TestCompat_SparkleSurvives(t *testing.T) {
	css, js := readText(t, compatCSS), readText(t, compatJS)
	for _, want := range []string{".pm7-button--primary:hover .pm7-button__6stars", ".pm7-button__6stars .star:nth-child(6)", "@keyframes pm7-star-float"} {
		if !strings.Contains(css, want) {
			t.Errorf("pm7.css lost %q", want)
		}
	}
	// Every step of the sparkle, as source: the live probe in the PR (six stars in
	// every primary button, in Chrome) is the behavioural evidence; a JS runtime is
	// not worth a dependency here.
	for _, want := range []string{
		`querySelectorAll(".pm7-button--primary")`, `document.createElement("div")`, `box.className = "pm7-button__6stars"`,
		"i < 6", `document.createElement("span")`, `star.className = "star"`, "box.appendChild(star)", "button.appendChild(box)", "DOMContentLoaded",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("pm7.js lost %q", want)
		}
	}
	keep := keepList(t)
	for _, c := range []string{"pm7-button__6stars", "star", "pm7-button--primary"} {
		if !keep[c] {
			t.Errorf("%s is not in the keep list", c)
		}
	}
	if strings.Contains(js, "innerHTML") || len(js) > 2000 {
		t.Errorf("pm7.js is %d bytes or uses innerHTML: it is meant to stay a tiny, CSP-clean file", len(js))
	}
}

// pm7.css keeps its custom properties (the --pm7-* blocks) in @layer gp-compat,
// below the panel's tokens, and every rule unlayered: a layer would flip the
// specificity contests pm7's class rules have with the panel's own unlayered rules
// (a focused .pm7-input draws pm7's primary border over the panel's rule, the
// iris and oxfoundry active sidebar item is a white pill because the skin's
// !important beats pm7's), while unlayered variable blocks would beat the layered
// tokens.
//
// Falsification: regenerate pm7.css without VarLayer -> RED.
func TestCompat_OnlyCustomPropertiesAreLayered(t *testing.T) {
	css := readText(t, compatCSS)
	layer, rules, ok := strings.Cut(strings.TrimPrefix(css, "@layer gp-compat{"), "\n}\n")
	if !strings.HasPrefix(css, "@layer gp-compat{") || !ok {
		t.Fatal("pm7.css does not open with its @layer gp-compat block")
	}
	if strings.Contains(rules, "@layer") {
		t.Error("pm7.css layers something besides its custom properties")
	}
	decl := regexp.MustCompile(`(?:^|[{;])\s*([a-zA-Z0-9_-]+)\s*:`)
	for _, m := range decl.FindAllStringSubmatch(layer, -1) {
		if !strings.HasPrefix(m[1], "--") {
			t.Errorf("gp-compat holds the declaration %q: only custom properties belong there", m[1])
		}
	}
	for _, m := range decl.FindAllStringSubmatch(rules, -1) {
		if strings.HasPrefix(m[1], "--") {
			t.Errorf("the unlayered rules declare %q: it would beat the panel's tokens", m[1])
		}
	}
	if !strings.Contains(rules, ".pm7-button") || !strings.Contains(rules, "!important") {
		t.Error("the unlayered part lost the class rules")
	}
}

// TestCompat_ActiveSidebarLabelIsTheSkinToken: the active sidebar item's label
// colour is the skin's --pm7-primary-foreground, not upstream's hard-coded white
// (white on a pale dark-theme primary fill is under 4.5:1).
//
// Falsification: drop pm7Rewrites from the pm7 preset and regenerate -> the rule
// reads #ffffff -> RED.
func TestCompat_ActiveSidebarLabelIsTheSkinToken(t *testing.T) {
	css := readText(t, compatCSS)
	if !strings.Contains(css, "background-color: var(--pm7-primary) !important;color: var(--pm7-primary-foreground) !important") {
		t.Error("pm7.css active sidebar item does not take its label from --pm7-primary-foreground")
	}
}
