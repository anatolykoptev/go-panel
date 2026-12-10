package resource_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/csrf"
	"github.com/anatolykoptev/go-panel/resource"
	"golang.org/x/net/html"
)

var notifCSRFKey = []byte("0123456789abcdef0123456789abcdef")

// fakeNotifSource is an in-memory consumer store keyed by identity. It honours
// the identity it is given, exactly as a real source must, and records every
// identity it was called with so a test can prove go-panel passed the
// session's, not something else.
type fakeNotifSource struct {
	mu      sync.Mutex
	items   map[string][]resource.Notification
	idents  []string
	failAll error
	// unreadCalls counts Unread calls; panicWrite makes the mark calls panic.
	unreadCalls int
	panicWrite  bool
}

func newFakeNotifSource() *fakeNotifSource {
	return &fakeNotifSource{items: map[string][]resource.Notification{}}
}

func (f *fakeNotifSource) seen(ident string) {
	f.idents = append(f.idents, ident)
}

func (f *fakeNotifSource) Unread(_ context.Context, ident string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(ident)
	f.unreadCalls++
	if f.failAll != nil {
		return 0, f.failAll
	}
	n := 0
	for _, it := range f.items[ident] {
		if !it.Read {
			n++
		}
	}
	return n, nil
}

func (f *fakeNotifSource) List(_ context.Context, ident string, p resource.NotificationPage) ([]resource.Notification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(ident)
	if f.failAll != nil {
		return nil, f.failAll
	}
	all := f.items[ident]
	if p.Offset >= len(all) {
		return nil, nil
	}
	end := len(all)
	if p.Limit > 0 && p.Offset+p.Limit < end {
		end = p.Offset + p.Limit
	}
	return append([]resource.Notification(nil), all[p.Offset:end]...), nil
}

func (f *fakeNotifSource) MarkRead(_ context.Context, ident string, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(ident)
	if f.panicWrite {
		panic("store exploded")
	}
	for i := range f.items[ident] {
		for _, id := range ids {
			if f.items[ident][i].ID == id {
				f.items[ident][i].Read = true
			}
		}
	}
	return nil
}

func (f *fakeNotifSource) MarkAllRead(_ context.Context, ident string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen(ident)
	for i := range f.items[ident] {
		f.items[ident][i].Read = true
	}
	return nil
}

func (f *fakeNotifSource) unreadOf(ident string) int {
	n, _ := f.Unread(context.Background(), ident)
	return n
}

type notifRig struct {
	h      http.Handler
	src    *fakeNotifSource
	cookie map[string]*http.Cookie // by account id
}

// newNotifRig mounts a two-account panel; cfg edits the Config before New.
func newNotifRig(t *testing.T, src *fakeNotifSource, cfg func(*resource.Config)) *notifRig {
	t.Helper()
	store := newTestAccountStore()
	seedAccount(t, store, "u1", "alice@example.com", "s3cret", "admin")
	seedAccount(t, store, "u2", "bob@example.com", "s3cret", "admin")
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store: store, HMACKey: []byte("test-hmac-key-32-bytes-long-here"), BasePath: "/admin", SessionTTL: time.Hour,
	})
	c := resource.Config{Title: "Panel", BasePath: "/admin", Auth: a, CSRFKey: notifCSRFKey}
	if src != nil {
		c.Notifications = resource.NotificationsConfig{Source: src}
	}
	if cfg != nil {
		cfg(&c)
	}
	p := resource.New(c)
	resource.Register(p, openResource("things"))
	return &notifRig{h: p.Handler(), src: src, cookie: map[string]*http.Cookie{
		"u1": bcryptLogin(t, a, "alice@example.com", "s3cret"),
		"u2": bcryptLogin(t, a, "bob@example.com", "s3cret"),
	}}
}

func (g *notifRig) do(who, method, target string, form url.Values, token bool, htmx bool) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		if token {
			form.Set(csrf.FormField, csrf.Issue(notifCSRFKey, g.cookie[who].Value, csrf.DefaultTTL))
		}
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	req.AddCookie(g.cookie[who])
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, req)
	return w
}

