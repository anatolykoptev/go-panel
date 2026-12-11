package resource_test

import (
	"regexp"
	"strings"
	"testing"
)

// cssRuleBody extracts the declaration body of the first rule for selector
// (e.g. ".list-title{") out of the rendered stylesheet.
func cssRuleBody(t *testing.T, body, selector string) string {
	t.Helper()
	i := strings.Index(body, selector)
	if i < 0 {
		t.Fatalf("no %q rule in the rendered stylesheet", selector)
	}
	rest := body[i+len(selector):]
	end := strings.Index(rest, "}")
	if end < 0 {
		t.Fatalf("unterminated %q rule", selector)
	}
	return rest[:end]
}

// TestListRowCSS_TitleWrapsAtWordBoundaries — the redesign spec's hard rule
// for narrow screens: row titles wrap at word boundaries, never per letter,
// never with an ellipsis. Ellipsis hides the one line of meaning a list row
// carries; per-letter breaking (overflow-wrap:anywhere, word-break:break-all)
// is what made the current tables read "Ter / ms / of / Ser / vice" at 390px.
//
// Mutation: in shell/internal/assets/static/css/gp.css, drop `overflow-wrap:break-word` from the
// .list-title rule → RED. Add `text-overflow:ellipsis` to it → RED.
func TestListRowCSS_TitleWrapsAtWordBoundaries(t *testing.T) {
	rule := cssRuleBody(t, renderedStyles(t), ".list-title{")
	if strings.Contains(rule, "text-overflow") {
		t.Errorf(".list-title truncates (text-overflow found): %s", rule)
	}
	if !strings.Contains(rule, "overflow-wrap:break-word") {
		t.Errorf(".list-title lacks overflow-wrap:break-word: %s", rule)
	}
	if strings.Contains(rule, "overflow-wrap:anywhere") || strings.Contains(rule, "word-break:break-all") {
		t.Errorf(".list-title breaks words per letter: %s", rule)
	}
	if strings.Contains(rule, "white-space:nowrap") {
		t.Errorf(".list-title cannot wrap at all: %s", rule)
	}
}

// TestListRowCSS_TrailingStacksAt640 — at ≤640px the trailing value leaves the
// grid column and stacks under the title; the group padding tightens to the
// spec's 18px.
//
// Mutation: in shell/internal/assets/static/css/gp.css, drop the @media(max-width:640px) block →
// RED.
func TestListRowCSS_TrailingStacksAt640(t *testing.T) {
	body := renderedStyles(t)
	i := strings.Index(body, "@media(max-width:640px)")
	if i < 0 {
		t.Fatal("no @media(max-width:640px) block in the rendered stylesheet")
	}
	block := body[i:]
	if end := strings.Index(block, "\n\t\t}"); end > 0 {
		block = block[:end]
	}
	re := regexp.MustCompile(`\.list-row\{[^}]*grid-template-columns:minmax\(0,1fr\)`)
	if !re.MatchString(block) {
		t.Errorf("narrow .list-row does not collapse to one column:\n%s", block)
	}
	if !strings.Contains(block, ".group{padding:1.125rem}") {
		t.Errorf("narrow .group padding is not 18px (1.125rem):\n%s", block)
	}
}

// TestGroupCSS_SurfaceAndRadius — the group is the one container: raised
// surface, radius 14 (the spec's .875rem), no border, 24px padding on desktop.
//
// Mutation: in shell/internal/assets/static/css/gp.css, add `border:1px solid var(--border)` to the
// .group rule → RED.
func TestGroupCSS_SurfaceAndRadius(t *testing.T) {
	rule := cssRuleBody(t, renderedStyles(t), ".group{")
	if regexp.MustCompile(`(^|;)border(-top|-right|-bottom|-left)?:`).MatchString(rule) {
		t.Errorf(".group draws a border — the spec's container has none: %s", rule)
	}
	for _, want := range []string{"background:var(--bg-raised)", "border-radius:.875rem", "padding:1.5rem"} {
		if !strings.Contains(rule, want) {
			t.Errorf(".group lacks %q: %s", want, rule)
		}
	}
}
