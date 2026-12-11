package resource_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/shell"
)

// defEnv is a multi-user panel whose settings area the test never mounts unless
// it says so: the subject is what a panel gets for free.
type defEnv struct {
	p     *resource.Panel
	a     *auth.BcryptTOTPAuth
	store *settingsStore
}

func newDefEnv(t *testing.T, cfg func(*resource.Config), setup func(*resource.Panel, *defEnv)) (*defEnv, http.Handler) {
	t.Helper()
	base := newTOTPTestStore()
	i18nSeed(t, base.testAccountStore, "own", "owner@example.com", owner0PW, auth.RoleOwner)
	i18nSeed(t, base.testAccountStore, "mgr", "manager@example.com", "manager-password-1", "manager")
	base.byID["own"].Name = "Olga Owner"
	store := &settingsStore{totpTestStore: base}
	a := i18nBcryptAuth(store, nil, auth.RateRule{})
	c := resource.Config{Title: "Default Panel", BasePath: "/admin", Auth: a, CSRFKey: i18nCSRFKey}
	if cfg != nil {
		cfg(&c)
	}
	p := resource.New(c)
	e := &defEnv{p: p, a: a, store: store}
	if setup != nil {
		setup(p, e)
	}
	return e, p.Handler()
}

func get(t *testing.T, h http.Handler, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func queueResource(name string) resource.Resource {
	return resource.Resource{
		Name: name, Title: "Queue", Group: "Data",
		Sort: admintable.Spec{
			Columns:    []admintable.Column{{Key: "name", Label: "Name", SQLExpr: "n.name", Sortable: true}},
			DefaultKey: "name", DefaultDir: admintable.Asc,
		},
		Lister: func(context.Context, resource.ListQuery) ([]resource.Row, int, error) { return nil, 0, nil },
	}
}

// A panel that never mentions settings still gets the area, its pages and the
// gear.
//
// Falsification: drop the mountDefaultSettings call from page.go finalize -> RED
// (404 on every route, no gear).
func TestSettingsDefault_MountedWithoutAnyCall(t *testing.T) {
	e, h := newDefEnv(t, nil, nil)
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	rec := get(t, h, "/admin/settings", sess)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/admin/settings/profile/" {
		t.Fatalf("GET /admin/settings = %d -> %q, want 302 -> /admin/settings/profile/", rec.Code, rec.Header().Get("Location"))
	}
	for _, path := range []string{"/admin/settings/profile/", "/admin/settings/appearance/", "/admin/settings/security/"} {
		if rec := get(t, h, path, sess); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200 (the area is on by default, with the authenticator's own store)", path, rec.Code)
		}
	}
	body := get(t, h, "/admin/settings/profile/", sess).Body.String()
	if !strings.Contains(body, `class="sidebar-gear active"`) || !strings.Contains(body, `href="/admin/settings/"`) {
		t.Error("the gear is missing or not active on a settings page")
	}
}

// Disabled is the opt-out: no route, no link.
//
// Falsification: ignore cfg.Disabled in MountSettings -> RED.
func TestSettingsDefault_DisabledMeansNoRouteNoLink(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.SetProfile(shell.ProfileConfig{Name: "Olga"})
		p.MountSettings(resource.SettingsConfig{Disabled: true})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	for _, path := range []string{"/admin/settings", "/admin/settings/profile/", "/admin/settings/appearance/"} {
		if rec := get(t, h, path, sess); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d with Disabled, want 404", path, rec.Code)
		}
	}
	body := renderSkinned(t, e.p, sess)
	for _, bad := range []string{`href="/admin/settings`, `class="sidebar-gear`, "gp-gear-icon\""} {
		if strings.Contains(body, bad) {
			t.Errorf("a settings link renders with Disabled: %s", bad)
		}
	}
}