func (g *notifRig) get(who, target string) *httptest.ResponseRecorder {
	return g.do(who, http.MethodGet, target, nil, false, false)
}

func notif(id, title string, read bool) resource.Notification {
	return resource.Notification{ID: id, Title: title, Read: read, CreatedAt: time.Now().Add(-5 * time.Minute), Level: resource.LevelWarning, URL: "/admin/things/"}
}

func twoUserSource() *fakeNotifSource {
	src := newFakeNotifSource()
	src.items["u1"] = []resource.Notification{notif("a1", "Alice job waiting", false), notif("a2", "Alice old", true)}
	src.items["u2"] = []resource.Notification{notif("b1", "Bob secret alert", false)}
	return src
}

// Red-on-revert: drop the Source check in mountNotifications (mount always) and
// the bell appears for a panel with no source; or make Disabled a no-op.
func TestNotifications_BellHiddenWithoutSourceOrWhenDisabled(t *testing.T) {
	cases := map[string]*notifRig{
		"no source": newNotifRig(t, nil, nil),
		"disabled": newNotifRig(t, twoUserSource(), func(c *resource.Config) {
			c.Notifications.Disabled = true
		}),
	}
	for name, g := range cases {
		body := g.get("u1", "/admin/things").Body.String()
		for _, frag := range []string{"gp-bell", "gp-notif-pop", "notifications/"} {
			if strings.Contains(body, frag) {
				t.Errorf("%s: page contains %q though no bell is configured", name, frag)
			}
		}
		if code := g.get("u1", "/admin/notifications/").Code; code != http.StatusNotFound {
			t.Errorf("%s: /admin/notifications/ = %d, want 404", name, code)
		}
	}
}

// Red-on-revert: stop copying the source's count into the chrome (Unread: 0 in
// chromeWith) and the pip disappears.
func TestNotifications_BadgeCountRendered(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	body := g.get("u1", "/admin/things").Body.String()
	for _, want := range []string{`class="badge gp-bell-badge" data-variant="destructive" aria-hidden="true">1<`, "1 unread", `data-gp-bell`, `id="gp-notif-pop"`, `hx-trigger="every 45s"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// Nothing unread: no pip.
	g.src.items["u1"][0].Read = true
	if body = g.get("u1", "/admin/things").Body.String(); strings.Contains(body, `gp-bell-badge"`) {
		t.Errorf("a pip is drawn with zero unread")
	}
}

// Red-on-revert: replace notifIdent's session lookup with a constant (or read
// the identity from the request) and u1 sees u2's rows / marks u2's items.
func TestNotifications_ScopedToSignedInIdentity(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)

	for _, target := range []string{"/admin/notifications/menu/", "/admin/notifications/"} {
		body := g.get("u1", target).Body.String()
		if !strings.Contains(body, "Alice job waiting") {
			t.Errorf("%s: u1 does not see their own notification", target)
		}
		if strings.Contains(body, "Bob secret alert") {
			t.Errorf("%s: u1 sees u2's notification", target)
		}
	}
	if body := g.get("u2", "/admin/notifications/menu/").Body.String(); strings.Contains(body, "Alice") {
		t.Error("u2 sees u1's notification")
	}

	// u1 tries to mark u2's item (and everything) read, naming u2's id and a
	// forged identity field: u2's rows stay unread.
	form := url.Values{"id": {"b1"}, "ident": {"u2"}, "user": {"u2"}}
	if w := g.do("u1", http.MethodPost, "/admin/notifications/read", form, true, false); w.Code != http.StatusSeeOther {
		t.Fatalf("read: %d", w.Code)
	}
	if got := g.src.unreadOf("u2"); got != 1 {
		t.Errorf("u1 marked u2's notification read (u2 unread = %d, want 1)", got)
	}
	if w := g.do("u1", http.MethodPost, "/admin/notifications/read-all", url.Values{"ident": {"u2"}}, true, false); w.Code != http.StatusSeeOther {
		t.Fatalf("read-all: %d", w.Code)
	}
	if got := g.src.unreadOf("u2"); got != 1 {
		t.Errorf("u1's mark-all touched u2 (u2 unread = %d, want 1)", got)
	}
	if got := g.src.unreadOf("u1"); got != 0 {
		t.Errorf("u1's own mark-all did nothing (unread = %d)", got)
	}
	for _, id := range g.src.idents {
		if id != "u1" && id != "u2" {
			t.Errorf("source called with identity %q, want a signed-in user id", id)
		}
	}
}

