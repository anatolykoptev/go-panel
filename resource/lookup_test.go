package resource_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/csrf"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/tenant"
)

// lookupPanel has a form whose customer is c1, or any id at all as long as the store works.
func lookupPanel(t *testing.T, saved *map[string]string, change func(*resource.Writer)) func(method, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	res := writerResource(
		func(context.Context, tenant.Tenant, string) (map[string]string, error) {
			return map[string]string{"customer": "c1"}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, v map[string]string) error {
			*saved = v
			return nil
		})
	res.Writer.Form = resource.FormSpec{Fields: []resource.Field{{
		Key: "customer", Label: "Customer", Kind: resource.FieldLookup, Required: true,
		Search: func(_ context.Context, _ tenant.Tenant, text string) (components.LookupFound, error) {
			switch text {
			case "":
				return components.LookupFound{Label: "Recent", Options: []components.LookupOption{{Value: "c9", Title: "Ninth"}}}, nil
			case "broken":
				return components.LookupFound{}, errors.New("store")
			case "har":
				return components.LookupFound{Options: []components.LookupOption{{Value: "c1", Title: "Harbour <Studio>"}}, Note: "5 more"}, nil
			}
			return components.LookupFound{}, nil
		},
		Record: func(_ context.Context, _ tenant.Tenant, id string) (components.LookupOption, error) {
			switch id {
			case "c1":
				return components.LookupOption{Value: "c1", Title: "Harbour <Studio>", Detail: "Dana"}, nil
			case "broken":
				return components.LookupOption{}, errors.New("store")
			}
			return components.LookupOption{Title: "Somebody else's"}, resource.ErrDetailNotFound
		},
	}}}
	if change != nil {
		change(res.Writer)
	}
	p := newWriterPanel()
	resource.Register(p, res)
	cookie, _ := loginAndGetCookie(t, p)
	return func(method, path string, form url.Values) *httptest.ResponseRecorder {
		if form != nil {
			form.Set("_csrf", csrf.Issue(testCSRFKey, cookie, csrf.DefaultTTL))
		}
		req := httptest.NewRequestWithContext(t.Context(), method, "/admin/items/"+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookie})
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, req)
		return w
	}
}

// Falsification: drop withLookups from a form handler, show an unknown id as empty, or
// return the error of Search from withLookups.
func TestFieldLookup_Forms(t *testing.T) {
	do := lookupPanel(t, new(map[string]string), nil)
	fresh, edit := do(http.MethodGet, "new", nil).Body.String(), do(http.MethodGet, "7/edit", nil).Body.String()
	for _, want := range []string{`hx-get="/admin/items/new/lookup/customer"`, `id="field-customer"`, `name="customer_text"`, "Ninth", " data-gp-required"} {
		if !strings.Contains(fresh, want) {
			t.Errorf("a new form lacks %s", want)
		}
	}
	for _, want := range []string{`value="c1" checked`, "Harbour &lt;Studio&gt;", "Dana"} {
		if !strings.Contains(edit, want) {
			t.Errorf("an edit form lacks %s", want)
		}
	}
	gone := lookupPanel(t, new(map[string]string), func(w *resource.Writer) {
		w.Load = func(context.Context, tenant.Tenant, string) (map[string]string, error) {
			return map[string]string{"customer": "gone"}, nil
		}
	})(http.MethodGet, "7/edit", nil)
	if !strings.Contains(gone.Body.String(), `value="gone" checked`) {
		t.Error("a stored id without a record looks like an empty field")
	}
	down := lookupPanel(t, new(map[string]string), func(w *resource.Writer) {
		w.Form.Fields[0].Search = func(context.Context, tenant.Tenant, string) (components.LookupFound, error) {
			return components.LookupFound{}, errors.New("store")
		}
	})(http.MethodGet, "7/edit", nil)
	if down.Code != http.StatusOK || !strings.Contains(down.Body.String(), "Harbour &lt;Studio&gt;") {
		t.Errorf("a search that is down takes the form with it: %d", down.Code)
	}
}

