package resource_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/shell"
)

// brandTestMark is a minimal inline SVG mark for the panel-level brand tests.
func brandTestMark() templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<svg viewBox="0 0 32 32"><rect width="32" height="32" fill="#0B5FD3"></rect></svg>`)
		return err
	})
}

func newBrandPanel(t *testing.T, brand shell.Brand) *resource.Panel {
	t.Helper()
	a := auth.NewHMACAuth(auth.HMACConfig{
		Username: "admin",
		Password: "secret",
		HMACKey:  []byte("example-hmac-signing-key-32bytes"),
		BasePath: "/admin",
	})
	return resource.New(resource.Config{
		Title:    "Brand Panel",
		BasePath: "/admin",
		Auth:     a,
		Brand:    brand,
	})
}

// TestBrand_ConfigReachesLoginPage: Config.Brand is threaded through the
// panel middleware onto the default login page, which is NOT rendered through
// Layout — only withSkin puts ChromeState on its context.
//
// Mutation: reverting the withSkin condition to `!p.skinned() && !p.picker()`
// (dropping the brand clause) turns this test RED — the login page renders
// without .login-brand.
func TestBrand_ConfigReachesLoginPage(t *testing.T) {
	p := newBrandPanel(t, shell.Brand{Mark: brandTestMark(), Name: "OxAnswer"})

	req := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("login page: got %d, want 200", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{`class="login-brand"`, `class="brand-mark"`, `OxAnswer`} {
		if !strings.Contains(body, want) {
			t.Errorf("branded panel login missing %q", want)
		}
	}
}

// TestBrand_ZeroConfigLoginUnchanged: a panel without Config.Brand renders a
// login page with no brand markup — the pre-brand behaviour.
func TestBrand_ZeroConfigLoginUnchanged(t *testing.T) {
	p := newBrandPanel(t, shell.Brand{})

	req := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("login page: got %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `class="login-form"`) {
		t.Fatal("login form missing: not the login page")
	}
	for _, leak := range []string{"login-brand", "brand-mark"} {
		if strings.Contains(body, leak) {
			t.Errorf("unbranded panel login leaks %q", leak)
		}
	}
}

// TestBrand_ConfigReachesLayout: Config.Brand reaches the sidebar header of a
// page rendered through the panel shell (RenderPage -> chromeStateFrom).
//
// Mutation: deleting `state.Brand = p.brand` in resource/render.go
// chromeStateFrom turns this test RED — the header falls back to the plain h1.
func TestBrand_ConfigReachesLayout(t *testing.T) {
	p := newBrandPanel(t, shell.Brand{Mark: brandTestMark(), Name: "OxAnswer"})

	req := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	w := httptest.NewRecorder()
	if err := p.RenderPage(w, req, "Page", "", templ.NopComponent); err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	body := w.Body.String()
	for _, want := range []string{`class="brand-mark"`, `<span class="brand-name">OxAnswer</span>`} {
		if !strings.Contains(body, want) {
			t.Errorf("branded layout missing %q", want)
		}
	}
}

// TestBrand_RenderErrorCarriesBrand: RenderError has no request, so the panel
// supplies Config.Brand when the caller's chrome state has none.
//
// Mutation: deleting the Brand fill at the top of chromeSkinned in
// resource/render.go turns this test RED.
func TestBrand_RenderErrorCarriesBrand(t *testing.T) {
	p := newBrandPanel(t, shell.Brand{Mark: brandTestMark(), Name: "OxAnswer"})
	w := httptest.NewRecorder()
	p.RenderError(context.Background(), w, "Admin", nil, templ.Raw("<p>x</p>"), "test-label", "render failed")
	if body := w.Body.String(); !strings.Contains(body, `<span class="brand-name">OxAnswer</span>`) {
		t.Errorf("RenderError output lacks the brand: %s", body)
	}
}