// Red-on-revert: mount the three POST routes with MountPage instead of
// MountAction (no CSRF check) and a token-less POST marks items read.
func TestNotifications_MarkEndpointsRequireCSRF(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	for _, target := range []string{"/admin/notifications/read", "/admin/notifications/read-all", "/admin/notifications/open"} {
		w := g.do("u1", http.MethodPost, target, url.Values{"id": {"a1"}, "href": {"/admin/things/"}}, false, false)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s without a token = %d, want 403", target, w.Code)
		}
		if got := g.src.unreadOf("u1"); got != 1 {
			t.Fatalf("%s: a token-less POST changed state (unread = %d)", target, got)
		}
	}
	// GET is not a mark endpoint.
	if code := g.get("u1", "/admin/notifications/read").Code; code == http.StatusOK || code == http.StatusSeeOther {
		t.Errorf("GET /read = %d, a state-changing route answers GET", code)
	}
}

// Red-on-revert: redirect to the posted href unchecked and "//evil.example"
// becomes an open redirect.
func TestNotifications_OpenFollowsOnlyLocalPaths(t *testing.T) {
	for href, want := range map[string]string{
		"/admin/things/":        "/admin/things/",
		"//evil.example/x":      "/admin/notifications/",
		"https://evil.example/": "/admin/notifications/",
		"javascript:alert(1)":   "/admin/notifications/",
		`/\evil.example`:        "/admin/notifications/",
		"":                      "/admin/notifications/",
	} {
		g := newNotifRig(t, twoUserSource(), nil)
		w := g.do("u1", http.MethodPost, "/admin/notifications/open", url.Values{"id": {"a1"}, "href": {href}}, true, false)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != want {
			t.Errorf("href %q: %d -> %q, want 303 -> %q", href, w.Code, w.Header().Get("Location"), want)
		}
		if g.src.unreadOf("u1") != 0 {
			t.Errorf("href %q: open did not mark the notification read", href)
		}
	}
}

func TestNotifications_UnsafeURLAndMarkupAreInert(t *testing.T) {
	src := newFakeNotifSource()
	src.items["u1"] = []resource.Notification{
		{ID: "x", Title: `<script>alert(1)</script>`, Body: `<img src=x onerror=1>`, URL: "javascript:alert(1)", Level: "pwn", CreatedAt: time.Now()},
	}
	g := newNotifRig(t, src, nil)
	body := g.get("u1", "/admin/notifications/menu/").Body.String()
	for _, bad := range []string{"<script>alert", "<img src=x", "javascript:", `class="gp-np-item gp-np-pwn`} {
		if strings.Contains(body, bad) {
			t.Errorf("menu contains %q", bad)
		}
	}
	if !strings.Contains(body, `data-level="info"`) || strings.Contains(body, `data-level="pwn"`) {
		t.Error("an unknown level did not fall back to info")
	}
}

