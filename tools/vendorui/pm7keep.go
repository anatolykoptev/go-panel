package main

import "strings"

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
