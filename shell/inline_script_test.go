package shell_test

import (
	"context"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
	"github.com/anatolykoptev/go-panel/shell/internal/assets"
)

// inlineScript matches a <script> element with no src attribute: its body is
// executable text, which the panel CSP (script-src 'self', no 'unsafe-inline')
// refuses to run. An inline event handler attribute is refused the same way.
var (
	inlineScript  = regexp.MustCompile(`(?is)<script\b(?:[^>]*?)>`)
	hasSrc        = regexp.MustCompile(`(?i)\bsrc\s*=`)
	inlineHandler = regexp.MustCompile(`(?i)\son[a-z]+\s*=\s*["']`)
)

// Every page the panel renders must run under script-src 'self': the login
// page used to toggle the password through an inline <script>, which Panel.Handler's
// CSP blocks. Falsification: put the toggle back inline in LoginPage (layout.templ)
// -> the login case goes RED.
func TestPages_NoInlineScriptOrHandler(t *testing.T) {
	ctx := context.Background()
	pages := map[string]string{
		"login":  renderLogin(t, ctx),
		"mfa":    renderMFA(t, ctx),
		"layout": renderLayout(t, ctx, nil),
	}
	for name, html := range pages {
		for _, tag := range inlineScript.FindAllString(html, -1) {
			if !hasSrc.MatchString(tag) {
				t.Errorf("%s: inline <script> %q needs an external file under script-src 'self'", name, tag)
			}
		}
		if m := inlineHandler.FindString(html); m != "" {
			t.Errorf("%s: inline event handler attribute %q is blocked by the CSP", name, m)
		}
	}
}

// The login page loads the toggle from a hashed same-origin URL, and that file
// is embedded and still drives the same ids and data attributes the markup emits.
func TestLoginPage_LoadsEmbeddedToggleScript(t *testing.T) {
	html := renderLogin(t, context.Background())
	want := shell.AssetURL("/admin/static", "login.js")
	if !strings.Contains(want, "?v=") {
		t.Fatalf("login.js is not an embedded asset: AssetURL = %q", want)
	}
	if !strings.Contains(html, `<script src="`+want+`" defer></script>`) {
		t.Errorf("login page does not load %s", want)
	}
	b, err := fs.ReadFile(assets.StaticFS, "static/login.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, needle := range []string{"pw-toggle", "data-label-hide", "data-label-show", "aria-pressed", "pw-eye-off"} {
		if !strings.Contains(js, needle) {
			t.Errorf("login.js lost %q; the markup in LoginPage still emits it", needle)
		}
		if needle != "aria-pressed" && needle != "pw-eye-off" && !strings.Contains(html, needle) {
			t.Errorf("LoginPage no longer emits %q that login.js reads", needle)
		}
	}
}