func TestNotifications_PageIsPaginated(t *testing.T) {
	src := newFakeNotifSource()
	for i := 0; i < 25; i++ {
		src.items["u1"] = append(src.items["u1"], notif(fmt.Sprint("n", i), fmt.Sprintf("Item %02d", i), false))
	}
	g := newNotifRig(t, src, nil)
	p1 := g.get("u1", "/admin/notifications/").Body.String()
	if !strings.Contains(p1, "Item 19") || strings.Contains(p1, "Item 20") || !strings.Contains(p1, "page=2") {
		t.Error("page 1 should hold items 00-19 and link to page 2")
	}
	p2 := g.get("u1", "/admin/notifications/?page=2").Body.String()
	if !strings.Contains(p2, "Item 24") || strings.Contains(p2, "Item 19") || strings.Contains(p2, "page=3") {
		t.Error("page 2 should hold items 20-24 and no next link")
	}
	if menu := g.get("u1", "/admin/notifications/menu/").Body.String(); strings.Contains(menu, "Item 08") || !strings.Contains(menu, "Item 07") {
		t.Error("the dropdown should hold exactly the first 8 items")
	}
}

func TestNotifications_SourceFailureDegrades(t *testing.T) {
	src := twoUserSource()
	src.failAll = errors.New("db down")
	g := newNotifRig(t, src, nil)
	w := g.get("u1", "/admin/things")
	if w.Code != http.StatusOK {
		t.Fatalf("a failing source took the page down: %d", w.Code)
	}
	if strings.Contains(w.Body.String(), `gp-bell-badge"`) {
		t.Error("a pip is drawn though the count is unknown")
	}
	if body := g.get("u1", "/admin/notifications/menu/").Body.String(); !strings.Contains(body, "could not be loaded") {
		t.Error("the dropdown does not say the load failed")
	}
}

func TestNotifications_HTMXMarkReturnsMenuAndPip(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	w := g.do("u1", http.MethodPost, "/admin/notifications/read", url.Values{"id": {"a1"}}, true, true)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `hx-swap-oob="true"`) || strings.Contains(body, `gp-bell-badge"`) {
		t.Errorf("code %d; want 200 with an out-of-band pip showing no unread: %s", w.Code, body)
	}
}

func TestNotifications_SkippedWithoutCSRFKey(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), func(c *resource.Config) { c.CSRFKey = nil })
	body := g.get("u1", "/admin/things").Body.String()
	if strings.Contains(body, "gp-bell") {
		t.Error("the bell is drawn though its mark routes cannot be CSRF-protected")
	}
}

func TestNotifications_RussianWording(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), func(c *resource.Config) { c.Strings = resource.RussianStrings() })
	body := g.get("u1", "/admin/notifications/menu/").Body.String()
	for _, want := range []string{"Уведомления", "Прочитать все", "5 мин назад"} {
		if !strings.Contains(body, want) {
			t.Errorf("menu lacks %q", want)
		}
	}
}

