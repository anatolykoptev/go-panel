// form_style_internal_test.go — the create/edit form carries no static inline
// style: every style form.templ used to emit is a gp-form-* class in gp.css.
// The HTTP tests cannot tell a class from an inline style that happens to
// render the same, so the form components are rendered directly (the shell
// around them still emits styles of its own, which are not this form's).
package resource

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/locale"
)

// renderFormParts renders the form page content a create and an edit are made
// of, for the whole tree at once: a create (no switcher), a default-locale
// edit (switcher, every field) and a secondary-locale edit (switcher plus
// hint, translatable fields only). One render alone would leave the other
// branches unchecked. Together they cover every field kind, a required
// field, a field error, a field help text and the locale badge.
func renderFormParts(t *testing.T) string {
	t.Helper()
	locales, err := locale.NewSet("en", "en", "es")
	if err != nil {
		t.Fatalf("locale.NewSet: %v", err)
	}
	res := Resource{
		Name:  "items",
		Title: "Items",
		Writer: &Writer{Form: FormSpec{Fields: []Field{
			{Key: "name", Label: "Name", Kind: FieldText, Required: true, Translatable: true, Help: "Shown in lists"},
			{Key: "qty", Label: "Quantity", Kind: FieldNumber},
			{Key: "day", Label: "Day", Kind: FieldDate},
			{Key: "at", Label: "Moment", Kind: FieldDateTime},
			{Key: "body", Label: "Body", Kind: FieldTextarea, Translatable: true},
			{Key: "meta", Label: "Data", Kind: FieldJSON},
			{Key: "kind", Label: "Kind", Kind: FieldSelect, Options: []Option{{Value: "a", Label: "First"}}},
			{Key: "flag", Label: "Flag", Kind: FieldCheckbox},
		}}},
	}
	values := map[string]string{
		"name": "Item", "qty": "2", "day": "2026-01-01", "at": "2026-01-01T10:00",
		"body": "Text", "meta": "{}", "kind": "a", "flag": "true",
	}
	parts := []struct {
		name string
		data formPageData
	}{
		{"create", formPageData{
			Resource: res, Values: map[string]string{}, CSRFToken: "csrf-token",
			BasePath: "/admin", Locales: locales, ActiveLocale: "en",
			Errors: formErrors{"qty": "Quantity must be a number"},
		}},
		{"edit", formPageData{
			Resource: res, ID: "1", Values: values, CSRFToken: "csrf-token",
			BasePath: "/admin", Locales: locales, ActiveLocale: "en",
		}},
		{"edit secondary locale", formPageData{
			Resource: res, ID: "1", Values: values, CSRFToken: "csrf-token",
			BasePath: "/admin", Locales: locales, ActiveLocale: "es",
		}},
	}
	var buf bytes.Buffer
	for _, p := range parts {
		if err := formPageContent(p.data).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", p.name, err)
		}
	}
	return buf.String()
}

// Falsification: putting back any one inline style in resource/form.templ
// (e.g. style="max-width:40rem" on the <form>) -> RED.
func TestForm_NoStaticInlineStyle(t *testing.T) {
	body := renderFormParts(t)
	if i := strings.Index(body, `style="`); i >= 0 {
		end := min(i+120, len(body))
		t.Errorf("the form carries a static inline style at %d: %s", i, body[i:end])
	}
	// Every branch that used to carry a style must still be in the render,
	// under its gp-form-* class — otherwise the assertion above passes
	// vacuously on a branch that stopped rendering.
	for _, want := range []string{
		`class="gp-form"`, "gp-form-back", "gp-form-actions", `<a class="btn" href="/admin/items" data-variant="secondary">Cancel</a>`,
		"gp-form-locale-tabs", `class="gp-form-locale-tab--current"`, `class="gp-form-locale-tab"`,
		"gp-form-locale-hint", "gp-form-field", "gp-form-label", "gp-form-required",
		"gp-form-locale-badge", "gp-form-textarea", "gp-form-json",
		`class="gp-form-check"`, "gp-form-check-label", "gp-form-error", "gp-form-help",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the form no longer renders %q; its branch is unchecked:\n%s", want, body)
		}
	}
	for _, want := range []string{
		`name="name"`, `name="qty"`, `name="day"`, `name="at"`,
		`name="body"`, `name="meta"`, `name="kind"`, `name="flag"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the form no longer renders field %s:\n%s", want, body)
		}
	}
}