// Explicit calls EXTEND the area: any number of MountSettings, AddSettingsPage
// before or after, never a panic and never a second /settings route.
//
// Falsification: restore the "called twice" panic in MountSettings -> RED.
func TestSettingsDefault_LaterCallsExtend(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.AddSettingsPage(resource.SettingsPage{ID: "one", Title: "One", Body: templ.Raw(`<p id="one-body"></p>`)})
		p.MountSettings(resource.SettingsConfig{Pages: []resource.SettingsPage{{ID: "two", Title: "Two", Body: templ.Raw(`<p id="two-body"></p>`)}}})
		p.MountSettings(resource.SettingsConfig{})
		p.AddSettingsPage(resource.SettingsPage{ID: "three", Title: "Three", Body: templ.Raw(`<p id="three-body"></p>`)})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	nav := get(t, h, "/admin/settings/one/", sess).Body.String()
	for _, want := range []string{`id="one-body"`, `href="/admin/settings/two/"`, `href="/admin/settings/three/"`, "Profile", "Appearance"} {
		if !strings.Contains(nav, want) {
			t.Errorf("settings page lacks %q after the extending calls", want)
		}
	}
	for _, id := range []string{"two", "three"} {
		if rec := get(t, h, "/admin/settings/"+id+"/", sess); rec.Code != http.StatusOK {
			t.Errorf("page %s = %d, want 200", id, rec.Code)
		}
	}
	// A page ID taken is still loud.
	defer func() {
		if recover() == nil {
			t.Error("a duplicate page ID must panic")
		}
	}()
	newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.AddSettingsPage(resource.SettingsPage{ID: "x", Title: "X", Body: templ.Raw("x")})
		p.AddSettingsPage(resource.SettingsPage{ID: "x", Title: "X", Body: templ.Raw("x")})
	})
}

// A later MountSettings that brings a Store upgrades a store-less area: the
// Security page and the password POST route appear.
//
// Falsification: drop the mountWrites call in extend -> RED (POST 404).
func TestSettingsDefault_LaterStoreEnablesPasswordRoutes(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, e *defEnv) {
		p.MountSettings(resource.SettingsConfig{}) // explicit, no store: Security has nothing
		p.MountSettings(resource.SettingsConfig{Store: e.store})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	if rec := get(t, h, "/admin/settings/security/", sess); rec.Code != http.StatusOK {
		t.Fatalf("security after the store arrived = %d, want 200", rec.Code)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/settings/security/password/", strings.NewReader("current_password=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(sess)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound || rec.Code == http.StatusMethodNotAllowed {
		t.Errorf("POST password = %d, the route was not mounted by the extending call", rec.Code)
	}
}

// An explicit MountSettings with no Store means no account rows, even though the
// authenticator could supply one: the consumer said so.
func TestSettingsDefault_ExplicitNoStoreStaysStoreless(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) { p.MountSettings(resource.SettingsConfig{}) })
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	if rec := get(t, h, "/admin/settings/security/", sess); rec.Code != http.StatusNotFound {
		t.Errorf("security with an explicit store-less mount = %d, want 404", rec.Code)
	}
}

// Appearance is the one page a single-user (HMAC) panel has, and the sidebar
// still reaches it.
func TestSettingsDefault_SingleUserPanelGetsAppearance(t *testing.T) {
	p, a := pickerPanel("", nil)
	h := p.Handler()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/login", strings.NewReader("username=op&password=pw"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(rec, req)
	var sess *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if strings.HasPrefix(c.Name, "panel_") {
			sess = c
		}
	}
	if sess == nil {
		t.Fatalf("login set no session cookie (status %d)", rec.Code)
	}
	if rec := get(t, h, "/admin/settings/appearance/", sess); rec.Code != http.StatusOK {
		t.Fatalf("appearance = %d, want 200", rec.Code)
	}
	if rec := get(t, h, "/admin/settings/profile/", sess); rec.Code != http.StatusNotFound {
		t.Errorf("profile on a panel with no per-operator identity = %d, want 404", rec.Code)
	}
	body := get(t, h, "/admin/settings/appearance/", sess).Body.String()
	if !strings.Contains(body, `href="/admin/settings/"`) || !strings.Contains(body, "gp-gear-icon") {
		t.Error("the single-user sidebar lacks the SVG Settings item")
	}
}

// A Resource named settings, or a MountPage on the path, keeps it: the default
// skips itself and logs; it never panics a consumer's startup.
func TestSettingsDefault_YieldsToAnExistingSettingsPath(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		resource.Register(p, queueResource("settings"))
	}) // reaching here means Handler() did not panic
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	if rec := get(t, h, "/admin/settings", sess); rec.Code != http.StatusOK {
		t.Errorf("the consumer's settings Resource = %d, want its own list (200)", rec.Code)
	}
}

