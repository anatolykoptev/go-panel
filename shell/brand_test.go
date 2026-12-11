package shell_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/shell"
)

// testMark is a minimal inline SVG mark, in the shape a consumer would pass
// as Brand.Mark.
func testMark() templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, `<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="10" stroke="#0B5FD3" stroke-width="5"></circle></svg>`)
		return err
	})
}

func brandCtx(name string) context.Context {
	return shell.ContextWithChrome(context.Background(), shell.ChromeState{
		Brand: shell.Brand{Mark: testMark(), Name: name},
	})
}

// TestBrand_LayoutRendersMarkAndName locks the branded sidebar header: the
// mark inside .brand-mark, the name at the .brand-name heading, the brand CSS
// block, and no plain title <h1>.
//
// Mutation: reverting the layout.templ sidebar-header conditional back to the
// bare `<h1>{ title }</h1>` (dropping the brand branch) turns this test RED —
// no .brand-mark in the output.
func TestBrand_LayoutRendersMarkAndName(t *testing.T) {
	html := renderLayout(t, brandCtx("OxAnswer"), nil)

	for _, want := range []string{
		`class="brand"`,
		`class="brand-mark"`,
		`<span class="brand-name">OxAnswer</span>`,
		`<circle cx="16" cy="16" r="10" stroke="#0B5FD3" stroke-width="5">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("branded layout missing %q", want)
		}
	}
	css := pageCSS(t, html)
	for _, want := range []string{
		`.brand-mark svg{width:26px;height:26px`,
		`.brand-name{`,
		`font-size:18px`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("branded layout missing %q", want)
		}
	}
	if strings.Contains(html, `<h1>T</h1>`) {
		t.Error("branded layout must not render the plain title <h1>")
	}
}

// TestBrand_CollapsedRailGivesMarkOwnRow: in the 56 px collapsed rail the brand
// takes its own centred row so the 26 px mark cannot crowd the header controls.
//
// Mutation: deleting the `.sidebar.collapsed .brand` and `.sidebar-header
// {flex-wrap:wrap}` rules from css/brand.css turns this RED.
func TestBrand_CollapsedRailGivesMarkOwnRow(t *testing.T) {
	css := pageCSS(t, renderLayout(t, brandCtx("OxAnswer"), nil))
	for _, want := range []string{
		`.sidebar.collapsed .sidebar-header{flex-wrap:wrap}`,
		`.sidebar.collapsed .brand{width:100%;justify-content:center}`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("branded layout missing collapsed-rail rule %q", want)
		}
	}
}

// TestBrand_NameFallsBackToTitle: a Brand with no Name shows the panel title
// beside the mark.
func TestBrand_NameFallsBackToTitle(t *testing.T) {
	html := renderLayout(t, brandCtx(""), nil)
	if !strings.Contains(html, `<span class="brand-name">T</span>`) {
		t.Error("empty Brand.Name must fall back to the layout title")
	}
}

// TestBrand_LoginRendersBrand locks the brand row on the default login page.
//
// Mutation: dropping the login-brand block from LoginPage in layout.templ
// turns this test RED.
func TestBrand_LoginRendersBrand(t *testing.T) {
	html := renderLogin(t, brandCtx("OxAnswer"))
	for _, want := range []string{
		`class="login-brand"`,
		`class="brand-mark"`,
		`<span class="brand-name">OxAnswer</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("branded login missing %q", want)
		}
	}
	if want := `.brand-mark svg{width:26px;height:26px`; !strings.Contains(pageCSS(t, html), want) {
		t.Errorf("branded login missing %q", want)
	}
}

// TestBrand_MarkOnlyLogin: a Brand with no Name renders the mark alone on the
// login page (there is no panel title to fall back to there).
func TestBrand_MarkOnlyLogin(t *testing.T) {
	html := renderLogin(t, brandCtx(""))
	if !strings.Contains(html, `class="brand-mark"`) {
		t.Error("mark must render even without a name")
	}
	if strings.Contains(html, `class="brand-name"`) {
		t.Error("no .brand-name span when Brand.Name is empty on the login page")
	}
}

// TestBrand_ZeroConfigHasNoBrandMarkup is the backward-compat invariant from
// the brand side: zero ChromeState renders no brand markup and no brand CSS,
// in the layout and on the login page. (The golden tests pin the full bytes.)
func TestBrand_ZeroConfigHasNoBrandMarkup(t *testing.T) {
	for _, leak := range []string{"brand-mark", "brand-name", "login-brand"} {
		if strings.Contains(renderLayout(t, context.Background(), nil), leak) {
			t.Errorf("zero-config layout leaks %q", leak)
		}
		if strings.Contains(renderLogin(t, context.Background()), leak) {
			t.Errorf("zero-config login leaks %q", leak)
		}
	}
	zero := renderLayout(t, context.Background(), nil)
	if !strings.Contains(zero, `<h1>T</h1>`) {
		t.Error("zero-config layout must keep the plain title <h1>")
	}
}
