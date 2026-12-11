package components_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

// TestButton_ClosedVariantOnly pins the closed-set rule: only a known Variant
// becomes markup. Falsification: emit string(o.Variant) unconditionally -> the
// bogus case renders data-variant="bogus" -> RED.
func TestButton_ClosedVariantOnly(t *testing.T) {
	bogus := render(t, components.Button(components.ButtonOpts{Variant: components.Variant("bogus")}))
	if strings.Contains(bogus, "data-variant") {
		t.Errorf("unknown Variant rendered data-variant:\n%s", bogus)
	}

	ghost := render(t, components.Button(components.ButtonOpts{Variant: components.VariantGhost}))
	if !strings.Contains(ghost, `data-variant="ghost"`) {
		t.Errorf("VariantGhost missing data-variant=\"ghost\":\n%s", ghost)
	}
}

// TestButton_SizeClosedSet: data-size appears only for sm, lg and icon.
func TestButton_SizeClosedSet(t *testing.T) {
	for _, tc := range []struct {
		size components.Size
		want string
	}{
		{components.SizeDefault, ""},
		{components.SizeSm, `data-size="sm"`},
		{components.SizeLg, `data-size="lg"`},
		{components.SizeIcon, `data-size="icon"`},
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
