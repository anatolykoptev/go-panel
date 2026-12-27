package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const testHMACKey = "0123456789abcdef0123456789abcdef"

func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/login",
		strings.NewReader("username=admin&password=demo"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == "panel_admin" {
			return c
		}
	}
	t.Fatalf("no session cookie (status %d)", rec.Code)
	return nil
}

// TestShowcase_RendersEveryComponentWithLiveTokens is the reviewer-facing
// golden check: the page carries a marker for each new component, and the
// CSRF token on its POST controls is one the panel will actually accept.
// Falsification: restore pm7-input on any showcase control.
func TestShowcase_RendersEveryComponentWithLiveTokens(t *testing.T) {
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	ck := loginCookie(t, h)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/showcase/", nil)
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, marker := range []string{
		// Falsification: remove the follow-up section and its native controls disappear.
		`class="tabs gp-tabs-nav"`, `class="card"`, `<optgroup label="Active"`,
		`class="textarea"`, `name="remind"`, `class="alert"`,
		// Falsification: remove one of the two kinds of filter bar.
		`<nav class="filter-bar"`, `<form method="get" action="/admin/showcase/" class="filter-bar"`,
		// Falsification: remove a layout component from Showcase and its marker disappears.
		`class="gp-stack"`, `class="page-header gp-page-header"`, `aria-label="Jump to examples"`, `class="empty gp-empty"`,
		`class="btn btn-primary"`, `class="btn btn-danger"`, `class="badge badge-orange"`, `class="badge badge-purple"`,
		`class="kpi-strip"`, `class="queue-row"`, `class="funnel"`, `class="gp-ring"`, `class="gp-barlist"`, `class="gp-columns"`, `class="stepper"`, `class="timeline"`, `class="occ-board"`,
		`<input class="input" type="text" id="sc-name"`, `<input class="input" type="datetime-local" id="sc-when"`,
		`<textarea id="sc-note" class="textarea"`,
		`class="dl-compact"`, `class="group"`, `class="list-row"`, `class="list-row-value"`, `<select id="sc-status" class="select">`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("showcase lacks %s", marker)
		}
	}
	m := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no _csrf token rendered on the page's POST controls")
	}

	post := func(tok string) int {
		f := url.Values{}
		if tok != "" {
			f.Set("_csrf", tok)
		}
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/showcase/take", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("HX-Request", "true")
		r.AddCookie(ck)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := post(m[1]); got != http.StatusOK {
		t.Errorf("POST with the page's own token: %d, want 200", got)
	}
	if got := post(""); got != http.StatusForbidden {
		t.Errorf("POST without token: %d, want 403", got)
	}
}

// The demo list opts into the new list features: chip labels and an emphasised row.
func TestExampleList_UsesFilterLabelsAndEmphasis(t *testing.T) {
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	ck := loginCookie(t, h)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/places", nil)
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, `class="filter-chip">Published</span>`) || !strings.Contains(body, `<tr class="row-emphasis">`) {
		t.Errorf("example list does not show a labelled chip and an emphasised row")
	}
}

// The list row's Answer action must hand htmx back a list row, not an
// unrelated queue row.
//
// Mutation: point the "Answer" action in showcase.templ back at
// /admin/showcase/take → RED.
func TestShowcase_AnswerActionReturnsListRow(t *testing.T) {
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	ck := loginCookie(t, h)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, showcasePath, nil)
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	i := strings.Index(body, `id="lr-answer"`)
	if i < 0 {
		t.Fatal("no lr-answer row on the showcase")
	}
	row := body[i:]
	if !strings.Contains(row[:strings.Index(row, `class="list-row-action"`)+400], `action="/admin/showcase/answer"`) {
		t.Fatalf("Answer does not post to /admin/showcase/answer")
	}
	tok := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(body)[1]
	f := url.Values{"_csrf": {tok}}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/admin/showcase/answer", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("HX-Request", "true")
	r.AddCookie(ck)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	out := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(out, `class="list-row"`) || !strings.Contains(out, `id="lr-answer"`) || strings.Contains(out, "queue-row") {
		t.Errorf("answer response is not a list row (code %d):\n%s", w.Code, out)
	}
}

// TestProse_RendersConsumerContent guards the shot gate's consumer-content page:
// plain semantic markup with no go-panel or Basecoat class on it.
func TestProse_RendersConsumerContent(t *testing.T) {
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/prose/", nil)
	req.AddCookie(loginCookie(t, h))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, marker := range []string{`<h1 id="prose">Consumer content</h1>`, "<details>", "<summary>", "<ol>", "<blockquote>", "<table>"} {
		if !strings.Contains(rec.Body.String(), marker) {
			t.Errorf("prose page lacks %s", marker)
		}
	}
}