// i18nNotificationPages renders the bell's surfaces for the strings audit
// (TestStrings_EveryFieldIsConsumed, TestDefaultsRenderUnchanged): every Strings
// field the feature owns must show up on one of them. The clock and the
// timestamps are fixed so the golden files are reproducible.
func i18nNotificationPages(t *testing.T, rec *i18nRecorder, o i18nOpts) {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	src := newFakeNotifSource()
	src.items["u1"] = []resource.Notification{
		{ID: "1", Title: "Ожидает одобрения", Body: "Платная задача ждёт подтверждения", URL: "/admin/items", Level: resource.LevelDanger, CreatedAt: ago(30 * time.Second)},
		{ID: "2", Title: "Запуск завершён", URL: "/admin/items", Level: resource.LevelSuccess, CreatedAt: ago(5 * time.Minute)},
		{ID: "3", Title: "Квота исчерпана на 80%", Level: resource.LevelWarning, CreatedAt: ago(3 * time.Hour)},
		{ID: "4", Title: "Недельная сводка", Level: resource.LevelInfo, CreatedAt: ago(48 * time.Hour), Read: true},
		{ID: "5", Title: "Старое уведомление", Level: resource.LevelInfo, CreatedAt: ago(30 * 24 * time.Hour), Read: true},
	}
	store := newTestAccountStore()
	i18nSeed(t, store, "u1", "op@example.com", "pw", "admin")
	a := i18nBcryptAuth(store, nil, auth.RateRule{})
	cfg := resource.Config{Title: "Панель", BasePath: "/admin", Auth: a, CSRFKey: i18nCSRFKey,
		Notifications: resource.NotificationsConfig{Source: src, Clock: func() time.Time { return now }}}
	if o.cfg != nil {
		o.cfg(&cfg)
	}
	p := resource.New(cfg)
	resource.Register(p, i18nEmptyList())
	h := p.Handler()
	ck := []*http.Cookie{bcryptLogin(t, a, "op@example.com", "pw")}
	rec.do("notifications-sidebar", h, i18nRequest(http.MethodGet, "/admin/nothing", nil, ck, false))
	rec.do("notifications-menu", h, i18nRequest(http.MethodGet, "/admin/notifications/menu/", nil, ck, true))
	rec.do("notifications-page", h, i18nRequest(http.MethodGet, "/admin/notifications/", nil, ck, false))
	rec.do("notifications-badge", h, i18nRequest(http.MethodGet, "/admin/notifications/badge/", nil, ck, true))
	form := url.Values{"id": {"1"}, "_csrf": {csrf.Issue(i18nCSRFKey, ck[0].Value, csrf.DefaultTTL)}}
	rec.do("notifications-read-htmx", h, i18nRequest(http.MethodPost, "/admin/notifications/read", form, ck, true))
	// Everything read: the empty state and no "mark all read".
	src.items["u1"] = nil
	rec.do("notifications-empty", h, i18nRequest(http.MethodGet, "/admin/notifications/menu/", nil, ck, true))
	src.failAll = errors.New("down")
	rec.do("notifications-failed", h, i18nRequest(http.MethodGet, "/admin/notifications/menu/", nil, ck, true))
}

// A consumer's own page or Resource at the notifications path wins: the
// feature is skipped (logged) rather than panicking the mux or shadowing it.
// "%6Eotifications" is the same first segment once decoded.
func TestNotifications_SkippedWhenPathTaken(t *testing.T) {
	for name, mount := range map[string]func(*resource.Panel){
		"page": func(p *resource.Panel) {
			p.MountPage(resource.PageSpec{Path: "notifications/mine", Handler: func(http.ResponseWriter, *http.Request) {}})
		},
		"encoded page": func(p *resource.Panel) {
			p.MountPage(resource.PageSpec{Path: "%6Eotifications", Handler: func(http.ResponseWriter, *http.Request) {}})
		},
		"resource": func(p *resource.Panel) { resource.Register(p, openResource("notifications")) },
	} {
		store := newTestAccountStore()
		seedAccount(t, store, "u1", "alice@example.com", "s3cret", "admin")
		a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{Store: store, HMACKey: []byte("test-hmac-key-32-bytes-long-here"), BasePath: "/admin", SessionTTL: time.Hour})
		p := resource.New(resource.Config{Title: "P", BasePath: "/admin", Auth: a, CSRFKey: notifCSRFKey,
			Notifications: resource.NotificationsConfig{Source: twoUserSource()}})
		resource.Register(p, openResource("things"))
		mount(p)
		cookie := bcryptLogin(t, a, "alice@example.com", "s3cret")
		req := httptest.NewRequest(http.MethodGet, "/admin/things", nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "data-gp-bell") {
			t.Errorf("%s: code %d, bell drawn despite a taken path", name, w.Code)
		}
	}
}

// Red-on-revert: call Unread once more in the page handler (or drop the cached
// count) and a full page costs two source calls.
func TestNotifications_PageMakesOneUnreadCall(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	before := g.src.unreadCalls
	if w := g.get("u1", "/admin/notifications/"); w.Code != http.StatusOK {
		t.Fatalf("page = %d", w.Code)
	}
	if got := g.src.unreadCalls - before; got != 1 {
		t.Errorf("Unread calls for one page = %d, want 1", got)
	}
}

