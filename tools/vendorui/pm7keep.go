package main

import (
	"fmt"
	"strings"
)

// pm7Keep is the set of pm7 classes go-panel and its consumers still use: the
// markup of shell/, resource/ and components/ (a test derives that list and
// fails when a used class has a rule upstream but is missing here), and the
// classes go-job, go-grad, go-nerv and oxanswer put on their own pages
// (pm7-input, pm7-card, pm7-card-content, pm7-select, pm7-button--sm, ...).
// pm7-button__6stars and star are the button sparkle: pm7.js adds the markup,
// these rules draw it on hover.
const pm7Keep = `pm7-button pm7-button--primary pm7-button--secondary pm7-button--outline
pm7-button--ghost pm7-button--destructive pm7-button--sm pm7-button__6stars star
pm7-card pm7-card-content pm7-checkbox pm7-input pm7-select
pm7-sidebar pm7-sidebar--static pm7-sidebar-overlay pm7-sidebar-item pm7-sidebar-item--active
pm7-menu-content pm7-menu-label`

// presetClasses resolves --classes: the name of a preset or a comma/space list.
func presetClasses(v string) []string {
	if v == "pm7keep" {
		v = pm7Keep
	}
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })
}

// pm7Options is the one definition of how static/pm7.css is made: the keep
// list, its custom properties in the gp-compat layer (see SplitVars) and every rule unlayered, and the var() fallbacks, which are
// the graphite-dark values of tokens.css plus --pm7-card, undefined upstream and
// read only by a selector go-panel's markup never matches. The Makefile reaches
// it as `keep --preset pm7`; the test that compares the committed file reaches
// it the same way.
func pm7Options(tokensCSS []byte) (KeepOptions, error) {
	fb, err := VarBlock(tokensCSS, ":root", ":root.dark")
	if err != nil {
		return KeepOptions{}, fmt.Errorf("pm7 preset: %w", err)
	}
	fb["--pm7-card"] = "transparent"
	return KeepOptions{Classes: presetClasses("pm7keep"), VarLayer: "gp-compat", Fallbacks: fb, Rewrites: pm7Rewrites}, nil
}

// pm7Rewrites: upstream paints the active sidebar item with the primary fill and
// a hard-coded #ffffff label. On a skin whose primary is light (iris dark #8b84ff,
// oxfoundry dark #5b9bf0) white is under 4.5:1; the skin's own
// --pm7-primary-foreground is the label colour for that fill. Same !important as
// upstream, only the value comes from the token.
var pm7Rewrites = [][2]string{{
	"background-color: var(--pm7-primary) !important;color: #ffffff !important;font-weight: 500",
	"background-color: var(--pm7-primary) !important;color: var(--pm7-primary-foreground) !important;font-weight: 500",
}}
