package shell_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/shell"
	"github.com/anatolykoptev/go-panel/shell/internal/assets"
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
	// A valid mount path with a tilde is kept (the panel serves its assets there);
	// a protocol-relative base names another host and falls back.
	if u := shell.AssetURL("/ops~team/static", "admin.js"); !strings.HasPrefix(u, "/ops~team/static/admin.js?v=") {
		t.Errorf("valid base with a tilde was replaced: %q", u)
	}
	// Falsification: appending "/" to the root mount makes css the host.
	if u := shell.AssetURL("/", "css/tokens.css"); !strings.HasPrefix(u, "/css/tokens.css?v=") {
		t.Errorf("root mount lost same-origin path: %q", u)
	}
	if u := shell.AssetURL("//evil.example/static", "admin.js"); !strings.HasPrefix(u, "/admin/static/") {
		t.Errorf("protocol-relative base was used: %q", u)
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

// etagOf returns the ETag of a static response, failing when it is absent or
// not a quoted entity tag.
func etagOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	et := rec.Header().Get("ETag")
	if len(et) < 3 || et[0] != '"' || et[len(et)-1] != '"' {
		t.Fatalf("ETag = %q, want a quoted entity tag", et)
	}
	return et
}

func staticGetWith(t *testing.T, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/admin/static"+target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	http.StripPrefix("/admin/static", shell.StaticHandler()).ServeHTTP(rec, req)
	return rec
}

// Falsification: drop the ETag header, or ignore If-None-Match -> RED (no 304).
func TestStaticHandler_ETag304(t *testing.T) {
	target := strings.TrimPrefix(shell.AssetURL("/admin/static", "admin.js"), "/admin/static")
	first := staticGet(t, target)
	if first.Code != http.StatusOK {
		t.Fatalf("first GET = %d", first.Code)
	}
	et := etagOf(t, first)

	re := staticGetWith(t, target, map[string]string{"If-None-Match": et})
	if re.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match %s = %d, want 304", et, re.Code)
	}
	if re.Body.Len() != 0 {
		t.Errorf("304 carries %d body bytes", re.Body.Len())
	}
	if cc := re.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("304 Cache-Control = %q, want the same immutable value as the 200", cc)
	}
	if got := staticGetWith(t, target, map[string]string{"If-None-Match": `"other"`}); got.Code != http.StatusOK {
		t.Errorf("a non-matching If-None-Match = %d, want 200", got.Code)
	}

	// The tag follows the bytes: another file has another tag.
	if etagOf(t, staticGet(t, "/third_party/basecoat.css")) == et {
		t.Error("two different files share an ETag")
	}
	// The bare path (consumer hard-codes) validates too.
	if re := staticGetWith(t, "/admin.js", map[string]string{"If-None-Match": et}); re.Code != http.StatusNotModified {
		t.Errorf("bare path with the same tag = %d, want 304", re.Code)
	}
}

