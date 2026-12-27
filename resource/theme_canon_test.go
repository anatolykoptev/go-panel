package resource_test

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
)

// Guards for the fleet admin canon v2.1 (graphite dark + graphite light).
// Everything is parsed out of the stylesheet the panel actually serves, so the
// guards cannot drift from the CSS: the ground truth is the rendered page, not
// a list written next to the test.

// canonThemes returns the effective custom properties of each theme. CSS
// cascades :root.dark over the bare :root on the same element, so the dark map
// is the light map overlaid with the dark block — which is exactly how a token
// declared once (an alias such as --text-muted:var(--text-secondary)) resolves
// to the dark value in dark.
func canonThemes(t *testing.T) map[string]map[string]string {
	t.Helper()
	body := renderedStyles(t)
	light := blockTokens(t, body, ":root{")
	dark := map[string]string{}
	for k, v := range light {
		dark[k] = v
	}
	for k, v := range blockTokens(t, body, ":root.dark{") {
		dark[k] = v
	}
	return map[string]map[string]string{"light": light, "dark": dark}
}

var varRef = regexp.MustCompile(`^var\((--[a-zA-Z0-9_-]+)\)$`)

// resolveColor follows var() chains inside one theme and returns the literal
// value ("" when a link is undefined — the silent-drop case this repo bans).
func resolveColor(theme map[string]string, v string) string {
	v = strings.TrimSpace(v)
	for i := 0; i < 8; i++ {
		m := varRef.FindStringSubmatch(v)
		if m == nil {
			return v
		}
		v = strings.TrimSpace(theme[m[1]])
	}
	return ""
}

// hex6 normalises #rgb / #rrggbb; ok=false for anything else (rgba, names, "").
func hex6(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if !strings.HasPrefix(v, "#") {
		return "", false
	}
	h := v[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return "", false
	}
	return "#" + h, true
}

func mustHex(t *testing.T, theme string, tokens map[string]string, v string) string {
	t.Helper()
	r := resolveColor(tokens, v)
	h, ok := hex6(r)
	if !ok {
		t.Errorf("%s: %q does not resolve to an opaque hex colour (got %q)", theme, v, r)
	}
	return h
}

func tokRef(name string) string {
	if strings.HasPrefix(name, "#") {
		return name
	}
	return "var(" + name + ")"
}

// G1 — every declared text/background pair clears 4.5:1 in BOTH themes.
//
// Falsification: set the dark --text-secondary to #5a5a5a in shell/internal/assets/static/css/tokens.css
// (:root.dark block) -> secondary text on every ground drops below 4.5 -> RED.
func TestCanon_G1_DeclaredPairsAA(t *testing.T) {
	grounds := []string{"--bg-deep", "--bg-base", "--bg-raised", "--bg-elevated"}
	status := []string{"positive", "warning", "negative", "info", "special", "neutral"}
	type pair struct{ fg, bg string }
	var pairs []pair
	for _, fg := range []string{"--text-primary", "--text-secondary", "--accent-text"} {
		for _, bg := range grounds {
			pairs = append(pairs, pair{fg, bg})
		}
	}
	pairs = append(pairs, pair{"--accent-text", "--accent-soft"})
	for _, s := range status {
		pairs = append(pairs, pair{"--" + s, "--" + s + "-bg"}, pair{"--" + s, "--bg-raised"}, pair{"--" + s, "--bg-base"})
	}
	pairs = append(pairs,
		pair{"#ffffff", "--accent"}, pair{"#ffffff", "--pm7-primary"}, pair{"#ffffff", "--btn-primary-bg"},
		pair{"#ffffff", "--btn-primary-hover"}, pair{"#ffffff", "--btn-danger-bg"}, pair{"#ffffff", "--btn-danger-hover"},
		pair{"--pm7-foreground", "--pm7-background"}, pair{"--pm7-muted-foreground", "--pm7-background"},
		pair{"--pm7-muted-foreground", "--pm7-muted"}, pair{"--pm7-foreground", "--pm7-input"},
	)
	for _, fam := range []string{"fit-strong", "fit-moderate", "fit-weak", "fit-low", "fit-reject", "fit-unscored", "suc-strong", "suc-moderate", "suc-longshot"} {
		pairs = append(pairs, pair{"--" + fam + "-fg", "--" + fam + "-bg"})
	}
	for name, tokens := range canonThemes(t) {
		for _, p := range pairs {
			fg, bg := mustHex(t, name, tokens, tokRef(p.fg)), mustHex(t, name, tokens, tokRef(p.bg))
			if fg == "" || bg == "" {
				continue
			}
			if r := wcagContrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s: %s (%s) on %s (%s) = %.2f:1 < 4.5", name, p.fg, fg, p.bg, bg, r)
			}
		}
	}
}