// G1/G2: the gear sits in the profile row, right after the name, as an SVG
// button; a badge adds a count pip and names it in the label.
//
// Falsification: render the gear before the name block in layout.templ -> RED on
// the order check; drop settingsBadgeOf -> RED on the pip.
func TestSettingsGear_BesideTheNameWithBadge(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.SetProfile(shell.ProfileConfig{SettingsBadge: func(context.Context) string { return "2" }})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	body := get(t, h, "/admin/settings/appearance/", sess).Body.String()
	name := strings.Index(body, `class="sidebar-profile-name"`)
	gear := strings.Index(body, `class="sidebar-gear active"`)
	row := strings.Index(body, `class="sidebar-profile"`)
	if row < 0 || name < row || gear < name {
		t.Fatalf("want profile row, name, then gear in order; got row=%d name=%d gear=%d", row, name, gear)
	}
	end := strings.Index(body[row:], `class="sidebar-item`) // first item after the row: the rail item
	if end < 0 || gear > row+end {
		t.Error("the gear is not inside the profile row")
	}
	for _, want := range []string{`aria-label="Settings, 2 waiting"`, `title="Settings, 2 waiting"`, `class="sidebar-gear-badge"`, `<svg class="gp-gear-icon"`, `aria-current="page"`} {
		if !strings.Contains(body, want) {
			t.Errorf("gear markup lacks %s", want)
		}
	}
	if strings.Contains(body, `sidebar-icon">&#x2699;`) {
		t.Error("a glyph gear renders; the gear is an SVG")
	}
	// Off a settings page the gear is not active, and a zero badge draws no pip.
	e2, h2 := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		resource.Register(p, queueResource("queue"))
	})
	s2 := bcryptLogin(t, e2.a, "owner@example.com", owner0PW)
	plain := get(t, h2, "/admin/queue", s2).Body.String()
	if strings.Contains(plain, `sidebar-gear active`) || strings.Contains(plain, `class="sidebar-gear-badge"`) {
		t.Error("gear active or badged outside the settings area with no badge func")
	}
	if !strings.Contains(plain, `class="sidebar-gear"`) {
		t.Error("the gear is missing outside the settings area")
	}
}

// LegacySettingsRow keeps the pre-gear row for a consumer that needs it.
func TestSettingsGear_LegacyRowOptOut(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.SetProfile(shell.ProfileConfig{LegacySettingsRow: true})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	body := get(t, h, "/admin/settings/appearance/", sess).Body.String()
	if strings.Contains(body, `class="sidebar-gear`) || !strings.Contains(body, `sidebar-icon">&#x2699;`) {
		t.Error("LegacySettingsRow must render the old glyph row and no gear")
	}
}

