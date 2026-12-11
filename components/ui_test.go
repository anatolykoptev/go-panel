package components_test

import (
	"os"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

// TestButton_ClosedVariantOnly pins the closed-set rule: only a known Variant
// becomes markup. Falsification: emit the attribute from the raw Variant
// unconditionally -> the bogus case renders data-variant -> RED.
func TestButton_ClosedVariantOnly(t *testing.T) {
	bogus := render(t, components.Button(components.ButtonOpts{Variant: components.Variant(99)}))
	if strings.Contains(bogus, "data-variant") {
		t.Errorf("unknown Variant rendered data-variant:\n%s", bogus)
	}

	ghost := render(t, components.Button(components.ButtonOpts{Variant: components.VariantGhost}))
	if !strings.Contains(ghost, `data-variant="ghost"`) {
		t.Errorf("VariantGhost missing data-variant=\"ghost\":\n%s", ghost)
	}
}

// TestButton_SizeClosedSet: data-size appears only for sm and lg; the emitted
// value is the Size constant itself, not a second copy of the string.
func TestButton_SizeClosedSet(t *testing.T) {
	for _, tc := range []struct {
		size components.Size
		want string
	}{
		{components.SizeDefault, ""},
		{components.SizeSm, `data-size="sm"`},
		{components.SizeLg, `data-size="lg"`},
		{components.Size("huge"), ""},
	} {
		html := render(t, components.Button(components.ButtonOpts{Size: tc.size}))
		if got := strings.Contains(html, "data-size"); got != (tc.want != "") {
			t.Errorf("Size(%q): data-size present=%v, want %v:\n%s", tc.size, got, tc.want != "", html)
		}
		if tc.want != "" && !strings.Contains(html, tc.want) {
			t.Errorf("Size(%q): missing %s:\n%s", tc.size, tc.want, html)
		}
	}
}

// TestButton_HrefRendersLink: Href switches the element from <button> to <a>,
// keeping class="btn" and the data attributes; a disabled link carries
// aria-disabled and no href. Falsification: always render <button> -> RED.
func TestButton_HrefRendersLink(t *testing.T) {
	html := render(t, components.Button(components.ButtonOpts{
		Href:    "/admin/leads?status=open",
		Variant: components.VariantPrimary,
		Type:    "submit",
	}))
	for _, want := range []string{`<a`, `class="btn"`, `href="/admin/leads?status=open"`, `data-variant="primary"`} {
		if !strings.Contains(html, want) {
			t.Errorf("link missing %q:\n%s", want, html)
		}
	}
	for _, absent := range []string{"<button", "type="} {
		if strings.Contains(html, absent) {
			t.Errorf("link must not render %q:\n%s", absent, html)
		}
	}

	off := render(t, components.Button(components.ButtonOpts{Href: "/admin/x", Disabled: true}))
	if !strings.Contains(off, `aria-disabled="true"`) {
		t.Errorf("disabled link missing aria-disabled:\n%s", off)
	}
	if strings.Contains(off, `href=`) {
		t.Errorf("disabled link kept its href:\n%s", off)
	}
}

// TestButton_TypeIsClosed: an unknown Type never reaches the attribute.
func TestButton_TypeIsClosed(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"", `type="button"`},
		{"submit", `type="submit"`},
		{"bogus", `type="button"`},
	} {
		html := render(t, components.Button(components.ButtonOpts{Type: tc.in}))
		if !strings.Contains(html, tc.want) {
			t.Errorf("Type(%q): missing %s:\n%s", tc.in, tc.want, html)
		}
	}
}

