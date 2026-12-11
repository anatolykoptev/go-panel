package resource_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/shell"
)

func oxfoundryRender(t *testing.T) string {
	t.Helper()
	return pageCSS(t, renderSkinned(t, skinPanel(shell.SkinOxfoundry, "")))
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
	html := renderSkinned(t, skinPanel(shell.SkinOxfoundry, ""))
	if !strings.Contains(html, `class="light" data-skin="oxfoundry"`) {
		t.Errorf("oxfoundry first visit must render light + data-skin; head: %.160s", html)
	}
	css := pageCSS(t, html)
	if strings.Contains(css, "Manrope") || strings.Contains(css, "manrope") {
		t.Error("oxfoundry uses Inter only and must not request Manrope")
	}
	if !strings.Contains(css, "inter-latin-wght-normal.woff2") {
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
		"--brand": "#0b5fd3", "--brand-soft": "#e6effc",
		"--text-primary": "#111418", "--text-secondary": "#2b3139", "--text-muted": "#59626e",
		"--text-faint": "#7d8794", "--track": "#e8ebef",
		"--positive": "#1c7a4a", "--negative": "#c0282d", "--warning": "#7a4a00",
	},
	dark: map[string]string{
		"--bg-base": "#111418", "--bg-raised": "#191c20", "--border": "#282c30",
		"--brand": "#5b9bf0", "--brand-soft": "#1b2c47",
		"--text-primary": "#e9ecef", "--text-secondary": "#b8bbbe", "--text-muted": "#9b9fa3",
		"--text-faint": "#6b7280", "--track": "#282c30",
		"--positive": "#63c795", "--negative": "#f27d80", "--warning": "#e8b04f",
	},
}}

// TestSkinOxfoundry_TokensMatchTheSpec holds the shipped tokens to the spec.
//
// Mutation: change the light --brand in shell/internal/assets/static/css/skins/oxfoundry*.css to #0b5fd4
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
// Mutation: set the light --text-muted to #9aa0b8 in shell/internal/assets/static/css/skins/oxfoundry*.css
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
// shell/internal/assets/static/css/skins/oxfoundry*.css -> RED.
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

var lastCompound = regexp.MustCompile(`[^\s>+~]+$`)

// buttonTwinsByAttr inverts components.ButtonClassTwins once: the attribute
// selector components.Button renders -> the legacy class it stands for, without
// the leading dot. Built from the component's tables, so a new Variant or Size
// reaches this guard on its own.
var buttonTwinsByAttr = func() map[string]string {
	twins := components.ButtonClassTwins()
	byAttr := make(map[string]string, len(twins))
	for legacy, attr := range twins {
		byAttr[attr] = strings.TrimPrefix(legacy, ".")
	}
	return byAttr
}()

// subjectClass is the first class of a selector's subject (its last compound),
// "" when the subject is a bare element. components.Button's attribute form
// names the same look as a legacy modifier, so `.btn[data-variant=primary]`
// answers "btn-primary" and `.btn[data-size=sm]` answers "btn-sm"; otherwise a
// twin would look like the bare `.btn` and every variant would match it.
func subjectClass(part string) string {
	subject := lastCompound.FindString(strings.TrimSpace(part))
	if legacy, ok := buttonTwinClass(subject); ok {
		return legacy
	}
	m := regexp.MustCompile(`\.([a-zA-Z][\w-]*)`).FindStringSubmatch(subject)
	if m == nil {
		return ""
	}
	return m[1]
}

// buttonTwinClass answers the legacy class a Button attribute selector stands
// for; the longest matching twin wins, so two selectors where one is a prefix of
// the other still resolve to the more specific look.
func buttonTwinClass(subject string) (string, bool) {
	legacy, longest := "", ""
	for attr, class := range buttonTwinsByAttr {
		if strings.HasPrefix(subject, attr) && len(attr) > len(longest) {
			legacy, longest = class, attr
		}
	}
	return legacy, longest != ""
}

// TestSkinOxfoundry_ForegroundOnlyRulesKeepTheirBackgrounds: a skin rule that
// sets only `color` on an element with its own background (a badge's tinted
// status fill) must still clear 4.5:1 on every background the base stylesheet
// gives that element or its variants (.badge, .badge-blue, ...).
//
// Mutation: restore `,:root[data-skin=oxfoundry] .card-focus .badge` to the
// `.card-focus a{color:var(--on-night)}` rule in shell/internal/assets/static/css/skins/oxfoundry*.css
// -> on-night text on the tinted badges (1.1-1.3:1) -> RED.
func TestSkinOxfoundry_ForegroundOnlyRulesKeepTheirBackgrounds(t *testing.T) {
	light, dark := oxfoundryThemes(t)
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(oxfoundryRender(t), "")
	base := styleRules(t)
	if v, _ := foregroundOnlyViolations(css, base, light, dark); len(v) > 0 {
		t.Errorf("foreground-only rules break contrast on their element's own background:\n%s", strings.Join(v, "\n"))
	}
	// the derivation itself must see the bug class: the rule the gate review
	// caught (on-night text on a badge's tinted fill) is reported.
	bad := "}:root[data-skin=oxfoundry] .card-focus .badge{color:var(--on-night)}" + css
	if v, n := foregroundOnlyViolations(bad, base, light, dark); len(v) == 0 || n == 0 {
		t.Error("the foreground-only check no longer catches on-night text on .badge")
	}
}