// G3 + G4 + G5: a page served at its own URL is listed with a badge, has no
// /settings/<id>/ route, renders in the frame through RenderSettings, and a
// Resource can live there without a sidebar item.
//
// Falsification: skip the URL branch in mountEntry -> RED (route answers);
// drop Resource.SettingsPage handling in inSettingsFrame -> RED (no frame).
func TestSettingsPages_URLEntryRenderSettingsAndResource(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		queue := queueResource("queue")
		queue.SettingsPage = "queue"
		queue.RequiredRole = auth.RoleOwner // the link and the route must agree (checked at Handler())
		resource.Register(p, queue)
		p.MountSettings(resource.SettingsConfig{Pages: []resource.SettingsPage{
			{ID: "queue", Title: "Queue", URL: "/admin/queue", RequiredRole: auth.RoleOwner, Badge: func(context.Context) string { return "5" }},
			{ID: "wizard", Title: "Wizard", URL: "/admin/wizard/"},
		}})
		p.MountPage(resource.PageSpec{Path: "wizard", Handler: func(w http.ResponseWriter, r *http.Request) {
			if err := p.RenderSettings(w, r, "wizard", http.StatusTeapot, "New thing", "Fill it in.", templ.Raw(`<p id="wizard-body"></p>`)); err != nil {
				t.Errorf("RenderSettings: %v", err)
			}
		}})
	})
	owner := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	mgr := bcryptLogin(t, e.a, "manager@example.com", "manager-password-1")

	if rec := get(t, h, "/admin/settings/queue/", owner); rec.Code != http.StatusNotFound {
		t.Errorf("/settings/queue/ = %d, want 404: a URL entry has no route of its own", rec.Code)
	}
	// G4: the consumer handler's status and body inside the frame, entry active.
	rec := get(t, h, "/admin/wizard/", owner)
	b := rec.Body.String()
	if rec.Code != http.StatusTeapot {
		t.Errorf("RenderSettings status = %d, want 418", rec.Code)
	}
	for _, want := range []string{`id="wizard-body"`, "gp-set-layout", "New thing", "Fill it in.", `class="sidebar-gear active"`, `href="/admin/wizard/" aria-current="page"`} {
		if !strings.Contains(b, want) {
			t.Errorf("RenderSettings output lacks %q", want)
		}
	}
	// G3: the badge, and the role hides the link (never the gate).
	if !strings.Contains(b, `class="gp-set-nav-badge">5<`) || !strings.Contains(b, `href="/admin/queue"`) {
		t.Error("the owner's sub-nav lacks the queue entry or its badge")
	}
	if mb := get(t, h, "/admin/wizard/", mgr).Body.String(); strings.Contains(mb, `href="/admin/queue"`) {
		t.Error("a manager sees the owner-only entry")
	}
	// G5: the resource list sits in the frame, gear active, no sidebar item.
	list := get(t, h, "/admin/queue", owner).Body.String()
	if !strings.Contains(list, "gp-set-layout") || !strings.Contains(list, `class="sidebar-gear active"`) {
		t.Error("the resource list is not in the settings frame")
	}
	if strings.Contains(list, `class="sidebar-label">Queue<`) {
		t.Error("a Resource with SettingsPage still has a sidebar item")
	}
}

func TestSettingsPages_UnknownSettingsPageOnAResourcePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Resource.SettingsPage naming no entry must panic at Handler()")
		}
	}()
	newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		r := queueResource("queue")
		r.SettingsPage = "nope"
		resource.Register(p, r)
	})
}

// The home of a panel whose only open page lives behind the gear lands there,
// not on the empty placeholder.
//
// Falsification: drop the consumer-page branch in handleIndex -> RED.
func TestSettingsPages_HomeLandsOnAGearHostedResource(t *testing.T) {
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		r := queueResource("queue")
		r.SettingsPage = "queue"
		resource.Register(p, r)
		p.MountSettings(resource.SettingsConfig{Pages: []resource.SettingsPage{{ID: "queue", Title: "Queue", URL: "/admin/queue"}}})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	rec := get(t, h, "/admin/", sess)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/queue" {
		t.Errorf("GET /admin/ = %d -> %q, want 303 -> /admin/queue", rec.Code, rec.Header().Get("Location"))
	}
}

// The single-user sidebar item follows a consumer's own SettingsURL, and the
// collapsed sidebar takes the hidden profile gear out of the tab order.
//
// Falsification: set SettingsLink to the area URL in chromeStateFrom -> RED;
// remove the .sidebar.collapsed .sidebar-gear rule -> RED.
func TestSettingsGear_SingleUserUsesCustomURLAndCollapsedGearLeavesTabOrder(t *testing.T) {
	p, _ := pickerPanel("", nil)
	p.SetProfile(shell.ProfileConfig{SettingsURL: "/admin/prefs/"})
	h := p.Handler()
	_ = h
	body := renderSkinned(t, p)
	if !strings.Contains(body, `href="/admin/prefs/"`) || strings.Contains(body, `class="sidebar-item sidebar-rail-only"`) && strings.Contains(body, `href="/admin/settings/"`) {
		t.Error("the single-user Settings item ignores ProfileConfig.SettingsURL")
	}
	if !strings.Contains(pageCSS(t, body), ".sidebar.collapsed .sidebar-gear{display:none}") {
		t.Error("the collapsed sidebar leaves the profile gear focusable")
	}
}

