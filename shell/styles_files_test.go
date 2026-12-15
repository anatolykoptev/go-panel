package shell_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
)

var styleBlock = regexp.MustCompile(`(?i)<style[\s>]`)

// Every page the panel renders must carry its CSS as linked, embedded, cached
// files: an inline <style> is re-sent with every response, cannot be cached and
// pulls style-src 'unsafe-inline' into the policy for no reason of ours.
// Falsification: put a <style> block back in any of layoutStyles, brandStyles,
// notifStyles, the login or MFA head, or a skin's Head/AuthHead -> that case
// goes RED.
func TestChrome_NoInlineStyleBlocks(t *testing.T) {
	bell := shell.NotificationsChrome{URL: "/admin/notifications/", MenuURL: "/admin/notifications/menu/", BadgeURL: "/admin/notifications/badge/", Unread: 2}
	states := map[string]shell.ChromeState{
		"zero":              {},
		"iris":              {Skin: shell.SkinIris},
		"oxfoundry":         {Skin: shell.SkinOxfoundry, Theme: "dark"},
		"brand+bell":        {Brand: shell.Brand{Mark: testMark(), Name: "Acme"}, Notifications: bell},
		"iris+brand+bell":   {Skin: shell.SkinIris, Brand: shell.Brand{Mark: testMark(), Name: "Acme"}, Notifications: bell},
		"profile+bell+dark": {Notifications: bell, Profile: shell.ProfileConfig{Name: "Ada", SettingsURL: "/admin/settings/"}},
	}
	for name, st := range states {
		ctx := shell.ContextWithChrome(context.Background(), st)
		pages := map[string]string{
			"layout": renderLayout(t, ctx, nil),
			"login":  renderLogin(t, ctx),
			"mfa":    renderMFA(t, ctx),
		}
		for page, html := range pages {
			if loc := styleBlock.FindStringIndex(html); loc != nil {
				t.Errorf("%s/%s: inline <style> block: %q", name, page, snippet(html, loc[0]))
			}
			if !strings.Contains(html, `rel="stylesheet"`) {
				t.Errorf("%s/%s: no stylesheet link at all", name, page)
			}
		}
	}
}

func snippet(s string, at int) string {
	end := at + 60
	if end > len(s) {
		end = len(s)
	}
	return s[at:end]
}

// Every stylesheet a page links must be served by StaticHandler as CSS under the
// hashed URL the page names, with the immutable cache header: a typo in a link
// (or a file missing from the embed list) is a silently unstyled page.
// Falsification: drop css/gp.css from the //go:embed line in
// shell/internal/assets/assets.go (AssetURL then loses ?v= and the fetch 404s) -> RED.
func TestChrome_LinkedStylesheetsAreServed(t *testing.T) {
	bell := shell.NotificationsChrome{URL: "/admin/notifications/", MenuURL: "/admin/notifications/menu/", BadgeURL: "/admin/notifications/badge/"}
	for _, skin := range []string{"", shell.SkinIris, shell.SkinOxfoundry} {
		ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{Skin: skin, Brand: shell.Brand{Mark: testMark(), Name: "Acme"}, Notifications: bell})
		for page, html := range map[string]string{
			"layout":     renderLayout(t, ctx, nil),
			"login":      renderLogin(t, ctx),
			"mfa":        renderMFA(t, ctx),
			"standalone": renderStandalone(t, ctx, shell.StandaloneOptions{Skin: skin, Brand: shell.ChromeFromContext(ctx).Brand}),
		} {
			links := stylesheetLink.FindAllStringSubmatch(html, -1)
			var got []string
			for _, m := range links {
				if i := strings.LastIndex(m[1], "/css/"); i >= 0 {
					got = append(got, m[1][i+1:])
				}
			}
			// go-panel's own files, in cascade order: tokens, gp.css (the components:
			// .btn variants and .notice, used by the auth pages too), the auth pages'
			// own rules, the skin (base then chrome or auth), then brand (only for a
			// branded panel).
			want := []string{"css/tokens.css", "css/gp.css"}
			if page != "layout" {
				want = append(want, "css/login.css")
			}
			if skin != "" {
				kind := "-chrome"
				if page != "layout" {
					kind = "-auth"
				}
				want = append(want, "css/skins/"+skin+".css", "css/skins/"+skin+kind+".css")
			}
			if page != "mfa" {
				want = append(want, "css/brand.css")
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("skin %q %s links %v, want %v", skin, page, got, want)
			}
			for _, m := range links {
				u := strings.TrimPrefix(m[1], "/admin/static")
				full := regexp.MustCompile(`href="(` + regexp.QuoteMeta(m[1]) + `\?v=[0-9a-f]{12})"`).FindStringSubmatch(html)
				if full == nil {
					t.Errorf("skin %q %s: %s is linked without a content hash", skin, page, m[1])
					continue
				}
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, strings.TrimPrefix(full[1], "/admin/static"), nil)
				http.StripPrefix("/admin/static", shell.StaticHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/static"+req.URL.RequestURI(), nil))
				if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
					t.Errorf("skin %q %s: GET %s = %d %q %q", skin, page, u, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
				}
			}
		}
	}
}