// Falsification: serve the identity bytes with Content-Encoding set, drop Vary,
// or reuse the identity ETag for the gzip body -> RED.
func TestStaticHandler_Gzip(t *testing.T) {
	const target = "/third_party/basecoat.css"
	plain := staticGet(t, target)
	if plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("no Accept-Encoding but Content-Encoding = %q", plain.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(plain.Header().Get("Vary"), "Accept-Encoding") {
		t.Errorf("identity response Vary = %q, want Accept-Encoding (a cache must not hand gzip to a client that cannot read it)", plain.Header().Get("Vary"))
	}

	gz := staticGetWith(t, target, map[string]string{"Accept-Encoding": "gzip, br"})
	if gz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", gz.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(gz.Header().Get("Vary"), "Accept-Encoding") {
		t.Errorf("gzip response Vary = %q", gz.Header().Get("Vary"))
	}
	zr, err := gzip.NewReader(gz.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, plain.Body.Bytes()) {
		t.Errorf("decoded gzip body (%d B) differs from the identity body (%d B)", len(decoded), plain.Body.Len())
	}
	if gz.Body.Len() >= plain.Body.Len() {
		t.Errorf("gzip body %d B is not smaller than identity %d B", gz.Body.Len(), plain.Body.Len())
	}
	if etagOf(t, gz) == etagOf(t, plain) {
		t.Error("gzip and identity share one ETag: a strong validator names one representation")
	}
	if ct := gz.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("gzip Content-Type = %q", ct)
	}
	if got := staticGetWith(t, target, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": etagOf(t, gz)}); got.Code != http.StatusNotModified {
		t.Errorf("gzip ETag revalidation = %d, want 304", got.Code)
	}
	for _, ae := range []string{"gzip;q=0", "gzip;Q=0", "gzip ; q=0.0", "gzip;q=bogus", "gzip;q=2"} {
		if got := staticGetWith(t, target, map[string]string{"Accept-Encoding": ae}); got.Header().Get("Content-Encoding") != "" {
			t.Errorf("Accept-Encoding %q must not receive a gzip body", ae)
		}
	}

	// gzip on a second Accept-Encoding field line still counts.
	req := httptest.NewRequest(http.MethodGet, "/admin/static"+target, nil)
	req.Header.Add("Accept-Encoding", "br")
	req.Header.Add("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	http.StripPrefix("/admin/static", shell.StaticHandler()).ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Error("gzip on a second Accept-Encoding line was ignored")
	}

	// A range of the encoded body means nothing to a client that decodes it: the
	// whole gzip body comes back with 200, never 206 or a multipart envelope.
	rg := staticGetWith(t, target, map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9,20-29"})
	if ar := rg.Header().Get("Accept-Ranges"); ar == "bytes" {
		t.Error("a gzip response must not advertise Accept-Ranges: bytes while it ignores Range")
	}
	whole := staticGetWith(t, target, map[string]string{"Accept-Encoding": "gzip"}) // gz's body was consumed by the decode above
	if rg.Code != http.StatusOK || rg.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(rg.Body.Bytes(), whole.Body.Bytes()) {
		t.Errorf("Range on a gzip response: code %d, want the whole body with 200", rg.Code)
	}
}

// The gzip ETag names the compressed bytes: it is not the identity hash plus a suffix.
// Falsification: derive it from the source hash again -> RED.
func TestStaticHandler_GzipETagIsOfTheCompressedBytes(t *testing.T) {
	rec := staticGetWith(t, "/third_party/basecoat.css", map[string]string{"Accept-Encoding": "gzip"})
	sum := sha256.Sum256(rec.Body.Bytes())
	want := `"` + hex.EncodeToString(sum[:])[:12] + `-gzip"`
	if got := rec.Header().Get("ETag"); got != want {
		t.Errorf("gzip ETag = %s, want %s (hash of the compressed body)", got, want)
	}
}

// A trailing slash on a file keeps FileServer's redirect to the canonical URL.
func TestStaticHandler_TrailingSlashRedirects(t *testing.T) {
	if code := staticGet(t, "/admin.js/").Code; code != http.StatusMovedPermanently {
		t.Errorf("/admin.js/ = %d, want 301 to /admin.js", code)
	}
}

// Fonts are already compressed: gzip would burn CPU and grow them.
func TestStaticHandler_BinaryNotGzipped(t *testing.T) {
	var font string
	_ = fs.WalkDir(assets.StaticFS, "static", func(p string, d fs.DirEntry, _ error) error {
		if font == "" && !d.IsDir() && strings.HasSuffix(p, ".woff2") {
			font = strings.TrimPrefix(p, "static")
		}
		return nil
	})
	if font == "" {
		t.Skip("no woff2 embedded")
	}
	rec := staticGetWith(t, font, map[string]string{"Accept-Encoding": "gzip"})
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("%s: code %d, Content-Encoding %q; a woff2 is served as is", font, rec.Code, rec.Header().Get("Content-Encoding"))
	}
}

