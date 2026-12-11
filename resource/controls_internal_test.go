// controls_internal_test.go — the create/edit form, the settings password
// page and the list "New" button are components pages: their buttons and
// text inputs come from components.Button / components.Input, the controls
// without a component yet carry the Basecoat class instead of pm7, and the
// panel CSS keeps the pm7 selectors consumers still use twinned with the
// Basecoat ones. Visible only in the rendered markup and the stylesheets,
// so pinned here by rendering the templates directly (see
// form_style_internal_test.go, settings_style_internal_test.go and
// totp_style_internal_test.go for the helpers this reuses).
package resource

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// Falsification: put class="pm7-input" or class="pm7-button pm7-button--primary" back on a form, settings or list ("New") control -> RED.
func TestControls_NoPM7Classes(t *testing.T) {
	render := func(name string, comp templ.Component) string {
		t.Helper()
		var buf bytes.Buffer
		if err := comp.Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		return buf.String()
	}
	// invalidTag returns the <input ...> tag carrying aria-invalid="true".
	invalidTag := func(body string) string {
		i := strings.Index(body, `aria-invalid="true"`)
		if i < 0 {
			return ""
		}
		start := strings.LastIndex(body[:i], "<input")
		end := strings.Index(body[i:], ">")
		if start < 0 || end < 0 {
			return ""
		}
		return body[start : i+end]
	}

	// The helper renders a create, a default-locale edit and a
	// secondary-locale edit covering every field kind, with its one field
	// error on qty.
	createBody := renderFormParts(t)
	// An edit form whose only field error is on qty.
	editResource := Resource{
		Name:  "items",
		Title: "Items",
		Writer: &Writer{Form: FormSpec{Fields: []Field{
			{Key: "name", Label: "Name", Kind: FieldText, Required: true},
			{Key: "qty", Label: "Quantity", Kind: FieldNumber},
		}}},
	}
	editErrBody := render("edit form with field error", formPageContent(formPageData{
		Resource:  editResource,
		ID:        "1",
		Values:    map[string]string{"name": "Item", "qty": "x"},
		Errors:    formErrors{"qty": "Quantity must be a number"},
		CSRFToken: "csrf-token",
		BasePath:  "/admin",
	}))
	// The settings security parts include the change-password page.
	settingsBody := renderSecurityParts(t)
	listBody := render("list page", listPageContent(listPageData{
		Resource:   Resource{Name: "items", Title: "Items", Writer: &Writer{}},
		BasePath:   "/admin",
		Page:       1,
		PageSize:   20,
		TotalPages: 1,
	}))

	bodies := map[string]string{
		"create form":            createBody,
		"edit form with error":   editErrBody,
		"settings password page": settingsBody,
		"list page":              listBody,
	}
	for name, body := range bodies {
		for _, legacy := range []string{"pm7-input", "pm7-button", "pm7-checkbox"} {
			if strings.Contains(body, legacy) {
				t.Errorf("the %s still emits the legacy class %q; controls are components or Basecoat classes:\n%s", name, legacy, body)
			}
		}
	}
	for name, body := range map[string]string{"form": createBody, "list": listBody} {
		if !strings.Contains(body, `data-variant="primary"`) {
			t.Errorf("the %s render lacks data-variant=\"primary\"; its button is not components.Button:\n%s", name, body)
		}
	}
	// aria-invalid="true" appears exactly once in each errored render, and
	// on the errored field's own input (qty) — never on a clean field.
	for name, body := range map[string]string{"create form": createBody, "edit form with error": editErrBody} {
		if n := strings.Count(body, `aria-invalid="true"`); n != 1 {
			t.Errorf("the %s render has %d aria-invalid=\"true\", want exactly 1 (on qty):\n%s", name, n, body)
			continue
		}
		if tag := invalidTag(body); !strings.Contains(tag, `id="field-qty"`) {
			t.Errorf("the %s render's aria-invalid is not on the qty input, it is on: %s", name, tag)
		}
	}
}

// Falsification: drop input.input (likewise select.select / textarea.textarea) from a shared input rule in gp.css or in a skin chrome file -> RED.
func TestCSS_InputTwins(t *testing.T) {
	commentRe := regexp.MustCompile(`(?s)/\*.*?\*/`)
	ruleRe := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	pairs := [][2]string{
		{"input.pm7-input", "input.input"},
		{"select.pm7-input", "select.select"},
		{"textarea.pm7-input", "textarea.textarea"},
	}
	for _, path := range []string{
		"../shell/internal/assets/static/css/gp.css",
		"../shell/internal/assets/static/css/skins/iris-chrome.css",
		"../shell/internal/assets/static/css/skins/oxfoundry-chrome.css",
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		css := commentRe.ReplaceAllString(string(b), "")
		checked := 0
		for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
			sel := strings.TrimSpace(m[1])
			for _, pair := range pairs {
				if !strings.Contains(sel, pair[0]) {
					continue
				}
				checked++
				if !strings.Contains(sel, pair[1]) {
					t.Errorf("%s: selector list %q contains %s without its %s twin", path, sel, pair[0], pair[1])
				}
			}
		}
		if checked == 0 {
			t.Errorf("%s: no pm7-input selector lists found; the rule parser no longer matches the stylesheet", path)
		}
	}
}
