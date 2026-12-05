package resource_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
)

func oxfoundryRender(t *testing.T) string {
	t.Helper()
	return renderSkinned(t, skinPanel(shell.SkinOxfoundry, ""))
}

// oxfoundryThemes returns the effective custom properties of the oxfoundry
// light and dark renditions, following the same cascade as irisThemes:
// graphite < graphite dark < oxfoundry light (both) < oxfoundry dark.
func oxfoundryThemes(t *testing.T) (light, dark map[string]string) {
	t.Helper()
	body := oxfoundryRender(t)
	gLight, gDark := blockTokens(t, body, ":root{"), blockTokens(t, body, ":root.dark{")
	oLight := blockTokens(t, body, ":root[data-skin=oxfoundry]{")
	oDark := blockTokens(t, body, ":root.dark[data-skin=oxfoundry]{")
	light, dark = map[string]string{}, map[string]string{}
	for _, m := range []map[string]string{gLight, oLight} {
		for k, v := range m {
			light[k] = v
		}
	}
	for _, m := range []map[string]string{gLight, gDark, oLight, oDark} {
		for k, v := range m {
			dark[k] = v
		}
	}
	return light, dark
}

// TestSkinOxfoundry_OffByDefault: the skin exists in the registry but no panel
// serves it unless it is chosen. A panel with no Skin, and one with an unknown
// Skin, emit no oxfoundry token, no data-skin and no font request.
//
// Mutation: make resolveSkin return SkinOxfoundry for "" (shell/chrome_state.go)
// -> the unskinned layout carries data-skin=oxfoundry -> RED.
func TestSkinOxfoundry_OffByDefault(t *testing.T) {
	for _, skin := range []string{"", "neon", shell.SkinGraphite, shell.SkinIris} {
		html := renderSkinned(t, skinPanel(skin, ""))
		for _, leak := range []string{"oxfoundry", "OxFoundry"} {
			if strings.Contains(html, leak) {
				t.Errorf("Skin=%q leaks %q into the page", skin, leak)
			}
		}
	}
	if got := shell.Skins()[0].Name; got != shell.SkinGraphite {
		t.Errorf("first registered skin = %q, want graphite (the default)", got)
	}
	s, ok := shell.LookupSkin(shell.SkinOxfoundry)
	if !ok || s.DefaultTheme != shell.ThemeLight {
		t.Fatalf("oxfoundry skin missing or not light by default: %+v", s)
	}
	html := oxfoundryRender(t)
	if !strings.Contains(html, `class="light" data-skin="oxfoundry"`) {
		t.Errorf("oxfoundry first visit must render light + data-skin; head: %.160s", html)
	}
	if strings.Contains(html, "Manrope") || strings.Contains(html, "manrope") {
		t.Error("oxfoundry uses Inter only and must not request Manrope")
	}
	if !strings.Contains(html, "inter-latin-wght-normal.woff2") {
		t.Error("oxfoundry page does not request Inter")
	}
	if login := getLogin(t, skinPanel(shell.SkinOxfoundry, "")); !strings.Contains(login, `data-skin="oxfoundry"`) {
		t.Error("login of an oxfoundry panel is not skinned")
	}
}

// specTokens is the approved design spec's colour table (§2 "Surfaces" and
// "Color roles"), written out literally: an oracle independent of the skin.
var specTokens = []struct{ light, dark map[string]string }{{
	light: map[string]string{
		"--bg-base": "#f2f4f7", "--bg-raised": "#ffffff", "--border": "#e4e7eb",
		"--accent": "#0b5fd3", "--accent-soft": "#e6effc",
		"--text-primary": "#111418", "--text-secondary": "#2b3139", "--text-muted": "#59626e",
		"--text-faint": "#7d8794", "--track": "#e8ebef",
		"--positive": "#1c7a4a", "--negative": "#c0282d", "--warning": "#7a4a00",
	},
	dark: map[string]string{
		"--bg-base": "#111418", "--bg-raised": "#191c20", "--border": "#282c30",
		"--accent": "#5b9bf0", "--accent-soft": "#1b2c47",
		"--text-primary": "#e9ecef", "--text-secondary": "#b8bbbe", "--text-muted": "#9b9fa3",
		"--text-faint": "#6b7280", "--track": "#282c30",
		"--positive": "#63c795", "--negative": "#f27d80", "--warning": "#e8b04f",
	},
}}

