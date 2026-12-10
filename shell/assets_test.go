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

func staticGet(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	// Mounted as the docs say: the mux strips the prefix before StaticHandler.
	http.StripPrefix("/admin/static", shell.StaticHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/static"+target, nil))
	return rec
}

// versionOf pulls the ?v= value out of an AssetURL result.
func versionOf(t *testing.T, u string) string {
	t.Helper()
	_, v, ok := strings.Cut(u, "?v=")
	if !ok || len(v) != 12 {
		t.Fatalf("AssetURL %q has no 12-hex ?v=", u)
	}
	return v
}

// Falsification: make AssetURL return a constant version (or drop the hash) ->
// the two files below share a ?v= and the bare-name case grows one -> RED.
func TestAssetURL_ChangesWithBytes(t *testing.T) {
	a := shell.AssetURL("/admin/static", "admin.js")
	b := shell.AssetURL("/admin/static", "third_party/basecoat.css")
	if !strings.HasPrefix(a, "/admin/static/admin.js?v=") || !strings.HasPrefix(b, "/admin/static/third_party/basecoat.css?v=") {
		t.Fatalf("unexpected URLs %q, %q", a, b)
	}
	if versionOf(t, a) == versionOf(t, b) {
		t.Errorf("different bytes share a version: %q %q", a, b)
	}
	if again := shell.AssetURL("/admin/static", "admin.js"); again != a {
		t.Errorf("AssetURL is not stable: %q then %q", a, again)
	}
	if u := shell.AssetURL("/admin/static", "no-such-file.js"); u != "/admin/static/no-such-file.js" {
		t.Errorf("unknown name got a version: %q", u)
	}
	if u := shell.AssetURL("", "admin.js"); !strings.HasPrefix(u, "/admin/static/admin.js?v=") {
		t.Errorf("empty base should mean /admin/static, got %q", u)
	}
	// An unsafe base must not reach an attribute: it falls back like the skin fonts do.
	if u := shell.AssetURL(`"><script>`, "admin.js"); !strings.HasPrefix(u, "/admin/static/") {
		t.Errorf("unsafe base was used: %q", u)
	}
}

// Falsification: serve every request as immutable (or none) -> one of the
// three assertions below goes RED.
func TestStaticHandler_ImmutableOnlyWhenHashed(t *testing.T) {
	hashed := strings.TrimPrefix(shell.AssetURL("/admin/static", "admin.js"), "/admin/static")
	if cc := staticGet(t, hashed).Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("hashed URL: Cache-Control = %q, want immutable", cc)
	}
	if cc := staticGet(t, "/admin.js").Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Errorf("bare path: Cache-Control = %q, want max-age=86400", cc)
	}
	if cc := staticGet(t, "/admin.js?v=000000000000").Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Errorf("stale ?v=: Cache-Control = %q, want max-age=86400 (a stale version must never pin a year)", cc)
	}
	// A hash that belongs to another file does not make this one immutable.
	other := versionOf(t, shell.AssetURL("/admin/static", "third_party/basecoat.css"))
	if cc := staticGet(t, "/admin.js?v="+other).Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Errorf("another file's ?v=: Cache-Control = %q", cc)
	}
}

var (
	linkHref  = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)"`)
	scriptSrc = regexp.MustCompile(`<script src="([^"]+)"`)
)

// Falsification: put /admin/static back as a literal in layout.templ -> the
// cabinet case below goes RED.
func TestLayout_AssetsHashedAndFollowStaticBase(t *testing.T) {
	ctx := shell.ContextWithChrome(context.Background(), shell.ChromeState{StaticBase: "/cabinet/static"})
	body := renderLayout(t, ctx, nil)
	var urls []string
	for _, m := range linkHref.FindAllStringSubmatch(body, -1) {
		urls = append(urls, m[1])
	}
	for _, m := range scriptSrc.FindAllStringSubmatch(body, -1) {
		urls = append(urls, m[1])
	}
	if len(urls) < 8 {
		t.Fatalf("only %d asset URLs found in Layout: %v", len(urls), urls)
	}
	for _, u := range urls {
		if !strings.HasPrefix(u, "/cabinet/static/") || !strings.Contains(u, "?v=") || strings.Contains(u, "/admin/static/") {
			t.Errorf("asset URL %q must start with /cabinet/static/ and carry ?v=", u)
		}
	}
}

// Falsification: add all.min.js, drop the dropdown-menu module, or put the core
// after it -> RED.
func TestLayout_BasecoatScripts(t *testing.T) {
	body := renderLayout(t, shell.ContextWithChrome(context.Background(), shell.ChromeState{}), nil)
	var got []string
	for _, m := range scriptSrc.FindAllStringSubmatch(body, -1) {
		name, _, _ := strings.Cut(strings.TrimPrefix(m[1], "/admin/static/"), "?")
		got = append(got, name)
	}
	want := []string{"htmx.min.js", "pm7.js", "third_party/basecoat/basecoat.min.js", "third_party/basecoat/dropdown-menu.min.js", "admin.js"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("script order = %v, want %v", got, want)
	}
	if strings.Contains(body, "all.min.js") {
		t.Error("Layout loads basecoat's all.min.js")
	}
	// The core registers components that the modules join, so both must be deferred in order.
	for _, name := range want[2:] {
		if !regexp.MustCompile(`<script src="[^"]*` + regexp.QuoteMeta(name) + `[^"]*" defer>`).MatchString(body) {
			t.Errorf("%s is not deferred", name)
		}
	}
}