// The badge route refreshes both counts: the pip is the poller and the rail
// count rides along out of band; the single-user sidebar polls the rail instead.
func TestNotifications_BadgeRefreshesPipAndRail(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	body := g.get("u1", "/admin/notifications/badge/").Body.String()
	for _, want := range []string{`id="gp-bell-state"`, `hx-get="/admin/notifications/badge/"`, `id="gp-bell-rail" class="gp-bell-rail" hx-swap-oob="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("badge response lacks %q: %s", want, body)
		}
	}
	rail := g.get("u1", "/admin/notifications/badge/?rail=1").Body.String()
	if !strings.Contains(rail, `hx-get="/admin/notifications/badge/?rail=1"`) || strings.Contains(rail, `id="gp-bell-state"`) {
		t.Errorf("rail-polling response wrong: %s", rail)
	}
}

// A panicking or failing write is logged and never escapes: a plain form gets
// 502, an htmx request gets the dropdown back (htmx would skip a 5xx swap).
func TestNotifications_WriteFailureIsContained(t *testing.T) {
	src := twoUserSource()
	src.panicWrite = true
	g := newNotifRig(t, src, nil)
	if w := g.do("u1", http.MethodPost, "/admin/notifications/read", url.Values{"id": {"a1"}}, true, false); w.Code != http.StatusBadGateway {
		t.Errorf("plain form: %d, want 502", w.Code)
	}
	w := g.do("u1", http.MethodPost, "/admin/notifications/read", url.Values{"id": {"a1"}}, true, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Alice job waiting") {
		t.Errorf("htmx: %d, want 200 with the dropdown", w.Code)
	}
}

// Red-on-revert: drop the BasePath default in profileFor and a panel mounted
// at /ops signs out to /admin/logout (404).
func TestSidebar_LogoutFollowsBasePath(t *testing.T) {
	store := newTestAccountStore()
	seedAccount(t, store, "u1", "alice@example.com", "s3cret", "admin")
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{Store: store, HMACKey: []byte("test-hmac-key-32-bytes-long-here"), BasePath: "/ops", SessionTTL: time.Hour})
	p := resource.New(resource.Config{Title: "P", BasePath: "/ops", Auth: a, CSRFKey: notifCSRFKey})
	resource.Register(p, openResource("things"))
	req := httptest.NewRequest(http.MethodPost, "/ops/login", strings.NewReader("email=alice@example.com&password=s3cret"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	lw := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(lw, req)
	page := httptest.NewRequest(http.MethodGet, "/ops/things", nil)
	for _, c := range lw.Result().Cookies() {
		page.AddCookie(c)
	}
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, page)
	body := w.Body.String()
	if !strings.Contains(body, `action="/ops/logout"`) || strings.Contains(body, `action="/admin/logout"`) {
		t.Errorf("sidebar logout does not follow BasePath")
	}
}

// --- Basecoat dropdown-menu bell -------------------------------------------

func parseHTML(t *testing.T, body string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, class string) bool {
	v, _ := attr(n, "class")
	for _, c := range strings.Fields(v) {
		if c == class {
			return true
		}
	}
	return false
}

// walk visits every element under n (depth first).
func walk(n *html.Node, f func(*html.Node)) {
	if n.Type == html.ElementNode {
		f(n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, f)
	}
}

func elements(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	walk(n, func(e *html.Node) {
		if match(e) {
			out = append(out, e)
		}
	})
	return out
}

func childElements(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			out = append(out, c)
		}
	}
	return out
}

func within(n, root *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if n == root {
			return true
		}
	}
	return false
}

// Basecoat's dropdown-menu.js binds `:scope > button` and `:scope > [data-popover]
// [role=menu]`; a popover that sits outside the root is a dead menu.
//
// Falsification: render the popover as a sibling of the root (the old
// bellPopover placement) -> RED.
func TestBell_BasecoatDropdownMarkup(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	doc := parseHTML(t, g.get("u1", "/admin/things").Body.String())
	roots := elements(doc, func(e *html.Node) bool {
		id, _ := attr(e, "id")
		return e.Data == "div" && id == "gp-bell-menu" && hasClass(e, "dropdown-menu")
	})
	if len(roots) != 1 {
		t.Fatalf("want one div.dropdown-menu#gp-bell-menu, got %d", len(roots))
	}
	root := roots[0]
	kids := childElements(root)
	if len(kids) != 2 || kids[0].Data != "button" || kids[1].Data != "div" {
		t.Fatalf("root children = %d elements, want a button then a [data-popover]", len(kids))
	}
	btn, pop := kids[0], kids[1]
	if v, _ := attr(btn, "aria-haspopup"); v != "menu" {
		t.Errorf("trigger aria-haspopup = %q, want menu", v)
	}
	if v, _ := attr(btn, "aria-controls"); v != "gp-notif-menu" {
		t.Errorf("trigger aria-controls = %q, want gp-notif-menu", v)
	}
	if _, ok := attr(pop, "data-popover"); !ok {
		t.Error("second child lacks data-popover")
	}
	if v, _ := attr(pop, "popover"); v != "manual" {
		t.Errorf("popover attribute = %q, want manual (top layer, escapes the sidebar's overflow)", v)
	}
	menus := elements(pop, func(e *html.Node) bool {
		id, _ := attr(e, "id")
		r, _ := attr(e, "role")
		return r == "menu" && id == "gp-notif-menu"
	})
	if len(menus) != 1 {
		t.Fatalf("popover holds %d role=menu#gp-notif-menu, want 1", len(menus))
	}
	for _, e := range elements(doc, func(e *html.Node) bool { id, _ := attr(e, "id"); return id == "gp-notif-pop" }) {
		if !within(e, root) {
			t.Error("#gp-notif-pop is outside the dropdown-menu root")
		}
	}
}

func levelSource() *fakeNotifSource {
	src := newFakeNotifSource()
	mk := func(id, title string, level resource.NotificationLevel, read bool) resource.Notification {
		n := notif(id, title, read)
		n.Level = level
		return n
	}
	src.items["u1"] = []resource.Notification{
		mk("i", "info row", resource.LevelInfo, false),
		mk("w", "warning row", resource.LevelWarning, false),
		mk("s", "success row", resource.LevelSuccess, true),
		mk("d", "danger row", resource.LevelDanger, false),
		mk("b", "bogus row", "bogus", false),
	}
	return src
}

// Each row shows its level by an icon and data-level (which the stripe reads);
// an unknown level is info; the primary action is a menuitem and Mark read is not.
//
// Falsification: drop the levelIcon call from notifRow, or the role="menuitem"
// from the primary action, or give Mark read a role -> RED.
func TestNotifRow_LevelIconAndStripe(t *testing.T) {
	g := newNotifRig(t, levelSource(), nil)
	doc := parseHTML(t, g.get("u1", "/admin/notifications/menu/").Body.String())
	rows := elements(doc, func(e *html.Node) bool { return e.Data == "li" && hasClass(e, "gp-np-item") })
	want := map[string]string{"info row": "info", "warning row": "warning", "success row": "success", "danger row": "danger", "bogus row": "info"}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	paths := map[string]string{}
	for _, row := range rows {
		var title string
		walk(row, func(e *html.Node) {
			if hasClass(e, "gp-np-t") && e.FirstChild != nil {
				title = e.FirstChild.Data
			}
		})
		level, _ := attr(row, "data-level")
		if level != want[title] {
			t.Errorf("%s: data-level = %q, want %q", title, level, want[title])
		}
		icons := elements(row, func(e *html.Node) bool { return e.Data == "svg" && hasClass(e, "gp-np-icon") })
		if len(icons) != 1 {
			t.Errorf("%s: %d svg.gp-np-icon, want 1", title, len(icons))
			continue
		}
		if v, _ := attr(icons[0], "aria-hidden"); v != "true" {
			t.Errorf("%s: icon is not aria-hidden", title)
		}
		var d strings.Builder
		walk(icons[0], func(e *html.Node) {
			v, _ := attr(e, "d")
			c, _ := attr(e, "r")
			d.WriteString(e.Data + v + c)
		})
		if prev, dup := paths[level]; dup && prev != d.String() {
			t.Errorf("%s: icon differs between rows of the same level", title)
		}
		paths[level] = d.String()
		links := elements(row, func(e *html.Node) bool { return hasClass(e, "gp-np-link") })
		if len(links) != 1 {
			t.Fatalf("%s: %d primary actions", title, len(links))
		}
		if r, _ := attr(links[0], "role"); r != "menuitem" && links[0].Data != "span" {
			t.Errorf("%s: primary action role = %q, want menuitem", title, r)
		}
		for _, m := range elements(row, func(e *html.Node) bool { return hasClass(e, "gp-np-mark") }) {
			if r, _ := attr(m, "role"); r != "menuitem" {
				t.Errorf("%s: Mark read role = %q, want menuitem (arrow-key reachable)", title, r)
			}
			if l, _ := attr(m, "aria-label"); !strings.Contains(l, title) {
				t.Errorf("%s: Mark read aria-label %q does not name the notification", title, l)
			}
		}
	}
	if len(paths) != 4 {
		t.Errorf("rows use %d distinct level icons, want 4", len(paths))
	}
	seen := map[string]string{}
	for level, d := range paths {
		if other, dup := seen[d]; dup {
			t.Errorf("levels %s and %s share one icon", level, other)
		}
		seen[d] = level
	}
}

// The dropdown's actions are menuitems (Basecoat's arrow-key list); the same
// rows on the full page are not inside a role=menu, so none of them may claim it.
//
// Falsification: emit role="menuitem" unconditionally in notifReadAll or on the
// Mark read button -> the page half goes RED; drop it in the menu -> the menu half.
func TestNotif_MenuitemRolesOnlyInMenu(t *testing.T) {
	g := newNotifRig(t, levelSource(), nil)
	count := func(url string) (items, markAll int) {
		doc := parseHTML(t, g.get("u1", url).Body.String())
		for _, e := range elements(doc, func(e *html.Node) bool { return hasClass(e, "gp-np-all") }) {
			if r, _ := attr(e, "role"); r == "menuitem" {
				markAll++
			}
		}
		items = len(elements(doc, func(e *html.Node) bool { r, _ := attr(e, "role"); return r == "menuitem" }))
		return items, markAll
	}
	if items, all := count("/admin/notifications/menu/"); all != 1 || items < 2 {
		t.Errorf("menu: %d menuitems, %d on Mark all read; want Mark all read and the rows as menuitems", items, all)
	}
	if items, all := count("/admin/notifications/"); items != 0 || all != 0 {
		t.Errorf("full page: %d role=menuitem elements, %d on Mark all read; want none outside a menu", items, all)
	}
}

// Level is shown by icon and stripe; a tinted row is out, and the styles stand
// on Basecoat's tokens, not PM7's.
//
// Falsification: add `.gp-np-item.unread{background:var(--tone-bg)}` or a
// `var(--pm7-menu-bg)` to notifStyles -> RED.
func TestNotifStyles_NoFullRowTint(t *testing.T) {
	g := newNotifRig(t, twoUserSource(), nil)
	body := g.get("u1", "/admin/things").Body.String()
	var css string
	for _, m := range regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllStringSubmatch(body, -1) {
		if strings.Contains(m[1], ".gp-np-item") {
			css = m[1]
		}
	}
	if css == "" {
		t.Fatal("no notification styles in the page")
	}
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	for _, r := range regexp.MustCompile(`([^{}@]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		if strings.Contains(r[1], ".unread") && regexp.MustCompile(`background`).MatchString(r[2]) {
			t.Errorf("rule %q sets a background: unread must not tint the row", strings.TrimSpace(r[1]))
		}
	}
	for _, bad := range []string{"--tone-bg", "var(--pm7-"} {
		if strings.Contains(css, bad) {
			t.Errorf("notification styles contain %q", bad)
		}
	}
	if !strings.Contains(css, "border-left:2px solid var(--tone") {
		t.Error("the thin left stripe is gone")
	}
}