// TestField_ErrorWiresARIA pins the help/error ids and role="alert", and the
// helper that feeds aria-describedby. Falsification: drop role="alert" or the
// -error suffix -> RED.
func TestField_ErrorWiresARIA(t *testing.T) {
	f := components.FieldOpts{
		ID:    "email",
		Label: "Email",
		Help:  "We never share it",
		Error: "Enter an email address",
	}
	html := render(t, components.Field(f))
	for _, want := range []string{
		`<p id="email-help" class="field-help">We never share it</p>`,
		`<p id="email-error" class="field-error" role="alert">Enter an email address</p>`,
		`<label for="email">Email`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("field missing %q:\n%s", want, html)
		}
	}

	if got, want := components.FieldDescribedBy(f), "email-help email-error"; got != want {
		t.Errorf("FieldDescribedBy = %q, want %q", got, want)
	}
	if !components.FieldInvalid(f) {
		t.Error("FieldInvalid = false with an error set")
	}

	if got := components.FieldDescribedBy(components.FieldOpts{ID: "x", Help: "h"}); got != "x-help" {
		t.Errorf("help-only FieldDescribedBy = %q, want %q", got, "x-help")
	}
	if got := components.FieldDescribedBy(components.FieldOpts{ID: "x"}); got != "" {
		t.Errorf("FieldDescribedBy with no help/error = %q, want empty", got)
	}
	if components.FieldInvalid(components.FieldOpts{ID: "x"}) {
		t.Error("FieldInvalid = true with no error set")
	}
}

// TestField_RequiredMarker: the marker is aria-hidden so a screen reader does
// not announce "star"; the label itself is the accessible name.
func TestField_RequiredMarker(t *testing.T) {
	html := render(t, components.Field(components.FieldOpts{ID: "email", Label: "Email", Required: true}))
	if !strings.Contains(html, `<span aria-hidden="true">*</span>`) {
		t.Errorf("required marker missing or not aria-hidden:\n%s", html)
	}
	plain := render(t, components.Field(components.FieldOpts{ID: "email", Label: "Email"}))
	if strings.Contains(plain, "aria-hidden") {
		t.Errorf("optional field rendered a marker:\n%s", plain)
	}
}

// TestInput_DefaultsToText: an empty Type is a text input; a set Type wins and
// Attrs is applied. Falsification: fall back to type="" -> RED.
func TestInput_DefaultsToText(t *testing.T) {
	html := render(t, components.Input(components.InputOpts{ID: "q", Name: "q"}))
	if !strings.Contains(html, `<input class="input" type="text"`) {
		t.Errorf("default input is not type=text:\n%s", html)
	}

	email := render(t, components.Input(components.InputOpts{
		Name:         "email",
		Type:         "email",
		Value:        "a@b.example",
		Autocomplete: "email",
		Required:     true,
		Attrs:        templ.Attributes{"aria-invalid": "true", "aria-describedby": "email-help"},
	}))
	for _, want := range []string{
		`class="input"`, `type="email"`, `name="email"`, `value="a@b.example"`,
		`autocomplete="email"`, ` required`, `aria-invalid="true"`, `aria-describedby="email-help"`,
	} {
		if !strings.Contains(email, want) {
			t.Errorf("input missing %q:\n%s", want, email)
		}
	}
}

// TestButton_AttrsCannotOverrideOwned: Button owns class, type, href, disabled,
// aria-disabled, data-variant and data-size. The component's attributes are
// built from the options first, and a caller's Attrs entry for an owned key is
// dropped case-insensitively, so a disabled link can never get its href back
// and the element never carries a second type or a second class.
// Falsification: merge o.Attrs last and unconditionally, or match keys
// case-sensitively -> the disabled link renders href="/x" and type="submit" -> RED.
func TestButton_AttrsCannotOverrideOwned(t *testing.T) {
	off := render(t, components.Button(components.ButtonOpts{
		Href:     "/admin/leads/1",
		Disabled: true,
		Attrs:    templ.Attributes{"HREF": "/x", "TYPE": "submit"},
	}))
	// Lowercased: a leaked attribute keeps its caller spelling ("HREF"), and
	// HTML attribute names are case-insensitive anyway.
	lowOff := strings.ToLower(off)
	if strings.Contains(lowOff, `href=`) {
		t.Errorf("disabled link got an href back from Attrs:\n%s", off)
	}
	if strings.Contains(lowOff, "type=") {
		t.Errorf("link got a type from Attrs:\n%s", off)
	}
	if n := strings.Count(off, "<a"); n != 1 {
		t.Errorf("disabled link rendered %d anchors, want exactly 1:\n%s", n, off)
	}
	if n := strings.Count(off, `aria-disabled="true"`); n != 1 {
		t.Errorf("disabled link has %d aria-disabled attributes, want 1:\n%s", n, off)
	}

	own := render(t, components.Button(components.ButtonOpts{
		Variant: components.VariantPrimary,
		Attrs: templ.Attributes{
			"class":         "other",
			"data-variant":  "ghost",
			"data-size":     "lg",
			"disabled":      true,
			"aria-disabled": "true",
			"hx-post":       "/x",
		},
	}))
	for _, want := range []string{`class="btn"`, `data-variant="primary"`, `hx-post="/x"`, `type="button"`} {
		if !strings.Contains(own, want) {
			t.Errorf("button lost its own %q:\n%s", want, own)
		}
	}
	for _, absent := range []string{"other", `data-variant="ghost"`, "data-size", "aria-disabled", " disabled"} {
		if strings.Contains(own, absent) {
			t.Errorf("Attrs overrode %q:\n%s", absent, own)
		}
	}
}

