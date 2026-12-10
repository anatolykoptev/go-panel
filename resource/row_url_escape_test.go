package resource_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/tenant"
)

const (
	reservedRowID        = "a/b?x#y"
	reservedRowIDEscaped = "a%2Fb%3Fx%23y"
)

func renderEditForm(t *testing.T, p *resource.Panel, cookieVal, id string) string {
	t.Helper()
	w := getForm(t, p, cookieVal, "/admin/items/"+id+"/edit")
	if w.Code != http.StatusOK {
		t.Fatalf("GET edit form: status %d\nbody: %s", w.Code, w.Body.String())
	}
	return w.Body.String()
}

// Mutation: revert saveURL in resource/form.templ to
// `d.BasePath + "/" + d.Resource.Name + "/" + d.ID + "/save"` → RED.
func TestEditFormSaveURL_EscapesAReservedCharacterID(t *testing.T) {
	p := newLocalePanel(t, mustSet(t, "en", "en", "es"))
	resource.Register(p, localeWriterResource(loadAll, noopSave))
	cookieVal, _ := loginAndGetCookie(t, p)

	body := renderEditForm(t, p, cookieVal, reservedRowIDEscaped)
	if !strings.Contains(body, `action="/admin/items/a%2Fb%3Fx%23y/save?locale=en"`) {
		t.Error("the edit form posts the id raw; an id containing '/' or '?' builds a save URL " +
			"that never reaches this row's save route")
	}
	if strings.Contains(body, "/admin/items/a/b") {
		t.Error("the raw id leaked into the edit form's save action")
	}
}

// Mutation: revert localeTabURL in resource/form.templ to
// `d.BasePath + "/" + d.Resource.Name + "/" + d.ID + "/edit?locale=" + string(loc)` → RED.
func TestLocaleTabURL_EscapesAReservedCharacterID(t *testing.T) {
	p := newLocalePanel(t, mustSet(t, "en", "en", "es"))
	resource.Register(p, localeWriterResource(loadAll, noopSave))
	cookieVal, _ := loginAndGetCookie(t, p)

	body := renderEditForm(t, p, cookieVal, reservedRowIDEscaped)
	if !strings.Contains(body, `href="/admin/items/a%2Fb%3Fx%23y/edit?locale=es"`) {
		t.Error("the locale tab links the id raw; a reserved character aims it at another path")
	}
	if strings.Contains(body, "/admin/items/a/b") {
		t.Error("the raw id leaked into the locale tab href")
	}
}

// Mutation: revert the delete form action in resource/detail.templ to
// `d.BasePath + "/" + d.Resource.Name + "/" + d.ID + "/delete"` → RED.
func TestDetailDeleteForm_EscapesAReservedCharacterID(t *testing.T) {
	p := newWriterPanel()
	r := writerResource(
		func(_ context.Context, _ tenant.Tenant, _ string) (map[string]string, error) {
			return map[string]string{}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, _ map[string]string) error { return nil },
	)
	r.Detailer = func(_ context.Context, _ *http.Request, id string) ([]resource.DetailSection, error) {
		return []resource.DetailSection{{Title: "S", Items: []resource.DetailItem{{Label: "id", Value: id}}}}, nil
	}
	r.Writer.Delete = func(_ context.Context, _ tenant.Tenant, _ string) error { return nil }
	resource.Register(p, r)
	cookieVal, _ := loginAndGetCookie(t, p)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/admin/items/"+reservedRowIDEscaped, nil)
	req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET detail: status %d\nbody: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, `action="/admin/items/a%2Fb%3Fx%23y/delete"`) {
		t.Error("the detail delete form posts the id raw; the button is dead or aimed at " +
			"another resource's route")
	}
	if strings.Contains(body, "/admin/items/a/b") {
		t.Error("the raw id leaked into the detail delete form action")
	}
}

func singleRowResource(id string) resource.Resource {
	r := writerResource(
		func(_ context.Context, _ tenant.Tenant, _ string) (map[string]string, error) {
			return map[string]string{"name": "Profile"}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, _ map[string]string) error { return nil },
	)
	r.SingleRow = true
	r.Lister = func(_ context.Context, _ resource.ListQuery) ([]resource.Row, int, error) {
		return []resource.Row{{ID: id}}, 1, nil
	}
	return r
}

// Mutation: revert the singleton editURL in resource/resource.go to
// `p.basePath + "/" + r.Name + "/" + rows[0].ID + "/edit"` → RED.
func TestSingletonRedirect_EscapesAReservedCharacterID(t *testing.T) {
	p := newWriterPanel()
	resource.Register(p, singleRowResource(reservedRowID))
	cookieVal, _ := loginAndGetCookie(t, p)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/items", nil)
	req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("plain singleton GET: status %d, want 303", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/admin/items/a%2Fb%3Fx%23y/edit" {
		t.Errorf("plain singleton redirect Location = %q, want the escaped row edit URL", loc)
	}

	hreq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/items", nil)
	hreq.Header.Set("HX-Request", "true")
	hreq.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
	hw := httptest.NewRecorder()
	p.Handler().ServeHTTP(hw, hreq)
	if hw.Code != http.StatusOK {
		t.Fatalf("htmx singleton GET: status %d, want 200", hw.Code)
	}
	if loc := hw.Header().Get("HX-Redirect"); loc != "/admin/items/a%2Fb%3Fx%23y/edit" {
		t.Errorf("htmx singleton HX-Redirect = %q, want the escaped row edit URL", loc)
	}
}

func TestRowURLs_PlainIDStaysByteIdentical(t *testing.T) {
	const plainID = "abc-1_2"

	p := newLocalePanel(t, mustSet(t, "en", "en", "es"))
	r := localeWriterResource(loadAll, noopSave)
	r.Detailer = func(_ context.Context, _ *http.Request, id string) ([]resource.DetailSection, error) {
		return []resource.DetailSection{{Title: "S", Items: []resource.DetailItem{{Label: "id", Value: id}}}}, nil
	}
	r.Writer.Delete = func(_ context.Context, _ tenant.Tenant, _ string) error { return nil }
	resource.Register(p, r)
	cookieVal, _ := loginAndGetCookie(t, p)

	body := renderEditForm(t, p, cookieVal, plainID)
	for _, want := range []string{
		`action="/admin/items/abc-1_2/save?locale=en"`,
		`href="/admin/items/abc-1_2/edit?locale=es"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("plain-id edit form is missing %q", want)
		}
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/items/"+plainID, nil)
	req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("plain-id detail: status %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `action="/admin/items/abc-1_2/delete"`) {
		t.Error("plain-id detail delete action changed")
	}

	sp := newLocalePanel(t, mustSet(t, "en", "en", "es"))
	resource.Register(sp, singleRowResource(plainID))
	sreq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/items", nil)
	sreq.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
	sw := httptest.NewRecorder()
	sp.Handler().ServeHTTP(sw, sreq)
	if loc := sw.Header().Get("Location"); loc != "/admin/items/abc-1_2/edit" {
		t.Errorf("plain-id singleton redirect = %q, want the unescaped row edit URL", loc)
	}
}