// The static handler still answers what http.FileServer answered: 404 for an
// unknown file and for a traversal attempt.
func TestStaticHandler_Unknown404(t *testing.T) {
	for _, p := range []string{"/nope.js", "/../shell.go", "/vendor/nope.css"} {
		if code := staticGet(t, p).Code; code == http.StatusOK {
			t.Errorf("%s = 200", p)
		}
	}
}

// Falsification: hard-code /admin/static again in login or MFA, or drop the ?v=
// -> RED.
func TestLoginMFA_AssetsFollowBasePath(t *testing.T) {
	var login, mfa bytes.Buffer
	ident := shell.LoginIdentifier{Label: "Username", Name: "username", Type: "text", Autocomplete: "username"}
	if err := shell.LoginPage("/cabinet", ident, "", nil).Render(context.Background(), &login); err != nil {
		t.Fatal(err)
	}
	if err := shell.MFAPage("/cabinet", "").Render(context.Background(), &mfa); err != nil {
		t.Fatal(err)
	}
	asset := regexp.MustCompile(`(?:href|src)="([^"]*/static/[^"]+)"`)
	for name, body := range map[string]string{"login": login.String(), "mfa": mfa.String()} {
		urls := asset.FindAllStringSubmatch(body, -1)
		if len(urls) < 2 {
			t.Fatalf("%s: found only %d static URLs", name, len(urls))
		}
		for _, m := range urls {
			u := m[1]
			if !strings.HasPrefix(u, "/cabinet/static/") || strings.Contains(u, "/admin/static") {
				t.Errorf("%s: asset %q must live under /cabinet/static", name, u)
			}
			if strings.HasSuffix(u, ".js") || strings.HasSuffix(u, ".css") {
				t.Errorf("%s: asset %q is unversioned; use AssetURL", name, u)
			}
		}
	}
}