// cssRule is one `selector{decls}` leaf of the served stylesheet.
type cssRule struct{ sel, body string }

var ruleRe = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)

// styleRules returns the leaf rules of the inline stylesheet, comments removed,
// excluding the two theme token blocks.
func styleRules(t *testing.T) []cssRule {
	t.Helper()
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(renderedStyles(t), "")
	var out []cssRule
	for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
		sel := strings.TrimSpace(m[1])
		if strings.HasPrefix(sel, ":root") {
			continue
		}
		out = append(out, cssRule{sel, m[2]})
	}
	if len(out) < 100 {
		t.Fatalf("parsed only %d rules; the rule parser no longer matches the stylesheet", len(out))
	}
	return out
}

// selListHas reports whether a rule's selector list contains one whole
// comma-separated part equal to want. want may carry the trailing "{" the
// guards use to anchor on the full selector; it is trimmed before comparing.
// A grouped rule such as `.btn-secondary,.btn[data-variant=secondary]` therefore
// matches `.btn-secondary`, while `.btn-secondary:hover` does not.
func selListHas(sel, want string) bool {
	want = strings.TrimSuffix(strings.TrimSpace(want), "{")
	for _, part := range strings.Split(sel, ",") {
		if strings.TrimSpace(part) == want {
			return true
		}
	}
	return false
}

