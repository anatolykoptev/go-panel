package resource

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/auth"
	"golang.org/x/net/html"
)

// Falsification: omitting either deletion carries stale sort parameters into the next page.
func TestUnsortedPageNavigation(t *testing.T) {
	d := listPageData{Selected: url.Values{"sort": {"name"}, "dir": {"desc"}}}
	if got := d.navigation().pageQuery(2); got != "?page=2" {
		t.Errorf("unsorted page link retained sort parameters: %s", got)
	}
}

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
		Resource: Resource{Name: "items", Title: "Items", Writer: &Writer{}},
		BasePath: "/admin",
		Paging:   listPagination(url.Values{"per_page": {"1"}}),
		Total:    2,
	}))
	if !strings.Contains(listBody, `class="page-link"`) {
		t.Error("missing list pagination controls")
	}

	for name, body := range map[string]string{
		"create": createBody, "edit": editErrBody, "list": listBody, "settings": settingsBody,
	} {
		for _, legacy := range []string{"pm7-input", "pm7-button", "pm7-checkbox"} {
			if strings.Contains(body, legacy) {
				t.Errorf("the %s still emits the legacy class %q; controls are components or Basecoat classes:\n%s", name, legacy, body)
			}
		}
		doc, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var primary, invalid, passwords int
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			a := controlAttrs(n)
			if a["data-variant"] == "primary" && a["class"] == "btn" {
				primary++
				if name == "list" {
					if n.Data != "a" || a["href"] != "/admin/items/new" {
						t.Errorf("New link: %v", a)
					}
				} else if n.Data != "button" || a["type"] != "submit" {
					t.Errorf("%s submit: %v", name, a)
				}
			}
			if v, ok := a["aria-invalid"]; ok {
				invalid++
				if v != "true" || n.Data != "input" || a["id"] != "field-qty" {
					t.Errorf("%s: unexpected invalid control %v", name, a)
				}
			}
			if a["type"] == "password" {
				passwords++
				auto := "new-password"
				if a["name"] == "current_password" {
					auto = "current-password"
				}
				_, required := a["required"]
				if !required || a["class"] != "input" || a["autocomplete"] != auto || a["maxlength"] != "256" {
					t.Errorf("password constraints: %v", a)
				}
				if a["id"] == "pw-new" && (a["minlength"] != itoa(auth.MinPasswordLength) || a["aria-describedby"] != "pw-new-hint") {
					t.Errorf("new password hint: %v", a)
				}
			}
		}
		if primary == 0 {
			t.Errorf("%s: missing primary action", name)
		}
		if (name == "create" || name == "edit") && invalid != 1 {
			t.Errorf("%s: got %d invalid controls", name, invalid)
		}
		if name == "settings" && passwords != 4 {
			t.Errorf("got %d password controls", passwords)
		}
	}
}

func controlAttrs(n *html.Node) map[string]string {
	a := make(map[string]string, len(n.Attr))
	for _, attr := range n.Attr {
		a[attr.Key] = attr.Val
	}
	return a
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
		for _, pair := range pairs {
			found := false
			for _, m := range ruleRe.FindAllStringSubmatch(css, -1) {
				selectors := strings.Split(m[1], ",")
				for i := range selectors {
					selectors[i] = strings.TrimSpace(selectors[i])
				}
				for _, sel := range selectors {
					if !strings.Contains(sel, pair[0]) {
						continue
					}
					found = true
					twin := strings.Replace(sel, pair[0], pair[1], 1)
					// Leave the checked state to Basecoat in every skin.
					if strings.HasSuffix(sel, "input.pm7-input") {
						twin += ":not([type=checkbox])"
					}
					if !slices.Contains(selectors, twin) {
						t.Errorf("%s: missing %q alongside %q", path, twin, sel)
					}
				}
			}
			if !found {
				t.Errorf("%s: no compatibility rules for %s", path, pair[0])
			}
		}
	}
}

