package resource_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
)

// cssText returns the embedded static files names (paths under the static
// mount, e.g. "css/gp.css"), concatenated in the order given, read through the
// same StaticHandler the panel serves them with. The CSS tests assert on the
// bytes the browser gets instead of looking for rules in rendered HTML.
func cssText(t *testing.T, names ...string) string {
	t.Helper()
	var b strings.Builder
	for _, n := range names {
		rec := httptest.NewRecorder()
		http.StripPrefix("/admin/static", shell.StaticHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/static/"+n, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("stylesheet %s: HTTP %d", n, rec.Code)
		}
		raw, err := io.ReadAll(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"?]+)`)

// pageCSS returns go-panel's own CSS for a rendered page: the css/ files it
// links, in document order. pm7.css and Basecoat are left
// out: they are not go-panel's rules, so a "the page carries rule X" assertion
// cannot be met by a vendored file.
func pageCSS(t *testing.T, html string) string {
	t.Helper()
	var names []string
	for _, m := range stylesheetLink.FindAllStringSubmatch(html, -1) {
		i := strings.LastIndex(m[1], "/css/")
		if i < 0 {
			continue
		}
		names = append(names, m[1][i+1:])
	}
	if len(names) == 0 {
		t.Fatal("page links no css/ stylesheet")
	}
	return cssText(t, names...)
}

// TestReset_LosesToTheComponentLayer: an unlayered rule beats every layered one, so a
// reset outside a layer takes the paddings of Basecoat's inputs, cards and alerts.
//
// Falsification: move margin or padding back into the unlayered * rule.
func TestReset_LosesToTheComponentLayer(t *testing.T) {
	css := cssText(t, "css/gp.css")
	if !strings.Contains(css, "\n@layer base{*{margin:0;padding:0}}\n") {
		t.Error("the reset of margins and paddings is not in the base layer")
	}
	for _, m := range regexp.MustCompile(`(?m)^\*\{([^}]*)\}`).FindAllStringSubmatch(css, -1) {
		if strings.Contains(m[1], "padding") || strings.Contains(m[1], "margin") {
			t.Errorf("an unlayered reset: %s", m[0])
		}
	}
}