func decl(body, prop string) string {
	re := regexp.MustCompile(`(?:^|;)\s*` + regexp.QuoteMeta(prop) + `\s*:\s*([^;]+)`)
	if m := re.FindStringSubmatch(body); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// G1b — the pairs are also DERIVED from the stylesheet: every rule that sets
// both a background and a text colour (token or hex literal) is checked, so a
// new component cannot ship a pair the hand-written list above never heard of.
//
// Falsification: in shell/internal/assets/static/css/gp.css change .badge-red to
// color:var(--text-faint) -> faint on --negative-bg is ~2.4:1 -> RED.
func TestCanon_G1b_RuleDerivedPairsAA(t *testing.T) {
	rules := styleRules(t)
	checked := 0
	for name, tokens := range canonThemes(t) {
		for _, r := range rules {
			bg := decl(r.body, "background")
			if bg == "" {
				bg = decl(r.body, "background-color")
			}
			fg := decl(r.body, "color")
			if bg == "" || fg == "" {
				continue
			}
			fgH, ok1 := hex6(resolveColor(tokens, fg))
			bgH, ok2 := hex6(resolveColor(tokens, bg))
			if !ok1 || !ok2 {
				continue // transparent / inherit / rgba: not a pair we can compute
			}
			checked++
			if ratio := wcagContrastRatio(fgH, bgH); ratio < 4.5 {
				t.Errorf("%s: rule %q: color %s on background %s = %.2f:1 < 4.5", name, r.sel, fg, bg, ratio)
			}
		}
	}
	if checked < 60 {
		t.Fatalf("only %d rule-derived pairs checked; the extraction is no longer seeing the stylesheet", checked)
	}
}

// legacyTokens is the contract of v0.23.17: every custom property a consumer
// could have used then (the navy-era vocabulary) must keep resolving.
var legacyTokens = []string{
	"--bg-deep", "--bg-base", "--bg-surface", "--bg-elevated", "--border", "--border-subtle",
	"--text-primary", "--text-secondary", "--text-muted", "--text-label",
	"--accent", "--accent-link", "--accent-glow", "--accent-dim", "--accent-light",
	"--green", "--green-dim", "--green-light", "--yellow", "--yellow-dim", "--yellow-light",
	"--red", "--red-dim", "--red-light", "--purple", "--purple-dim", "--purple-light",
	"--teal", "--teal-dim", "--orange", "--orange-dim", "--orange-light",
	"--font-sans", "--font-mono", "--radius", "--radius-lg",
	"--btn-primary-bg", "--btn-primary-hover", "--btn-danger-bg", "--btn-danger-hover",
	"--badge-gray-fg", "--row-hover-bg", "--overlay-bg",
	"--fit-strong-bg", "--fit-strong-fg", "--fit-moderate-bg", "--fit-moderate-fg", "--fit-weak-bg", "--fit-weak-fg",
	"--fit-low-bg", "--fit-low-fg", "--fit-reject-bg", "--fit-reject-fg", "--fit-unscored-bg", "--fit-unscored-fg",
	"--suc-strong-bg", "--suc-strong-fg", "--suc-moderate-bg", "--suc-moderate-fg", "--suc-longshot-bg", "--suc-longshot-fg",
	"--ou-over-fg", "--ou-under-fg",
	"--pm7-primary", "--pm7-primary-hover", "--pm7-primary-active", "--pm7-primary-foreground", "--pm7-background",
	"--pm7-foreground", "--pm7-muted", "--pm7-muted-foreground", "--pm7-border", "--pm7-border-hover",
	"--pm7-success", "--pm7-warning", "--pm7-error", "--pm7-radius", "--pm7-surface", "--pm7-surface-hover",
	"--pm7-input",
}

var canonTokens = []string{
	"--bg-raised", "--border-subtle", "--text-faint", "--accent-text", "--accent-soft",
	"--positive", "--positive-bg", "--warning", "--warning-bg", "--negative", "--negative-bg",
	"--info", "--info-bg", "--special", "--special-bg", "--neutral", "--neutral-bg",
}

var varUse = regexp.MustCompile(`var\((--[a-zA-Z0-9_-]+)`)

// G2 — every legacy and canon token name resolves to a value in both themes,
// and so does every var() the stylesheet itself uses (derived from the CSS, so
// a rule cannot reference a token nobody defined).
//
// Falsification: delete `--text-label:var(--text-secondary);` from the light
// block in shell/internal/assets/static/css/gp.css -> light AND dark lose it -> RED.
func TestCanon_G2_TokensResolveBothThemes(t *testing.T) {
	themes := canonThemes(t)
	used := map[string]bool{}
	for _, r := range styleRules(t) {
		for _, m := range varUse.FindAllStringSubmatch(r.body, -1) {
			used[m[1]] = true
		}
	}
	want := map[string]bool{}
	for _, n := range legacyTokens {
		want[n] = true
	}
	for _, n := range canonTokens {
		want[n] = true
	}
	for n := range used {
		if strings.HasPrefix(n, "--tone") || strings.HasPrefix(n, "--sw-") {
			continue // set per-element (.tone-* classes, the notification level, the theme swatch), not by the theme
		}
		if n == "--gp-kb" {
			continue // the height of an on-screen keyboard, set by admin.js while one is open
		}
		if n == "--font-display" {
			continue // the skins' display face; graphite has none and the rules that read it fall back
		}
		if strings.HasPrefix(n, "--pm7-") {
			continue // pm7.css owns the tail of its own vocabulary and its fallbacks
		}
		want[n] = true
	}
	for name, tokens := range themes {
		for n := range want {
			v, ok := tokens[n]
			if !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s: token %s is not defined", name, n)
				continue
			}
			if r := resolveColor(tokens, v); r == "" {
				t.Errorf("%s: token %s = %q does not resolve (broken var() chain)", name, n, v)
			}
		}
	}
}

func hueSat(h string) (hue, sat float64) {
	r := float64(mustParse(h[1:3])) / 255
	g := float64(mustParse(h[3:5])) / 255
	b := float64(mustParse(h[5:7])) / 255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (mx + mn) / 2
	d := mx - mn
	if d == 0 {
		return 0, 0
	}
	if l > 0.5 {
		sat = d / (2 - mx - mn)
	} else {
		sat = d / (mx + mn)
	}
	switch mx {
	case r:
		hue = math.Mod((g-b)/d, 6)
	case g:
		hue = (b-r)/d + 2
	default:
		hue = (r-g)/d + 4
	}
	hue *= 60
	if hue < 0 {
		hue += 360
	}
	return hue, sat
}

func mustParse(h string) int64 {
	v, _ := strconv.ParseInt(h, 16, 32)
	return v
}

var (
	colourHex = regexp.MustCompile(`#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b`)
	rgbFn     = regexp.MustCompile(`rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)`)
	alphaFn   = regexp.MustCompile(`rgba\(|hsla\(|rgb\([^)]*/`)
)