// Falsification: revert the date placeholder, checkbox required/invalid, or select prompt in formField.
func TestControls_FieldState(t *testing.T) {
	const hint = `Choose "one" & confirm`
	for _, tc := range []struct {
		kind            FieldKind
		tag, typ, value string
	}{
		{FieldText, "input", "text", `A & "B"`},
		{FieldNumber, "input", "number", "42"},
		{FieldDate, "input", "date", "2026-12-14"},
		{FieldDateTime, "input", "datetime-local", "2026-12-14T10:20"},
		{FieldTextarea, "textarea", "", "a < b\n& c"},
		{FieldJSON, "textarea", "", `{"key":"<&>"}`},
		{FieldSelect, "select", "", "b"},
		{FieldCheckbox, "input", "checkbox", "on"},
	} {
		t.Run(tc.tag+tc.typ+itoa(int(tc.kind)), func(t *testing.T) {
			for _, state := range []struct {
				required bool
				errMsg   string
			}{{true, ""}, {false, "Invalid"}, {true, "Invalid"}, {false, ""}} {
				required, errMsg := state.required, state.errMsg
				f := Field{Key: "x", Label: "Example", Kind: tc.kind, Required: required, Placeholder: hint}
				if tc.kind == FieldSelect {
					f.Options = []Option{{"a", "First"}, {"b", "Second"}}
				}
				var buf bytes.Buffer
				if err := formField(f, tc.value, errMsg, "").Render(t.Context(), &buf); err != nil {
					t.Fatal(err)
				}
				doc, err := html.Parse(&buf)
				if err != nil {
					t.Fatal(err)
				}
				var control *html.Node
				var attrs map[string]string
				labels := 0
				for n := range doc.Descendants() {
					if n.Data == "label" {
						labels++
					}
					if n.Data != tc.tag || n.Type != html.ElementNode {
						continue
					}
					control = n
					attrs = controlAttrs(n)
				}
				if control == nil || labels != 1 {
					t.Fatalf("control missing or label count %d", labels)
				}
				_, req := attrs["required"]
				invalid, present := attrs["aria-invalid"]
				if attrs["id"] != "field-x" || attrs["name"] != "x" || attrs["type"] != tc.typ ||
					!slices.Contains(strings.Fields(attrs["class"]), tc.tag) {
					t.Errorf("wrong control: %v", attrs)
				}
				if req != required || present != (errMsg != "") || present && invalid != "true" {
					t.Errorf("incorrect attributes: %v", attrs)
				}
				switch tc.kind {
				case FieldSelect:
					var prompt, selected string
					for opt := range control.ChildNodes() {
						if opt.Data != "option" {
							continue
						}
						option := controlAttrs(opt)
						value := option["value"]
						_, active := option["selected"]
						if value == "" && opt.FirstChild != nil {
							prompt = opt.FirstChild.Data
						}
						if active {
							selected = value
						}
					}
					if prompt != hint || selected != tc.value {
						t.Errorf("prompt %q, selection %q", prompt, selected)
					}
				case FieldCheckbox:
					if _, ok := attrs["checked"]; !ok || attrs["value"] != "true" {
						t.Errorf("lost checked value: %v", attrs)
					}
					found := false
					for n := range control.Parent.Descendants() {
						if n.Type == html.TextNode && n.Data == hint {
							found = true
						}
					}
					if !found {
						t.Error("missing checkbox hint")
					}
				default:
					value := attrs["value"]
					if tc.tag == "textarea" && control.FirstChild != nil {
						value = control.FirstChild.Data
					}
					if value != tc.value || attrs["placeholder"] != hint {
						t.Errorf("value %q, placeholder %q", value, attrs["placeholder"])
					}
				}
			}
		})
	}
}

// Falsification: accept a required unchecked box or invert the "0" comparison in validateCheckbox.
func TestControls_RequiredCheckbox(t *testing.T) {
	fields := []Field{{Kind: FieldCheckbox, Key: "flag", Label: "Flag", Required: true}}
	for value, checked := range map[string]bool{"": false, "false": false, "0": false, "on": true, "1": true, "true": true} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
		if value != "" {
			req.Form = url.Values{"flag": {value}}
		}
		var buf bytes.Buffer
		if err := formField(fields[0], value, "", "").Render(t.Context(), &buf); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), " checked") != checked {
			t.Errorf("flag=%q: %s", value, buf.String())
		}
		values := collectFormValues(req, fields)
		errs := validateFields(DefaultStrings(), fields, values)
		if (values["flag"] == "true") != checked || (errs["flag"] == "") != checked {
			t.Errorf("flag=%q: values %v, errors %v", value, values, errs)
		}
	}
	fields[0].Required = false
	for _, value := range []string{"false", "0", "invalid"} {
		errs := validateFields(DefaultStrings(), fields, map[string]string{"flag": value})
		if (errs["flag"] != "") != (value == "invalid") {
			t.Errorf("optional flag=%q: errors %v", value, errs)
		}
	}
}
