package components_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

func checkWrapper(t *testing.T, html string, want ...string) {
	t.Helper()
	if strings.Contains(html, "forged") {
		t.Errorf("owned attribute overridden: %s", html)
	}
	for _, part := range want {
		if !strings.Contains(html, part) {
			t.Errorf("missing %q in %s", part, html)
		}
	}
}

func controlExtras() templ.Attributes {
	return templ.Attributes{"CLASS": "forged", "Id": "forged", "NAME": "forged", "Type": "forged", "VALUE": "forged", "hx-target": "#result"}
}

// Falsification: flatten the groups or skip selected on grouped options.
func TestSelect_OptionGroups(t *testing.T) {
	html := render(t, components.Select(components.SelectOpts{
		ID: "stage", Name: "stage", Required: true, Autofocus: true, Attrs: controlExtras(),
		Options: []components.Option{{Label: "Choose", Disabled: true}},
		Groups: []components.OptionGroup{
			{Label: "A & B", Options: []components.Option{{Label: "<Open>", Value: "a&b", Selected: true}}},
			{Label: "Past", Disabled: true, Options: []components.Option{{Label: "Done", Value: "done"}}},
		},
	}))
	checkWrapper(t, html, `<select class="select"`, `id="stage"`, `name="stage"`, " required", " autofocus", `hx-target="#result"`,
		`<option value="" disabled>Choose</option><optgroup label="A &amp; B"><option value="a&amp;b" selected>&lt;Open&gt;</option></optgroup><optgroup label="Past" disabled><option value="done">Done</option></optgroup>`)
}

// Falsification: accept CHECKED from Attrs or drop the native checked binding.
func TestCheckbox_LabelAndState(t *testing.T) {
	attrs := controlExtras()
	attrs["CHECKED"] = "forged"
	o := components.CheckboxOpts{
		ID: "ping", Name: "ping", Label: "A & B", Value: "<yes>", Checked: true,
		Required: true, Autofocus: true,
		Attrs: attrs,
	}
	checkWrapper(t, render(t, components.Checkbox(o)),
		`<label class="label">`,
		`<input class="input" type="checkbox" checked`,
		`name="ping"`,
		`id="ping"`,
		`value="&lt;yes&gt;"`,
		`hx-target="#result"`, " required", " autofocus", `<span>A &amp; B</span></label>`)
	html := render(t, components.Checkbox(components.CheckboxOpts{Attrs: attrs}))
	checkWrapper(t, html, `type="checkbox"`)
	if strings.Contains(strings.ToLower(html), "checked") || strings.Contains(html, "<label") || strings.Contains(html, "value=") || attrs["CHECKED"] != "forged" {
		t.Errorf("unlabelled checkbox or original attrs changed: %s", html)
	}
}

// Falsification: put Value in an attribute or lose the leading line break to HTML parsing.
func TestTextarea_EscapedBody(t *testing.T) {
	o := components.TextareaOpts{
		ID: "memo", Name: "note", Value: "\n</textarea>&", Placeholder: "A & B", Rows: 3,
		Required: true, Autofocus: true,
		Attrs: controlExtras(),
	}
	checkWrapper(t, render(t, components.Textarea(o)),
		`<textarea class="textarea"`,
		`id="memo"`,
		`name="note"`,
		`placeholder="A &amp; B"`,
		`rows="3"`, " required", " autofocus", `hx-target="#result"`, ">\n\n&lt;/textarea&gt;&amp;</textarea>")
	o.Attrs["rows"] = "5"
	o.Value = "plain"
	checkWrapper(t, render(t, components.Textarea(o)), `rows="5"`, ">plain</textarea>")
	if html := render(t, components.Textarea(components.TextareaOpts{Rows: -1})); strings.Contains(html, "rows=") {
		t.Error(html)
	}
}

// Falsification: draw the line only after the press -> a screen reader does not hear it.
func TestCopyButton_SaysWhatCameOfIt(t *testing.T) {
	checkWrapper(t, render(t, components.CopyButton(components.CopyButtonOpts{Field: "link", Label: "Copy <it>", Copied: `"Done"`})),
		`<button class="btn"`, `type="button"`, `data-gp-copy="link"`, `Copy &lt;it&gt;`,
		`<span class="gp-copied" role="status" data-copied="&#34;Done&#34;" data-selected="Selected. Copy it from the field."></span>`)
}
