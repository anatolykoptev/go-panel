package shell_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell/internal/assets"
)

// cssText returns the embedded static files names (paths under static/, e.g.
// "css/gp.css"), concatenated in the order given. The CSS tests read the same
// bytes the browser is served instead of looking for rules in rendered HTML.
func cssText(t *testing.T, names ...string) string {
	t.Helper()
	var b strings.Builder
	for _, n := range names {
		raw, err := fs.ReadFile(assets.StaticFS, "static/"+n)
		if err != nil {
			t.Fatalf("embedded stylesheet %s: %v", n, err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"?]+)`)

// pageCSS returns go-panel's own CSS for a rendered page: the css/ files the
// page links, in document order. It leaves out pm7.css, Basecoat and the
// token bridge, which are not go-panel's rules, so a "the page carries rule X"
// assertion cannot be satisfied by a vendored file.
func pageCSS(t *testing.T, html string) string {
	t.Helper()
	var names []string
	for _, m := range stylesheetLink.FindAllStringSubmatch(html, -1) {
		i := strings.LastIndex(m[1], "/css/")
		if i < 0 || strings.HasSuffix(m[1], "/css/bridge.css") {
			continue
		}
		names = append(names, m[1][i+1:])
	}
	if len(names) == 0 {
		t.Fatal("page links no css/ stylesheet")
	}
	return cssText(t, names...)
}