// G3 — no translucent background on a badge-like surface, and no violet
// anywhere in the stylesheet.
//
// Falsification: give .badge-red an rgba(...) background in shell/internal/assets/static/css/gp.css
// -> the badge rule matches alphaFn -> RED. Change dark --special to #a78bfa
// (hue 255 / sat 92%) -> the violet scan -> RED.
func TestCanon_G3_NoRGBABadgesNoViolet(t *testing.T) {
	surfaceSel := regexp.MustCompile(`badge|notice|\.delta|\.fit-|\.suc-|chip`)
	themes := canonThemes(t)
	for _, r := range styleRules(t) {
		if !surfaceSel.MatchString(r.sel) {
			continue
		}
		for _, prop := range []string{"background", "background-color"} {
			v := decl(r.body, prop)
			if v == "" {
				continue
			}
			if alphaFn.MatchString(v) {
				t.Errorf("rule %q: translucent %s: %s (badge/notice backgrounds must be solid)", r.sel, prop, v)
			}
			for name, tokens := range themes {
				if alphaFn.MatchString(resolveColor(tokens, v)) {
					t.Errorf("%s: rule %q: %s: %s resolves to a translucent colour", name, r.sel, prop, v)
				}
			}
		}
	}
	for _, tokenAlpha := range []string{"--info-bg", "--positive-bg", "--warning-bg", "--negative-bg", "--special-bg", "--neutral-bg"} {
		for name, tokens := range themes {
			if alphaFn.MatchString(tokens[tokenAlpha]) {
				t.Errorf("%s: %s is translucent: %s", name, tokenAlpha, tokens[tokenAlpha])
			}
		}
	}

	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(renderedStyles(t), "")
	seen := 0
	check := func(h, ctx string) {
		seen++
		if hue, sat := hueSat(h); hue >= 250 && hue <= 300 && sat > 0.25 {
			t.Errorf("violet colour %s (hue %.0f, sat %.0f%%) in %s", h, hue, sat*100, ctx)
		}
	}
	for _, m := range colourHex.FindAllString(css, -1) {
		if h, ok := hex6(m); ok {
			check(h, "stylesheet")
		}
	}
	for _, m := range rgbFn.FindAllStringSubmatch(css, -1) {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		c, _ := strconv.Atoi(m[3])
		check(fmt.Sprintf("#%02x%02x%02x", a, b, c), "stylesheet rgb()")
	}
	if seen < 80 {
		t.Fatalf("violet scan saw only %d colours; the scan no longer covers the stylesheet", seen)
	}
}

// Nothing below 11px (canon floor): every font-size declared in the
// stylesheet is >= .6875rem / 11px.
//
// Falsification: set .sidebar-count to font-size:.625rem -> RED.
func TestCanon_TypeFloor11px(t *testing.T) {
	re := regexp.MustCompile(`font-size\s*:\s*([0-9.]+)(rem|px|em)`)
	n := 0
	for _, r := range styleRules(t) {
		for _, m := range re.FindAllStringSubmatch(r.body, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			px := v
			if m[2] != "px" {
				px = v * 16
			}
			n++
			if m[2] == "em" {
				continue // relative to a parent; the parent is checked
			}
			if px < 11 {
				t.Errorf("rule %q: font-size %s%s = %.1fpx < 11px", r.sel, m[1], m[2], px)
			}
		}
	}
	if n < 40 {
		t.Fatalf("only %d font-size declarations seen", n)
	}
}

// A disabled button states itself with an explicit colour pair, not with
// opacity alone: opacity .5 on a light ground reads as a hover state.
//
// Falsification: in shell/internal/assets/static/css/gp.css replace the .btn:disabled declarations
// with `opacity:.5;cursor:not-allowed;pointer-events:none` -> RED.
func TestCanon_DisabledIsAnExplicitPair(t *testing.T) {
	found := false
	for _, r := range styleRules(t) {
		if !strings.Contains(r.sel, ".btn:disabled") {
			continue
		}
		found = true
		if decl(r.body, "opacity") != "" {
			t.Errorf("rule %q: disabled must not rely on opacity (%s)", r.sel, decl(r.body, "opacity"))
		}
		if decl(r.body, "background") == "" || decl(r.body, "color") == "" {
			t.Errorf("rule %q: disabled needs an explicit background and colour pair", r.sel)
		}
	}
	if !found {
		t.Fatal("no .btn:disabled rule in the stylesheet")
	}
}

