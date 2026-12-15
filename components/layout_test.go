package components_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

// Falsification: remove a children slot, render raw copy, or spread Attrs
// directly on any root and its rendered HTML violates this contract.
func TestLayoutSlots(t *testing.T) {
	attrs := templ.Attributes{"CLASS": "override", "Style": "override", "hx-target": "#results"}
	for _, tc := range []struct {
		name string
		view templ.Component
		want string
	}{
		{"header", components.PageHeader(components.PageHeaderOpts{Title: "<All>", Subtitle: "A & B", Attrs: attrs}),
			`<header class="page-header gp-page-header" hx-target="#results"><div><h2>&lt;All&gt;</h2><p>A &amp; B</p></div><button>Go</button></header>`},
		{"empty", components.EmptyState(components.EmptyStateOpts{Title: "<None>", Description: "A & B", Attrs: attrs}),
			`<div class="empty gp-empty" hx-target="#results"><header><h3>&lt;None&gt;</h3><p>A &amp; B</p></header><button>Go</button></div>`},
		{"toolbar", components.Toolbar(components.ToolbarOpts{Attrs: attrs}),
			`<div class="gp-toolbar" role="group" hx-target="#results"><button>Go</button></div>`},
		{"stack", components.Stack(components.StackOpts{Attrs: attrs}),
			`<div class="gp-stack" hx-target="#results"><button>Go</button></div>`},
	} {
		var buf bytes.Buffer
		ctx := templ.WithChildren(t.Context(), templ.Raw("<button>Go</button>"))
		if err := tc.view.Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		if buf.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, buf.String(), tc.want)
		}
	}
}

// Falsification: always emit a paragraph or allow a second role via Attrs.
func TestLayoutOptionalCopyAndRole(t *testing.T) {
	for _, view := range []templ.Component{
		components.PageHeader(components.PageHeaderOpts{Title: "Reports"}),
		components.EmptyState(components.EmptyStateOpts{Title: "Reports"}),
	} {
		if html := render(t, view); strings.Contains(html, "<p>") || !strings.Contains(html, ">Reports<") {
			t.Error(html)
		}
	}
	html := render(t, components.Toolbar(components.ToolbarOpts{Attrs: templ.Attributes{"ROLE": "toolbar", "aria-label": "Actions"}}))
	if html != `<div class="gp-toolbar" role="group" aria-label="Actions"></div>` {
		t.Error(html)
	}
}

// Falsification: pass through an unknown gap, drop Narrow, or let Attrs
// override either setting on the rendered stack.
func TestStackDensity(t *testing.T) {
	attrs := templ.Attributes{"DATA-GAP": "bad", "Data-Narrow": "bad"}
	for _, gap := range []components.Size{components.SizeDefault, "bad"} {
		html := render(t, components.Stack(components.StackOpts{Gap: gap, Attrs: attrs}))
		if html != `<div class="gp-stack"></div>` {
			t.Error(html)
		}
	}
	// Falsification: removing a size selector silently collapses that gap to the default.
	css, err := os.ReadFile("../shell/internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	for gap := range components.KnownSizesForTest {
		if !bytes.Contains(css, []byte(`.gp-stack[data-gap="`+string(gap)+`"]`)) {
			t.Errorf("missing Stack selector for %q", gap)
		}
		html := render(t, components.Stack(components.StackOpts{Gap: gap, Narrow: true, Attrs: attrs}))
		if !strings.Contains(html, `data-gap="`+string(gap)+`"`) || !strings.Contains(html, `data-narrow="true"`) || strings.Contains(html, "bad") {
			t.Error(html)
		}
	}
}