// Falsification: revert a login/MFA input, submit button or error banner to its pm7-*/login-* markup,
// or drop the basecoat.css/gp.css link from LoginPage or MFAPage -> RED.
func TestAuthPages_UseComponents(t *testing.T) {
	loginErr := renderLogin(t, context.Background())
	mfaErr := renderMFA(t, context.Background())
	ident := shell.LoginIdentifier{Label: "Username", Name: "username", Type: "text", Autocomplete: "username"}
	var loginOK, mfaOK bytes.Buffer
	if err := shell.LoginPage("/admin", ident, "", nil).Render(context.Background(), &loginOK); err != nil {
		t.Fatal(err)
	}
	if err := shell.MFAPage("/admin", "").Render(context.Background(), &mfaOK); err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{
		"login with error":    loginErr,
		"login without error": loginOK.String(),
		"mfa with error":      mfaErr,
		"mfa without error":   mfaOK.String(),
	}
	for name, body := range pages {
		for _, legacy := range []string{"pm7-input", "pm7-button", "login-submit", "login-error"} {
			if strings.Contains(body, legacy) {
				t.Errorf("%s: still renders legacy %q", name, legacy)
			}
		}
		for _, want := range []string{`data-variant="primary"`, `type="submit"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: lacks %q; its submit button is not components.Button", name, want)
			}
		}
		// The components are styled by basecoat.css (.btn, .input) and gp.css
		// (.btn variants, .notice): without both links the button renders bare.
		for _, sheet := range []string{"third_party/basecoat.css", "css/gp.css"} {
			if !strings.Contains(body, sheet) {
				t.Errorf("%s: does not link %s, so its components render unstyled", name, sheet)
			}
		}
	}
	for name, body := range map[string]string{"login": loginErr, "mfa": mfaErr} {
		if !strings.Contains(body, "notice-danger") {
			t.Errorf("%s with an error: lacks the danger Notice", name)
		}
	}
	for name, body := range map[string]string{"login": loginOK.String(), "mfa": mfaOK.String()} {
		if strings.Contains(body, "notice-danger") {
			t.Errorf("%s without an error: renders a danger Notice with nothing to say", name)
		}
	}
}

// Falsification: add a .login-submit or .login-error rule back to any auth stylesheet -> RED.
func TestAuthCSS_NoLegacyLoginSelectors(t *testing.T) {
	for _, path := range []string{
		"static/css/login.css",
		"static/css/skins/iris-auth.css",
		"static/css/skins/oxfoundry-auth.css",
	} {
		b, err := fs.ReadFile(assets.StaticFS, path)
		if err != nil {
			t.Fatal(err)
		}
		for _, legacy := range []string{".login-submit", ".login-error"} {
			if strings.Contains(string(b), legacy) {
				t.Errorf("%s: still mentions %s", path, legacy)
			}
		}
	}
}

// The login eye toggle moved to login.js: it must be served and carry the
// behaviour, and admin.js must not keep the dead #toggle-pw branch.
func TestLoginJS_ServedAndAdminJSClean(t *testing.T) {
	login := staticGet(t, "/login.js")
	if login.Code != http.StatusOK || !strings.Contains(login.Body.String(), "pw-toggle") {
		t.Fatalf("/login.js: code %d, body lacks the pw-toggle behaviour", login.Code)
	}
	if !strings.Contains(renderLogin(t, context.Background()), "login.js") {
		t.Error("the login page does not load login.js")
	}
	if strings.Contains(staticGet(t, "/admin.js").Body.String(), "toggle-pw") {
		t.Error("admin.js still has the dead #toggle-pw branch (D3)")
	}
}

// vendorRows parses the asset rows of VENDOR.md: name, version and the sha256 of
// the output. A row that does not parse fails the test instead of being skipped.
func vendorRows(t *testing.T) map[string][2]string {
	t.Helper()
	raw, err := os.ReadFile("internal/assets/VENDOR.md")
	if err != nil {
		t.Fatal(err)
	}
	digest := regexp.MustCompile("^`[0-9a-f]{64}`$")
	rows := map[string][2]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "| "), " | ")
		if len(cells) < 6 {
			t.Fatalf("VENDOR.md row has %d cells, want 6: %.80s", len(cells), line)
		}
		name := strings.Trim(cells[0], "`")
		if !digest.MatchString(strings.TrimSpace(cells[4])) {
			t.Fatalf("VENDOR.md row %s: output sha256 cell %q is not a digest", name, cells[4])
		}
		if _, dup := rows[name]; dup {
			t.Fatalf("VENDOR.md has two rows for %s; a stale row can hide behind a correct one", name)
		}
		rows[name] = [2]string{strings.TrimSpace(cells[1]), strings.Trim(strings.TrimSpace(cells[4]), "`")}
	}
	if len(rows) < 7 {
		t.Fatalf("parsed %d VENDOR.md rows, want at least 7", len(rows))
	}
	return rows
}

// Every row of VENDOR.md names a file and the sha256 of its bytes. A hand-kept
// hash is the drift this guards: derive the truth from the embedded files.
// Falsification: bump htmx.min.js without the row -> RED.
func TestVendorMD_OutputHashesMatchEmbeddedBytes(t *testing.T) {
	for name, row := range vendorRows(t) {
		b, err := fs.ReadFile(assets.StaticFS, "static/"+name)
		if err != nil {
			t.Errorf("VENDOR.md names %s, which is not embedded: %v", name, err)
			continue
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != row[1] {
			t.Errorf("%s: VENDOR.md output sha256 %s, embedded bytes %s", name, row[1], got)
		}
	}
}

// htmx reports its own version; the VENDOR.md row must say the same.
func TestHtmx_VersionMatchesVendorRow(t *testing.T) {
	row, ok := vendorRows(t)["htmx.min.js"]
	if !ok {
		t.Fatal("VENDOR.md has no htmx.min.js row")
	}
	if !strings.Contains(staticGet(t, "/htmx.min.js").Body.String(), `version:"`+row[0]+`"`) {
		t.Errorf("htmx.min.js does not report version %s, the version VENDOR.md records", row[0])
	}
}