// WCAG 1.4.11: the edge of an input, chip or secondary button must reach 3:1
// against its ground in LIGHT (dark values are canon verbatim and exempt), and
// the funnel/progress track must be visible (>=1.5:1) in both themes.
//
// Falsification: set the light --border-control to #d4d4d4 -> 1.4:1 -> RED;
// set the dark one back to var(--border) -> 1.16:1 -> RED.
// Set the light --track to #ececec -> 1.11:1 -> RED.
func TestCanon_ControlBordersAndTrackVisible(t *testing.T) {
	themes := canonThemes(t)
	light := themes["light"]
	for _, g := range []string{"--bg-deep", "--bg-base", "--bg-raised", "--bg-elevated"} {
		b, bg := mustHex(t, "light", light, "var(--border-control)"), mustHex(t, "light", light, "var("+g+")")
		if b == "" || bg == "" {
			continue
		}
		if r := wcagContrastRatio(b, bg); r < 3 {
			t.Errorf("light: --border-control (%s) on %s (%s) = %.2f:1 < 3:1", b, g, bg, r)
		}
	}
	for name, tokens := range themes {
		for _, g := range []string{"--bg-deep", "--bg-base", "--bg-raised"} {
			tr, bg := mustHex(t, name, tokens, "var(--track)"), mustHex(t, name, tokens, "var("+g+")")
			if tr == "" || bg == "" {
				continue
			}
			if r := wcagContrastRatio(tr, bg); r < 1.5 {
				t.Errorf("%s: --track (%s) on %s (%s) = %.2f:1 < 1.5:1", name, tr, g, bg, r)
			}
		}
	}
	// Dark graphite's control edge was the hairline --border (1.16:1 on --bg-raised):
	// --input is what Basecoat draws every field and checkbox edge with.
	for name, tokens := range themes {
		in, bg := mustHex(t, name, tokens, "var(--input)"), mustHex(t, name, tokens, "var(--bg-raised)")
		if in == "" || bg == "" {
			continue
		}
		if r := wcagContrastRatio(in, bg); r < 3 {
			t.Errorf("%s: --input (%s) on --bg-raised (%s) = %.2f:1 < 3:1", name, in, bg, r)
		}
	}
	// The three control families actually use the token (a token nobody reads guards nothing).
	want := map[string]bool{"input.pm7-input": false, ".filter-chip{": false, ".btn-secondary{": false, ".btn[data-variant=secondary]": false, ".funnel-track": false}
	for _, r := range styleRules(t) {
		for k := range want {
			if selListHas(r.sel, k) {
				prop, tok := "border-color", "--border-control"
				if k == ".filter-chip{" {
					prop = "border"
				}
				if k == ".funnel-track" {
					prop, tok = "background", "--track"
				}
				if strings.Contains(decl(r.body, prop), tok) {
					want[k] = true
				}
			}
		}
	}
	for k, ok := range want {
		if !ok {
			t.Errorf("%s does not take its edge/track from the control token", k)
		}
	}
}

// pm7.css keeps no stale pre-canon blues: the Tailwind blue (#3b82f6), the old
// dark focus blue (59 158 255) and pm7's original #1C86EF focus shadow.
//
// Falsification: put `--pm7-info: #3b82f6;` back in
// shell/internal/assets/static/pm7.css:35 -> RED.
func TestCanon_Pm7HasNoStaleBlues(t *testing.T) {
	b, err := os.ReadFile("../shell/internal/assets/static/pm7.css")
	if err != nil {
		t.Fatal(err)
	}
	css := strings.ToLower(string(b))
	for _, stale := range []string{"#3b82f6", "59 158 255", "59, 158, 255", "28 134 239", "28, 134, 239"} {
		if strings.Contains(css, stale) {
			t.Errorf("pm7.css still contains the pre-canon blue %q", stale)
		}
	}
	if !regexp.MustCompile(`\.pm7-button:focus-visible\s*\{\s*outline:\s*2px solid var\(--accent`).MatchString(css) {
		t.Error(".pm7-button:focus-visible lost the single 2px accent ring")
	}
}

