package components_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

func withBody(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(templ.WithChildren(t.Context(), components.Badge(components.ToneGreen, "Body")), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Falsification: omit the body slot, header action or compact size filter.
func TestCard_Slots(t *testing.T) {
	o := components.CardOpts{Title: "<Title>", Subtitle: "A & B", Size: components.SizeSm,
		Action: components.Badge(components.ToneBlue, "Action"), Footer: components.Badge(components.ToneGray, "Footer"),
		Attrs: templ.Attributes{"CLASS": "forged", "Data-Size": "forged", "id": "summary"}}
	checkWrapper(t, withBody(t, components.Card(o)),
		`<div class="card" data-size="sm" id="summary">`,
		`<header><h3>&lt;Title&gt;</h3><p>A &amp; B</p>`,
		`<div class="card-action"><span`,
		`>Action</span></div></header><section><span`,
		`>Body</span></section><footer><span`,
		`>Footer</span></footer>`)
	checkWrapper(t, render(t, components.Card(components.CardOpts{Size: "bogus", Attrs: o.Attrs})),
		`<div class="card" id="summary"><section></section></div>`)
}

// Falsification: forward every Button variant or announce ordinary status text as an alert.
func TestAlert_Announcement(t *testing.T) {
	o := components.AlertOpts{
		Title: "<Stop>", Variant: components.VariantDanger,
		Attrs: templ.Attributes{"CLASS": "forged", "ROLE": "forged", "data-VARIANT": "forged", "id": "msg"},
	}
	checkWrapper(t, withBody(t, components.Alert(o)),
		`class="alert" role="alert" data-variant="destructive" id="msg"`,
		`<strong>&lt;Stop&gt;</strong><div><span`,
		`>Body</span></div>`)
	for _, v := range []components.Variant{0, components.VariantPrimary, 99} {
		checkWrapper(t, render(t, components.Alert(components.AlertOpts{Variant: v, Attrs: o.Attrs})),
			`class="alert" role="status" id="msg"><div></div>`)
	}
}

// Falsification: trust Href, remove aria-current or render a tablist instead of links.
func TestTabsNav_PageLinks(t *testing.T) {
	html := render(t, components.TabsNav(components.TabsNavOpts{
		Label: "A & B",
		Attrs: templ.Attributes{"Class": "forged", "ROLE": "forged", "ARIA-Label": "forged", "hx-boost": "true"},
		Tabs:  []components.Tab{{Label: "<Now>", Href: "/now?a=1&b=2", Current: true}, {Label: "Later", Href: "javascript:alert(1)"}}}))
	checkWrapper(t, html,
		`<nav class="tabs gp-tabs-nav" aria-label="A &amp; B" hx-boost="true">`,
		`<a href="/now?a=1&amp;b=2" aria-current="page">&lt;Now&gt;</a>`,
		`TemplFailedSanitizationURL">Later</a>`)
	if strings.Count(html, "aria-current") != 1 || strings.Contains(html, "javascript:") || render(t, components.TabsNav(components.TabsNavOpts{})) != "" {
		t.Error(html)
	}
}