// TestSkinOxfoundry_TokensMatchTheSpec holds the shipped tokens to the spec.
//
// Mutation: change the light --accent in shell/skin_oxfoundry.templ to #0b5fd4
// -> RED.
func TestSkinOxfoundry_TokensMatchTheSpec(t *testing.T) {
	light, dark := oxfoundryThemes(t)
	for name, c := range map[string]struct {
		got, want map[string]string
	}{"light": {light, specTokens[0].light}, "dark": {dark, specTokens[0].dark}} {
		for k, want := range c.want {
			if got := strings.ToLower(c.got[k]); got != want {
				t.Errorf("oxfoundry %s %s = %q, spec says %s", name, k, got, want)
			}
		}
	}
	if r := resolveColor(light, "var(--radius-lg)"); r != ".875rem" {
		t.Errorf("group radius = %q, want .875rem (14px)", r)
	}
}

// TestSkinOxfoundry_ContrastAA: every text/background pair the skin's tokens
// can form, derived from the token set by irisPairs' naming rules, clears its
// WCAG minimum (4.5:1 text, 3:1 UI) in BOTH renditions.
//
// Mutation: set the light --text-muted to #9aa0b8 in shell/skin_oxfoundry.templ
// -> muted on canvas/tile/soft drops under 4.5 -> RED.
func TestSkinOxfoundry_ContrastAA(t *testing.T) {
	light, dark := oxfoundryThemes(t)
	total := 0
	for name, tokens := range map[string]map[string]string{"light": light, "dark": dark} {
		for _, p := range irisPairs(tokens) {
			fg, bg := mustHex(t, "oxfoundry "+name, tokens, tokRef(p.fg)), mustHex(t, "oxfoundry "+name, tokens, tokRef(p.bg))
			if fg == "" || bg == "" {
				continue
			}
			if p.why == "track" {
				continue // the spec fixes --track (#e8ebef / #282c30): a decorative groove behind the accent fill, whose own contrast is checked above
			}
			total++
			if r := wcagContrastRatio(fg, bg); r < p.min {
				t.Errorf("oxfoundry %s: %s (%s) on %s (%s) = %.2f:1 < %.1f (%s)", name, p.fg, fg, p.bg, bg, r, p.min, p.why)
			}
		}
	}
	if total < 100 {
		t.Fatalf("only %d oxfoundry pairs derived; the derivation no longer sees the token set", total)
	}
}

var oxfoundrySel = regexp.MustCompile(`^:root\[data-skin=oxfoundry\]`)

// TestSkinOxfoundry_RulesAreSentenceCaseAndTokenBound: no oxfoundry rule asks
// for uppercase, a monospace face or a font under 12px, none uses an undefined
// token, and every rule pairing a background with a colour clears 4.5:1 in both
// renditions.
//
// Mutation: add text-transform:uppercase to the `.badge` rule in
// shell/skin_oxfoundry.templ -> RED.
func TestSkinOxfoundry_RulesAreSentenceCaseAndTokenBound(t *testing.T) {
	body := oxfoundryRender(t)
	light, dark := oxfoundryThemes(t)
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(body, "")
	fs := regexp.MustCompile(`font-size\s*:\s*([0-9.]+)rem`)
	checked := 0
	for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
		sel := strings.TrimSpace(m[1])
		if !oxfoundrySel.MatchString(sel) || strings.HasSuffix(sel, "{") {
			continue
		}
		if strings.Contains(m[2], "text-transform:uppercase") || strings.Contains(m[2], "var(--font-mono)") {
			t.Errorf("oxfoundry rule %q asks for uppercase or mono", sel)
		}
		for _, f := range fs.FindAllStringSubmatch(m[2], -1) {
			if v := mustFloat(f[1]); v < 0.75 {
				t.Errorf("oxfoundry rule %q: font-size %srem < 12px", sel, f[1])
			}
		}
		for _, u := range varUse.FindAllStringSubmatch(m[2], -1) {
			if _, ok := light[u[1]]; !ok && !strings.HasPrefix(u[1], "--tone-") && !strings.HasPrefix(u[1], "--pm7-") {
				t.Errorf("oxfoundry rule %q uses undefined token %s", sel, u[1])
			}
		}
		bgv := decl(m[2], "background")
		if bgv == "" {
			bgv = decl(m[2], "background-color")
		}
		fgv := strings.TrimSuffix(decl(m[2], "color"), "!important")
		bgv = strings.TrimSuffix(bgv, "!important")
		if bgv == "" || fgv == "" {
			continue
		}
		for name, tokens := range map[string]map[string]string{"light": light, "dark": dark} {
			fg, ok1 := hex6(resolveColor(tokens, fgv))
			bg, ok2 := hex6(resolveColor(tokens, bgv))
			if !ok1 || !ok2 {
				continue
			}
			checked++
			if r := wcagContrastRatio(fg, bg); r < 4.5 {
				t.Errorf("oxfoundry %s: rule %q: color %s on %s = %.2f:1 < 4.5", name, sel, fgv, bgv, r)
			}
		}
	}
	if checked < 20 {
		t.Fatalf("only %d oxfoundry rule pairs checked", checked)
	}
}
