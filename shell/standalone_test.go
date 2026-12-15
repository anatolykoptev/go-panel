package shell_test

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/i18n"
	"github.com/anatolykoptev/go-panel/shell"
)

func renderStandalone(t *testing.T, ctx context.Context, o shell.StandaloneOptions) string {
	t.Helper()
	var b strings.Builder
	if err := shell.StandalonePage(o).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Falsification: omit the children, brand, or static base at the frame call,
// or substitute the signed-in layout, and the public document changes.
func TestStandalonePage_PublicForm(t *testing.T) {
	const form = `<form action="/join" method="post"></form>`
	ctx := templ.WithChildren(i18n.With(t.Context(), i18n.Russian()), templ.Raw(form))
	o := shell.StandaloneOptions{
		Title: "Join <team>", StaticBase: "/public/assets",
		Brand: shell.Brand{Mark: testMark(), Name: "A & B"},
		Skin:  shell.SkinIris, Theme: shell.ThemeDark,
	}
	html := renderStandalone(t, ctx, o)
	for _, want := range []string{
		`<!doctype html><html lang="ru" class="dark" data-skin="iris">`,
		`<title>Join &lt;team&gt;</title>`, `<main class="login-shell">`,
		`class="login-brand"`, `class="brand-mark" aria-hidden="true"><svg`,
		`class="brand-name">A &amp; B</span>`, `<h1 class="login-title">Join &lt;team&gt;</h1>`, form,
	} {
		if strings.Count(html, want) != 1 {
			t.Errorf("expected exactly one %q in %s", want, html)
		}
	}
	for _, leak := range []string{"<aside", "<script", "<nav", "<style", "/admin/", "password"} {
		if strings.Contains(html, leak) {
			t.Errorf("unexpected %q in public document", leak)
		}
	}
	login := renderLogin(t, shell.ContextWithChrome(ctx, shell.ChromeState{Brand: o.Brand, Skin: o.Skin}))
	want := strings.ReplaceAll(strings.Join(stylesheetLink.FindAllString(login, -1), "\n"), "/admin/static/", o.StaticBase+"/")
	if got := strings.Join(stylesheetLink.FindAllString(html, -1), "\n"); got != want {
		t.Errorf("stylesheets %s, want %s", got, want)
	}
}

// Falsification: read signed-in chrome, use AuthThemeClass (forces graphite
// dark), or bypass skin defaults and one of the root attributes changes.
func TestStandalonePage_Appearance(t *testing.T) {
	ctx := brandCtx("Private")
	for _, tc := range []struct {
		opts shell.StandaloneOptions
		root string
	}{
		{shell.StandaloneOptions{}, `<html lang="en" class="dark">`},
		{shell.StandaloneOptions{Skin: "unknown", Theme: "unknown", Brand: shell.Brand{Name: "Name only"}}, `<html lang="en" class="dark">`},
		{shell.StandaloneOptions{Theme: shell.ThemeLight}, `<html lang="en" class="light">`},
		{shell.StandaloneOptions{Skin: shell.SkinIris}, `<html lang="en" class="light" data-skin="iris">`},
	} {
		html := renderStandalone(t, ctx, tc.opts)
		if !strings.Contains(html, tc.root) || strings.Contains(html, "login-brand") || strings.Contains(html, "brand.css") || strings.Contains(html, "<h1") {
			t.Errorf("want unbranded page with %s, got %s", tc.root, html)
		}
	}
}