// TestInput_AttrsCannotOverrideOwned: Input owns class, id, name, type and
// value; an Attrs entry for them is dropped case-insensitively, so the escaped
// InputOpts values always win. Keys Input does not own belong to the caller.
func TestInput_AttrsCannotOverrideOwned(t *testing.T) {
	html := render(t, components.Input(components.InputOpts{
		ID:    "q",
		Name:  "q",
		Type:  "email",
		Value: "a@b.example",
		Attrs: templ.Attributes{
			"class":        "other",
			"ID":           "x",
			"NAME":         "y",
			"TYPE":         "hidden",
			"VALUE":        "z",
			"aria-invalid": "true",
		},
	}))
	low := strings.ToLower(html)
	for _, want := range []string{`<input class="input" type="email"`, `id="q"`, `name="q"`, `value="a@b.example"`, `aria-invalid="true"`} {
		if !strings.Contains(low, want) {
			t.Errorf("input lost its own %q:\n%s", want, html)
		}
	}
	for _, absent := range []string{"other", `id="x"`, `name="y"`, "hidden", `value="z"`} {
		if strings.Contains(low, absent) {
			t.Errorf("Attrs overrode %q:\n%s", absent, html)
		}
	}

	// A key Input does NOT own belongs to the caller: the option says required,
	// the caller's Attrs says false, and templ omits a false boolean attribute.
	optOut := render(t, components.Input(components.InputOpts{
		Name:     "q",
		Required: true,
		Attrs:    templ.Attributes{"required": false},
	}))
	if strings.Contains(strings.ToLower(optOut), "required") {
		t.Errorf("Required:true beat the caller's Attrs required=false:\n%s", optOut)
	}

	own := render(t, components.Input(components.InputOpts{
		Name:        "q",
		Placeholder: "search",
		Attrs:       templ.Attributes{"placeholder": "type here"},
	}))
	if !strings.Contains(own, `placeholder="type here"`) || strings.Contains(own, `placeholder="search"`) {
		t.Errorf("caller's placeholder did not win over the option:\n%s", own)
	}
}

// TestButton_VariantCSSHasALook pins every Variant Button can emit to a look in
// gp.css. The variant list is the production map (components/export_test.go),
// never a copy written here: gp.css draws each look once, under the legacy class
// and the data-variant attribute in the same selector list, and a value missing
// from there leaves the unlayered .btn rule in charge and the button renders
// transparent.
// Falsification: drop ", .btn[data-variant=primary]" from .btn-primary, or
// add a variantAttr entry with no selector -> RED.
func TestButton_VariantCSSHasALook(t *testing.T) {
	raw, err := os.ReadFile("../shell/internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	if len(components.VariantAttrForTest) == 0 {
		t.Fatal("VariantAttrForTest is empty; the CSS contract cannot be checked")
	}
	for v, value := range components.VariantAttrForTest {
		html := render(t, components.Button(components.ButtonOpts{Variant: v}))
		if want := `data-variant="` + value + `"`; !strings.Contains(html, want) {
			t.Errorf("Variant(%d) rendered no %s:\n%s", int(v), want, html)
		}
		if want := ".btn[data-variant=" + value + "]"; !strings.Contains(css, want) {
			t.Errorf("Variant(%d) emits data-variant=%q, but gp.css has no %s selector", int(v), value, want)
		}
	}
}