// The default mount brings the password and sign-out-elsewhere POST routes with
// it, behind CSRF: a POST with no token is refused, not 404/405.
//
// Falsification: drop the mountWrites call from mountSettings -> RED (404/405).
func TestSettingsDefault_PasswordRoutesMountedImplicitlyBehindCSRF(t *testing.T) {
	e, h := newDefEnv(t, nil, nil)
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	for _, path := range []string{"/admin/settings/security/password/", "/admin/settings/security/sessions/"} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("current_password=x"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(sess)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "invalid CSRF token") {
			t.Errorf("POST %s without a CSRF token = %d %q, want 403 invalid CSRF token from a mounted route", path, rec.Code, rec.Body.String())
		}
	}
}

// An escaped spelling of the settings path is the same route to the mux: the
// default must see that and yield instead of panicking the consumer's startup.
func TestSettingsDefault_YieldsToAnEscapedSettingsPage(t *testing.T) {
	_, _ = newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.MountPage(resource.PageSpec{Path: "%73ettings", Handler: func(http.ResponseWriter, *http.Request) {}})
	})
}

// A Resource bound to a settings entry must agree with it: wrong URL or a role
// mismatch is a setup panic, not a link that opens another page.
func TestSettingsPages_ResourceBindingMustAgree(t *testing.T) {
	cases := map[string]func(*resource.Resource, *[]resource.SettingsPage){
		"entry is not URL-backed": func(r *resource.Resource, pg *[]resource.SettingsPage) {
			r.SettingsPage = "body"
			*pg = []resource.SettingsPage{{ID: "body", Title: "B", Body: templ.Raw("x")}}
		},
		"built-in page": func(r *resource.Resource, _ *[]resource.SettingsPage) { r.SettingsPage = "appearance" },
		"other route": func(r *resource.Resource, pg *[]resource.SettingsPage) {
			r.SettingsPage = "q"
			*pg = []resource.SettingsPage{{ID: "q", Title: "Q", URL: "/admin/elsewhere"}}
		},
		"trailing slash": func(r *resource.Resource, pg *[]resource.SettingsPage) {
			r.SettingsPage = "q"
			*pg = []resource.SettingsPage{{ID: "q", Title: "Q", URL: "/admin/queue/"}}
		},
		"role mismatch": func(r *resource.Resource, pg *[]resource.SettingsPage) {
			r.SettingsPage, r.RequiredRole = "q", auth.RoleOwner
			*pg = []resource.SettingsPage{{ID: "q", Title: "Q", URL: "/admin/queue"}}
		},
	}
	for name, mod := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("want a setup-time panic at Handler()")
				}
			}()
			newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
				r := queueResource("queue")
				var pages []resource.SettingsPage
				mod(&r, &pages)
				resource.Register(p, r)
				if len(pages) > 0 {
					p.MountSettings(resource.SettingsConfig{Pages: pages})
				}
			})
		})
	}
}

// The badge callback runs once per render, not once per template that shows it.
func TestSettingsGear_BadgeCallbackRunsOncePerRender(t *testing.T) {
	var calls int
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.SetProfile(shell.ProfileConfig{SettingsBadge: func(context.Context) string { calls++; return "2" }})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	calls = 0
	get(t, h, "/admin/settings/appearance/", sess)
	if calls != 1 {
		t.Errorf("SettingsBadge ran %d times for one page render, want 1", calls)
	}
}

// Escaped spellings of the settings route are the same route to the mux, for a
// page and for a Resource name alike, and a literal escaped slash is not.
func TestSettingsDefault_YieldsToEscapedResourceNameAndKeepsLiteralSlash(t *testing.T) {
	newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) { resource.Register(p, queueResource("%73ettings")) })
	e, h := newDefEnv(t, nil, func(p *resource.Panel, _ *defEnv) {
		p.MountPage(resource.PageSpec{Path: "settings%2Fcustom", Handler: func(http.ResponseWriter, *http.Request) {}})
	})
	sess := bcryptLogin(t, e.a, "owner@example.com", owner0PW)
	if rec := get(t, h, "/admin/settings/profile/", sess); rec.Code != http.StatusOK {
		t.Errorf("a literal settings%%2Fcustom page must not disable the area: profile = %d", rec.Code)
	}
}