// Falsification: render the found records with radio buttons, or answer a failed search
// with an empty list.
func TestFieldLookup_Search(t *testing.T) {
	do := lookupPanel(t, new(map[string]string), nil)
	for text, want := range map[string]string{"har": `<ul data-gp-says="1 found. 5 more"><li data-gp-value="c1">`, "zzz": "Nothing found."} {
		got := do(http.MethodGet, "new/lookup/customer?"+url.Values{"customer_text": {" " + text + " "}}.Encode(), nil)
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), want) || strings.Contains(got.Body.String(), "<input") {
			t.Errorf("%q: %d %s", text, got.Code, got.Body)
		}
	}
	none := lookupPanel(t, new(map[string]string), func(w *resource.Writer) {
		w.Form.Fields[0].Search = func(context.Context, tenant.Tenant, string) (components.LookupFound, error) {
			return components.LookupFound{}, nil
		}
	})(http.MethodGet, "new/lookup/customer?customer_text=", nil)
	if none.Code != http.StatusOK || none.Body.Len() > 0 {
		t.Errorf("nothing to suggest is said to be nothing found: %d %s", none.Code, none.Body)
	}
	if got := do(http.MethodGet, "new/lookup/customer?customer_text=broken", nil); got.Code != http.StatusInternalServerError {
		t.Errorf("a failed search answers %d", got.Code)
	}
}

// Falsification: drop checkLookups from saveHandler, or keep the text in Save's values.
func TestFieldLookup_Save(t *testing.T) {
	for name, c := range map[string]struct {
		id, text string
		code     int
		want     string
	}{
		"chosen":           {"c1", "", http.StatusSeeOther, ""},
		"text alone":       {"", "har", http.StatusUnprocessableEntity, "Choose one from the list"},
		"text over an id":  {"c1", "har", http.StatusUnprocessableEntity, `value="har"`},
		"nothing":          {"", "", http.StatusUnprocessableEntity, "Customer is required"},
		"no list":          {"", "broken", http.StatusUnprocessableEntity, "The search did not answer"},
		"unknown id":       {"c2", "", http.StatusUnprocessableEntity, "Customer is not a valid choice"},
		"the store failed": {"broken", "", http.StatusInternalServerError, ""},
	} {
		var saved map[string]string
		got := lookupPanel(t, &saved, nil)(http.MethodPost, "new/save", url.Values{"customer": {c.id}, "customer_text": {c.text}})
		if got.Code != c.code || !strings.Contains(got.Body.String(), c.want) {
			t.Errorf("%s: %d, no %q", name, got.Code, c.want)
		}
		if ok := c.code == http.StatusSeeOther; ok != (saved != nil) || ok && (len(saved) != 1 || saved["customer"] != "c1") {
			t.Errorf("%s: Save got %v", name, saved)
		}
		if c.code == http.StatusUnprocessableEntity {
			for _, want := range []string{` data-gp-page="/admin/items/new"`, `id="field-customer-error"`, `aria-describedby="field-customer-error"`} {
				if !strings.Contains(got.Body.String(), want) {
					t.Errorf("%s: the refused form lacks %s", name, want)
				}
			}
		}
		if strings.Contains(got.Body.String(), "Somebody else") {
			t.Errorf("%s: a refused record is shown by name", name)
		}
		if c.text == "har" && !strings.Contains(got.Body.String(), `<input type="radio" name="customer" value="c1">`) {
			t.Errorf("%s: the refused form does not show what matches", name)
		}
	}
	// A record chosen by the server leaves nothing to refuse.
	var saved map[string]string
	do := lookupPanel(t, &saved, func(w *resource.Writer) {
		w.PresetValues = func(context.Context, tenant.Tenant) (map[string]string, error) {
			return map[string]string{"customer": "c1"}, nil
		}
	})
	if got := do(http.MethodPost, "new/save", url.Values{"customer_text": {"har"}}); got.Code != http.StatusSeeOther || saved["customer"] != "c1" || len(saved) != 1 {
		t.Errorf("preset: %d %v", got.Code, saved)
	}
}

// Falsification: drop either check from FormSpec.Valid.
func TestFieldLookup_Valid(t *testing.T) {
	search := func(context.Context, tenant.Tenant, string) (components.LookupFound, error) {
		return components.LookupFound{}, nil
	}
	record := func(context.Context, tenant.Tenant, string) (components.LookupOption, error) {
		return components.LookupOption{}, nil
	}
	who := resource.Field{Key: "who", Label: "Who", Kind: resource.FieldLookup, Search: search, Record: record}
	noRecord := who
	noRecord.Record = nil
	text := resource.Field{Key: "who_text", Label: "Text"}
	for name, c := range map[string]struct {
		fields []resource.Field
		ok     bool
	}{"good": {[]resource.Field{who}, true}, "no Record": {[]resource.Field{noRecord}, false}, "a field under the text's name": {[]resource.Field{text, who}, false}} {
		if err := (resource.FormSpec{Fields: c.fields}).Valid(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
