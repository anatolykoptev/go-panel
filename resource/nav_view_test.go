package resource_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/shell"
)

// The view draws the sidebar, SessionNav still lists what it left out, and an item
// hidden from the session reaches neither. Falsification: return items unreshaped
// in navItemsFor, or read p.nav in SessionNav.
func TestNavView_ReshapesSidebarOnly(t *testing.T) {
	store := newTestAccountStore()
	p, _ := newBcryptPanelWithStore(store)
	for _, id := range []string{"one", "two"} {
		p.AddNav(shell.NavItem{ID: id, Label: "label-" + id, URL: "/admin/" + id})
	}
	p.AddNav(shell.NavItem{ID: "gated", Label: "label-gated", URL: "/admin/gated", RequiredRole: "owner"})
	p.SetNavView(func(_ context.Context, items []shell.NavItem) []shell.NavItem {
		for _, it := range items {
			if it.ID == "gated" {
				t.Error("the view got an item this session may not see")
			}
		}
		return items[1:]
	})
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	rec := httptest.NewRecorder()
	if err := p.RenderPage(rec, req, "T", "two", templ.NopComponent); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	if strings.Contains(body, "label-one") || !strings.Contains(body, "label-two") || !strings.Contains(body, `aria-current="page"`) {
		t.Errorf("sidebar is not the view's: %s", body)
	}
	var ids []string
	for _, it := range p.SessionNav(req.Context()) {
		ids = append(ids, it.ID)
	}
	if got := strings.Join(ids, " "); got != "one two" {
		t.Errorf("SessionNav = %q, want every item the session may see", got)
	}
}
