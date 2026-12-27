package components_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
)

func testLookup() components.LookupOpts {
	return components.LookupOpts{
		ID: "who", Name: "customer", Label: "Customer & Co", URL: "/find?x=1&y=2", Required: true, Attrs: controlExtras(),
		Found: components.LookupFound{Label: "Recent", Options: []components.LookupOption{{Value: `a"1`, Title: "<Harbour>", Detail: "Dana & Lee"}}},
	}
}

// TestLookup_NothingChosen: the text has a name of its own, so it is never taken for an
// id, and without a script the records are radio buttons that post one.
//
// Falsification: post the text as Name, let Attrs pass hx-target or value, or drop
// disabled from the empty choice.
func TestLookup_NothingChosen(t *testing.T) {
	html := render(t, components.Lookup(testLookup()))
	checkWrapper(t, html, `role="group" aria-label="Customer &amp; Co"`, " data-gp-required", `<div class="gp-lookup-chosen" hidden>`,
		`<input type="radio" name="customer" value="" disabled>`, `name="customer_text"`, `id="who"`, `autocomplete="off"`,
		`hx-get="/find?x=1&amp;y=2"`, `hx-target="next .gp-lookup-found"`, `hx-include="this"`,
		`<li data-gp-value="a&#34;1"><label><input type="radio" name="customer" value="a&#34;1"> <span>&lt;Harbour&gt;</span> <small>Dana &amp; Lee</small></label></li>`)
	for _, no := range []string{`hx-target="#result"`, " required", "gp-lookup-none", "<Harbour>"} {
		if strings.Contains(html, no) {
			t.Errorf("has %s: %s", no, html)
		}
	}
}

// Falsification: drop checked, offer "None" for a required record, or leave the reason of a
// refusal on the hidden text alone.
func TestLookup_Chosen(t *testing.T) {
	o := testLookup()
	o.Chosen = components.LookupOption{Value: "c7", Title: "A & B", Detail: "Dana"}
	html := render(t, components.Lookup(o))
	checkWrapper(t, html, `<div class="gp-lookup-chosen"><label><input type="radio" name="customer" value="c7" checked>`, `<span id="who-title">A &amp; B</span>`,
		`<button type="button" id="who-change" aria-labelledby="who-change who-title">Change</button>`)
	if strings.Contains(html, "gp-lookup-none") {
		t.Error("a required record can be left out")
	}
	o.Required, o.Change, o.None, o.SignedOut = false, "Another", "Nobody", "Come back"
	o.Attrs = templ.Attributes{"aria-describedby": "who-error"}
	checkWrapper(t, render(t, components.Lookup(o)), `aria-labelledby="who-change who-title" aria-describedby="who-error">`, `data-gp-signed-out="Come back"`, ">Another</button>", `<input type="radio" name="customer" value=""> <span>Nobody</span>`)
}

// TestLookupList: the answer to a search has no control of its own, as the form posts
// only the choice, and carries the words that a screen reader hears.
//
// Falsification: give the answer the radio buttons, or leave an empty answer silent.
func TestLookupList(t *testing.T) {
	one := []components.LookupOption{{Value: "1", Title: "One"}}
	for name, c := range map[string]struct {
		found components.LookupFound
		want  []string
	}{
		"some":        {components.LookupFound{Options: one}, []string{`<ul data-gp-says="1 found.">`, `<li data-gp-value="1"><label><span>One</span> </label></li>`}},
		"more":        {components.LookupFound{Options: one, Count: "One record", Note: "5 more"}, []string{`data-gp-says="One record. 5 more"`, `<p class="gp-lookup-note">5 more</p>`}},
		"none":        {components.LookupFound{Label: "Recent"}, []string{`<ul data-gp-says="Nothing found."></ul>`, `<p class="gp-lookup-note">Nothing found.</p>`}},
		"none, words": {components.LookupFound{Note: "No <such>"}, []string{`data-gp-says="No &lt;such&gt;"`, `>No &lt;such&gt;</p>`}},
	} {
		html := render(t, components.LookupList(c.found))
		checkWrapper(t, html, c.want...)
		if strings.Contains(html, "<input") || strings.Contains(html, "Recent") {
			t.Errorf("%s: %s", name, html)
		}
	}
}

// Falsification: return the id beside a text, or the text untrimmed.
func TestLookupPosted(t *testing.T) {
	for _, c := range []struct{ id, text, wantID, wantText string }{
		{"7", "", "7", ""},
		{"7", "  ", "7", ""},
		{"", " harbour ", "", "harbour"},
		{"7", "harbour", "", "harbour"}, // without a script the old choice is posted too
		{"", "", "", ""},
	} {
		id, text := components.LookupPosted(url.Values{"customer": {c.id}, components.LookupText("customer"): {c.text}}, "customer")
		if id != c.wantID || text != c.wantText {
			t.Errorf("%q, %q: got %q, %q", c.id, c.text, id, text)
		}
	}
}