// skinTokenBlocks renders a skin's <head> links and reads the CSS they name and returns the light and dark
// token blocks it declares.
func skinTokenBlocks(t *testing.T, sk shell.Skin) (light, dark map[string]string) {
	t.Helper()
	var b strings.Builder
	if err := sk.Head("/admin/static").Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	css := pageCSS(t, b.String())
	return blockTokens(t, css, ":root[data-skin="+sk.Name+"]{"), blockTokens(t, css, ":root.dark[data-skin="+sk.Name+"]{")
}

// The bell's count is a Basecoat destructive badge: --destructive-foreground on
// --destructive, resolved through the token contract in tokens.css and each skin's own blocks
// (skin light overlays graphite light; skin dark overlays graphite dark, which
// sits under the skin's light block exactly as the cascade orders them).
//
// Falsification: set --on-btn-danger in tokens.css to #fca5a5, or map
// --destructive to a light colour -> below 4.5:1 -> RED.
func TestCanon_DestructiveBadgeAA(t *testing.T) {
	base := canonThemes(t)
	overlay := func(maps ...map[string]string) map[string]string {
		out := map[string]string{}
		for _, m := range maps {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	type combo struct {
		name   string
		tokens map[string]string
	}
	combos := []combo{
		{"graphite light", overlay(base["light"])},
		{"graphite dark", overlay(base["dark"])},
	}
	skins := 0
	for _, sk := range shell.Skins() {
		if sk.Head == nil {
			continue
		}
		skins++
		light, dark := skinTokenBlocks(t, sk)
		combos = append(combos,
			combo{sk.Name + " light", overlay(base["light"], light)},
			combo{sk.Name + " dark", overlay(base["dark"], light, dark)})
	}
	if skins < 2 {
		t.Fatalf("only %d skins with CSS: the registry changed under this test", skins)
	}
	for _, c := range combos {
		fg, bg := resolveColor(c.tokens, "var(--destructive-foreground)"), resolveColor(c.tokens, "var(--destructive)")
		fgH, ok1 := hex6(fg)
		bgH, ok2 := hex6(bg)
		if !ok1 || !ok2 {
			t.Errorf("%s: --destructive-foreground (%q) on --destructive (%q) do not resolve to opaque hex", c.name, fg, bg)
			continue
		}
		if r := wcagContrastRatio(fgH, bgH); r < 4.5 {
			t.Errorf("%s: %s on %s = %.2f:1 < 4.5", c.name, fgH, bgH, r)
		}
	}
}

// Basecoat 1.4.5 draws .badge[data-variant=destructive] as a soft badge (text in
// --color-destructive on a 10%/20% tint of it), and the contract maps that token to
// the solid button fill, which reads at ~2:1 on its own tint in dark. The bell
// therefore sets its own colours, the status pair --negative on --negative-bg,
// and that pair must clear 4.5:1 in every skin and theme.
//
// Falsification: delete `background-color:var(--negative-bg);color:var(--negative)`
// from .gp-bell-badge in css/gp.css -> the style assertion goes RED;
// set iris --negative-bg to #ffdada -> the contrast assertion goes RED.
func TestCanon_BellBadgeAA(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	body := g.get("u1", "/admin/things").Body.String()
	if !strings.Contains(pageCSS(t, body), ".gp-bell-badge{background-color:var(--negative-bg);color:var(--negative);") {
		t.Fatal("the bell badge does not set the --negative on --negative-bg pair")
	}
	base := canonThemes(t)
	overlay := func(maps ...map[string]string) map[string]string {
		out := map[string]string{}
		for _, m := range maps {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	type combo struct {
		name   string
		tokens map[string]string
	}
	combos := []combo{{"graphite light", base["light"]}, {"graphite dark", base["dark"]}}
	for _, sk := range shell.Skins() {
		if sk.Head == nil {
			continue
		}
		light, dark := skinTokenBlocks(t, sk)
		combos = append(combos, combo{sk.Name + " light", overlay(base["light"], light)}, combo{sk.Name + " dark", overlay(base["dark"], light, dark)})
	}
	for _, c := range combos {
		neg := mustHex(t, c.name, c.tokens, "var(--negative)")
		bg := mustHex(t, c.name, c.tokens, "var(--negative-bg)")
		if r := wcagContrastRatio(neg, bg); r < 4.5 {
			t.Errorf("%s: badge text %s on %s = %.2f:1 < 4.5", c.name, neg, bg, r)
		}
	}
}

// combos is every skin x theme the panel can render, as the effective custom
// properties of :root: graphite is the bare blocks, a skin overlays its own light
// block and, in dark, its dark block, exactly as the cascade orders them.
func combos(t *testing.T) map[string]map[string]string {
	t.Helper()
	overlay := func(maps ...map[string]string) map[string]string {
		out := map[string]string{}
		for _, m := range maps {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	base := canonThemes(t)
	out := map[string]map[string]string{"graphite light": base["light"], "graphite dark": base["dark"]}
	for _, sk := range shell.Skins() {
		if sk.Head == nil {
			continue
		}
		light, dark := skinTokenBlocks(t, sk)
		out[sk.Name+" light"] = overlay(base["light"], light)
		out[sk.Name+" dark"] = overlay(base["dark"], light, dark)
	}
	if len(out) != 6 {
		t.Fatalf("%d skin x theme combinations, want 6: the registry changed under this test", len(out))
	}
	return out
}

// The shadcn contract, --brand* and the layout sizes resolve to a literal in
// every skin and theme: a skin that leaves one dangling drops a Basecoat colour.
//
// Falsification: delete `--card:var(--bg-raised);` from css/tokens.css -> RED in all six.
func TestCanon_ContractResolvesAllSkins(t *testing.T) {
	names := strings.Fields(`--background --foreground --card --card-foreground --popover --popover-foreground
		--primary --primary-foreground --secondary --secondary-foreground --muted --muted-foreground
		--destructive --destructive-foreground --input --ring --brand --brand-text --brand-soft`)
	if len(names) != 19 {
		t.Fatalf("%d contract names, want 19", len(names))
	}
	for combo, tokens := range combos(t) {
		for _, n := range names {
			if v := resolveColor(tokens, "var("+n+")"); v == "" {
				t.Errorf("%s: %s does not resolve to a value (%q)", combo, n, tokens[n])
			}
		}
	}
}

// --primary-foreground is the text on the primary fill: it clears 4.5:1 in every
// skin and theme (iris light is ink with white text, iris dark is a pale fill with
// dark text), and --accent follows --brand.
//
// Falsification: set the iris dark --on-btn-primary to #ffffff -> white on #eceef6
// -> RED.
func TestCanon_PrimaryForegroundAA(t *testing.T) {
	for combo, tokens := range combos(t) {
		fg, bg := mustHex(t, combo, tokens, "var(--primary-foreground)"), mustHex(t, combo, tokens, "var(--primary)")
		if fg == "" || bg == "" {
			continue
		}
		if r := wcagContrastRatio(fg, bg); r < 4.5 {
			t.Errorf("%s: --primary-foreground %s on --primary %s = %.2f:1 < 4.5", combo, fg, bg, r)
		}
		if a, b := resolveColor(tokens, "var(--accent)"), resolveColor(tokens, "var(--brand)"); a != b {
			t.Errorf("%s: --accent resolves to %s, --brand to %s", combo, a, b)
		}
	}
}

// cleanDeclValue drops a trailing !important so a shipped declaration value
// can be resolved as a colour like any other value in these tests.
func cleanDeclValue(v string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
}

// pm7ActiveRuleValues reads the background and colour of the
// .pm7-sidebar-item--active rule from the shipped pm7.css, so a hard-coded
// label there is what is measured, not the tokens it ought to name.
func pm7ActiveRuleValues(t *testing.T) (bg, fg string) {
	t.Helper()
	b, err := os.ReadFile("../shell/internal/assets/static/pm7.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ruleRe.FindAllStringSubmatch(string(b), -1) {
		sel, body := strings.TrimSpace(m[1]), m[2]
		matched := false
		for _, part := range strings.Split(sel, ",") {
			if strings.TrimSpace(part) == ".pm7-sidebar-item--active" {
				matched = true
			}
		}
		if !matched {
			continue
		}
		bgv := decl(body, "background-color")
		if bgv == "" {
			bgv = decl(body, "background")
		}
		fgv := decl(body, "color")
		if bgv == "" || fgv == "" {
			continue
		}
		return cleanDeclValue(bgv), cleanDeclValue(fgv)
	}
	t.Fatal("no .pm7-sidebar-item--active rule with background and colour in shipped pm7.css")
	return "", ""
}

// skinActiveBadgeDecl returns the active-item badge rule and the plain
// .sidebar-count fallback colour from a skin's chrome file, so the badge
// test measures the rule the browser actually applies in that skin.
func skinActiveBadgeDecl(t *testing.T, skin string) (activeSel, activeColor, fallbackColor string) {
	t.Helper()
	b, err := os.ReadFile("../shell/internal/assets/static/css/skins/" + skin + "-chrome.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ruleRe.FindAllStringSubmatch(string(b), -1) {
		sel, body := strings.TrimSpace(m[1]), m[2]
		if strings.Contains(sel, "[data-skin="+skin+"]") && strings.HasSuffix(sel, ".pm7-sidebar-item--active .sidebar-count") {
			activeSel = sel
			activeColor = cleanDeclValue(decl(body, "color"))
		}
		if sel == ":root[data-skin="+skin+"] .sidebar-count" {
			fallbackColor = cleanDeclValue(decl(body, "color"))
		}
	}
	if fallbackColor == "" {
		t.Fatalf("%s: no plain .sidebar-count colour in %s-chrome.css", skin, skin)
	}
	return activeSel, activeColor, fallbackColor
}

// TestCanon_PmPrimaryLabelAA: the active sidebar item's label is the colour
// declared on the shipped pm7.css .pm7-sidebar-item--active rule, on that
// rule's background; the pair clears 4.5:1 in every skin and theme (iris dark
// and oxfoundry dark are pale fills with dark text).
//
// Falsification: revert the pm7.css .pm7-sidebar-item--active colour to #ffffff -> white on the iris dark fill #8b84ff is under 4.5:1 -> RED.
func TestCanon_PmPrimaryLabelAA(t *testing.T) {
	bgDecl, fgDecl := pm7ActiveRuleValues(t)
	for combo, tokens := range combos(t) {
		fg, bg := mustHex(t, combo, tokens, fgDecl), mustHex(t, combo, tokens, bgDecl)
		if fg == "" || bg == "" {
			t.Errorf("%s: pm7 active rule %q on %q does not resolve", combo, fgDecl, bgDecl)
			continue
		}
		if r := wcagContrastRatio(fg, bg); r < 4.5 {
			t.Errorf("%s: pm7 active rule colour %s (%s) on background %s (%s) = %.2f:1 < 4.5", combo, fgDecl, fg, bgDecl, bg, r)
		}
	}
}

// TestCanon_ActiveSidebarBadgeAA: in iris and oxfoundry the .sidebar-count
// inside the active sidebar item takes the active label colour (color:inherit
// on the badge rule) and clears 4.5:1 on --pm7-primary in both themes; the
// rule is scoped :not(.collapsed) so the collapsed-rail warning pill in gp.css
// keeps its own colours.
//
// Falsification: delete the active .sidebar-count rule from iris-chrome.css / oxfoundry-chrome.css -> the badge falls back to --text-muted on --pm7-primary at ~1.1:1 -> RED.
func TestCanon_ActiveSidebarBadgeAA(t *testing.T) {
	pmBGDecl, pmFGDecl := pm7ActiveRuleValues(t)
	all := combos(t)
	for _, skin := range []string{"iris", "oxfoundry"} {
		sel, activeColor, fallbackColor := skinActiveBadgeDecl(t, skin)
		badgeDecl := activeColor
		if activeColor == "" {
			t.Errorf("%s: no .pm7-sidebar-item--active .sidebar-count rule in %s-chrome.css; badge falls back to %s", skin, skin, fallbackColor)
			badgeDecl = fallbackColor
		} else if !strings.Contains(sel, ":not(.collapsed)") {
			t.Errorf("%s: active badge rule %q is not scoped away from the collapsed rail", skin, sel)
		}
		for _, theme := range []string{"light", "dark"} {
			combo := skin + " " + theme
			tokens, ok := all[combo]
			if !ok {
				t.Fatalf("no %q combination", combo)
			}
			bg := mustHex(t, combo, tokens, pmBGDecl)
			fgDecl := badgeDecl
			if strings.EqualFold(fgDecl, "inherit") {
				fgDecl = pmFGDecl
			}
			fg := mustHex(t, combo, tokens, fgDecl)
			if fg == "" || bg == "" {
				continue
			}
			if r := wcagContrastRatio(fg, bg); r < 4.5 {
				t.Errorf("%s: active badge colour %s (%s, from %q) on the active fill %s (%s) = %.2f:1 < 4.5", combo, badgeDecl, fg, sel, pmBGDecl, bg, r)
			}
		}
	}
}