// foregroundOnlyViolations returns the failing pairs and how many were checked.
func foregroundOnlyViolations(css string, base []cssRule, light, dark map[string]string) (out []string, checked int) {
	for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
		if decl(m[2], "background") != "" || decl(m[2], "background-color") != "" {
			continue
		}
		fgv := strings.TrimSuffix(decl(m[2], "color"), "!important")
		if fgv == "" {
			continue
		}
		for _, part := range strings.Split(m[1], ",") {
			part = strings.TrimSpace(part)
			if !oxfoundrySel.MatchString(part) {
				continue
			}
			c := subjectClass(strings.TrimPrefix(part, ":root[data-skin=oxfoundry]"))
			if c == "" {
				continue
			}
			for _, r := range base {
				for _, bs := range strings.Split(r.sel, ",") {
					if sc := subjectClass(bs); sc != c && !strings.HasPrefix(sc, c+"-") {
						continue
					}
					bgv := decl(r.body, "background")
					for name, tokens := range map[string]map[string]string{"light": light, "dark": dark} {
						fg, ok1 := hex6(resolveColor(tokens, fgv))
						bg, ok2 := hex6(resolveColor(tokens, bgv))
						if !ok1 || !ok2 {
							continue
						}
						checked++
						if ratio := wcagContrastRatio(fg, bg); ratio < 4.5 {
							out = append(out, fmt.Sprintf("oxfoundry %s: rule %q colour %s on %s's %s = %.2f:1 < 4.5", name, part, fgv, bs, bgv, ratio))
						}
					}
				}
			}
		}
	}
	return out, checked
}

// TestSkinOxfoundry_StackedTablesKeepTheirCompactSpacing: the skin's desktop
// .crm-table padding/borders must not leak into the stacked mobile layout
// (.crm-table[data-stack]); the skin's mobile block restores the base values,
// read from the base stylesheet.
//
// Mutation: delete the `.crm-table[data-stack] td` line in the skin's
// max-width:767px block (shell/internal/assets/static/css/skins/oxfoundry*.css) -> RED.
func TestSkinOxfoundry_StackedTablesKeepTheirCompactSpacing(t *testing.T) {
	want := map[string][2]string{} // selector -> {property, base value}
	for _, r := range styleRules(t) {
		switch strings.TrimSpace(r.sel) {
		case ".crm-table[data-stack] thead th,.crm-table[data-stack] thead th:first-child":
			want["thead th"] = [2]string{"padding", decl(r.body, "padding")}
		case ".crm-table[data-stack] td,.crm-table[data-stack] td:first-child":
			want["td"] = [2]string{"padding", decl(r.body, "padding")}
		}
	}
	if len(want) != 2 {
		t.Fatalf("base stacked-table rules not found: %v", want)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(oxfoundryRender(t), "")
	loc := regexp.MustCompile(`@media\(max-width:767px\)\{\s*:root\[data-skin=oxfoundry\] \.crm-table\[data-stack\]`).FindStringIndex(css)
	if loc == nil {
		t.Fatal("skin mobile block does not start with the stacked-table restore")
	}
	mobile := css[loc[0]+1:]
	for sub, pv := range want {
		found := false
		for _, m := range ruleRe.FindAllStringSubmatch(mobile, -1) {
			hit := false
			for _, part := range strings.Split(m[1], ",") {
				hit = hit || strings.TrimSpace(part) == ":root[data-skin=oxfoundry] .crm-table[data-stack] "+sub
			}
			if !hit {
				continue
			}
			found = true
			if got := decl(m[2], pv[0]); got != pv[1] {
				t.Errorf("stacked %s %s = %q, base stylesheet says %q", sub, pv[0], got, pv[1])
			}
		}
		if !found {
			t.Errorf("skin mobile block does not restore stacked %s spacing", sub)
		}
	}
}

// TestSkinOxfoundry_AliasesReferenceTheirSource: roles that are the same colour
// or face as a canonical token are var() references, so one edit moves both.
//
// Mutation: write --font-display as a literal stack in the light block of
// shell/internal/assets/static/css/skins/oxfoundry*.css -> RED.
func TestSkinOxfoundry_AliasesReferenceTheirSource(t *testing.T) {
	body := oxfoundryRender(t)
	oLight := blockTokens(t, body, ":root[data-skin=oxfoundry]{")
	oDark := blockTokens(t, body, ":root.dark[data-skin=oxfoundry]{")
	for k, want := range map[string]string{
		"--font-display": "var(--font-sans)", "--brand-text": "var(--brand)", "--info": "var(--brand)",
		"--info-signal": "var(--brand)", "--info-bg": "var(--brand-soft)",
		"--pm7-primary": "var(--brand)",
	} {
		if got := oLight[k]; got != want {
			t.Errorf("light %s = %q, want %s", k, got, want)
		}
		if v, ok := oDark[k]; ok {
			t.Errorf("dark redefines alias %s = %q; it must follow its source", k, v)
		}
	}
}
