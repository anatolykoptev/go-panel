package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

func inboxGet(t *testing.T, target string) string {
	t.Helper()
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
	req.AddCookie(loginCookie(t, h))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", target, rec.Code)
	}
	return rec.Body.String()
}

// TestInbox_StatesOfTheDemo: the page every picture is taken from holds each part, and
// each state shows only its own. SplitView is the direct child of #content, which its
// height depends on.
// Falsification: wrap Inbox in another element, or drop a part from inbox.templ.
func TestInbox_StatesOfTheDemo(t *testing.T) {
	open := inboxGet(t, "/admin/inbox/?c=1")
	for _, marker := range []string{
		`class="gp-split" data-open`, `class="gp-inbox"`, `aria-current="true"`, `class="gp-thread"`, `data-side="note"`,
		`class="gp-composer"`, `class="gp-pick-bar"`, `class="gp-sheet"`, `class="gp-pane-fact"`, `class="gp-pane-actions"`, `class="gp-checks"`,
	} {
		if !strings.Contains(open, marker) {
			t.Errorf("the open conversation lacks %s", marker)
		}
	}
	at := strings.Index(open, `id="content"`)
	if at < 0 {
		t.Fatal("no #content")
	}
	inside := open[at:]
	inside = strings.TrimSpace(inside[strings.Index(inside, ">")+1:])
	if !strings.HasPrefix(inside, `<div class="gp-split"`) {
		t.Errorf("SplitView is not the direct child of #content: %.80s", inside)
	}
	for target, want := range map[string][2]bool{ // strip, failed
		"/admin/inbox/?c=1":             {false, false},
		"/admin/inbox/?c=1&show=strip":  {true, false},
		"/admin/inbox/?c=1&show=failed": {false, true},
	} {
		body := inboxGet(t, target)
		if got := strings.Contains(body, "gp-composer-strip"); got != want[0] {
			t.Errorf("%s: strip %v", target, got)
		}
		if got := strings.Contains(body, "data-failed"); got != want[1] {
			t.Errorf("%s: failed %v", target, got)
		}
	}
	closed := inboxGet(t, "/admin/inbox/?c=1&show=closed")
	if i := strings.Index(closed, `class="gp-pane-foot"`); i < 0 || strings.Contains(closed, `class="gp-composer"`) {
		t.Error("the closed conversation has no foot, or a composer beside it")
	} else if n := strings.Count(closed[i:i+strings.Index(closed[i:], `class="gp-sheet"`)], `data-variant="`); n != 3 {
		t.Errorf("%d buttons in the foot, want 3", n)
	}
	ask := inboxGet(t, "/admin/inbox/?c=1&show=channels")
	if !strings.Contains(ask, `class="gp-composer-first"`) || strings.Contains(ask, `name="channel" value="chat" checked`) {
		t.Error("the composer does not ask for the channel first")
	}
	if mail := inboxGet(t, "/admin/inbox/?c=1&show=channels&to=email"); !strings.Contains(mail, `value="email" checked`) {
		t.Error("the link of a channel does not choose it on the server")
	}
	if !strings.Contains(open, "<p data-strong> 12 January – 11 February, 240</p>") {
		t.Error("no strong line in an offer")
	}
	pinned := inboxGet(t, "/admin/inbox/?c=1&show=pinned")
	if !strings.Contains(pinned, `class="gp-pin" href="#line-place"`) || !strings.Contains(pinned, `id="line-place"`) || strings.Contains(open, `class="gp-pin"`) {
		t.Error("a pinned question leads nowhere, or is pinned without being asked for")
	}
	if strings.Count(open, `data-gp-opens="do"`) != 5 || !strings.Contains(open, `<dialog class="gp-sheet" id="do"`) {
		t.Error("a form does not open from the menu, the steps, the checklist and both links to book")
	}
	if list := inboxGet(t, "/admin/inbox/"); strings.Contains(list, "data-open") || strings.Contains(list, "<textarea") {
		t.Error("the list alone holds an open conversation")
	}
}

// The same inbox can keep its controls beside the thread. Reverting the
// AsideViews assignment must put the old modal back and fail this check.
func TestInbox_WorkInPlace(t *testing.T) {
	html := inboxGet(t, "/admin/inbox/?c=1&show=aside")
	main, aside, ok := strings.Cut(html, `id="gp-aside"`)
	aside, _, _ = strings.Cut(aside, "</aside>")
	if !ok || strings.Contains(main, `class="gp-sheet"`) ||
		!strings.Contains(main, `aria-controls="stage"`) || !strings.Contains(aside, `aria-controls="stage"`) ||
		!strings.Contains(aside, `<section class="gp-sheet" id="do"`) || strings.Contains(aside, "<dialog") ||
		strings.Contains(aside, "popovertarget=") || strings.Count(html, `data-gp-opens="do"`) != 5 {
		t.Error("the controls and forms must share the customer pane and keep all five entry points")
	}
	// A button cannot fall back to a page like a link. It must address one
	// of the sheets actually supplied by this split, even in nested menus.
	buttons := regexp.MustCompile(`<[^>]+ data-gp-view\b[^>]*>`).FindAllString(html, -1)
	if len(buttons) == 0 {
		t.Fatal("no menu controls in the split")
	}
	target := regexp.MustCompile(` aria-controls="([^"]+)"`)
	for _, button := range buttons {
		match := target.FindStringSubmatch(button)
		if len(match) != 2 || strings.Count(aside, `<section class="gp-sheet" id="`+match[1]+`"`) != 1 {
			t.Errorf("missing or ambiguous side view for %s", button)
		}
	}
}

// TestInbox_TaskForm: one address serves the page and the form alone, and a refusal
// keeps what was typed.
// Falsification: answer htmx with the whole page, drop Notes from the refused form, or answer
// it with 422, which htmx swaps into a sheet only.
func TestInbox_TaskForm(t *testing.T) {
	if page := inboxGet(t, inboxTaskPath); !strings.Contains(page, `id="content"`) || !strings.Contains(page, `id="task-form"`) {
		t.Error("the form has no page of its own")
	}
	h := buildPanel([]byte(testHMACKey), "admin", "demo").Handler()
	cookie := loginCookie(t, h)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
		req.Header.Set("HX-Request", "true")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	form := do(http.MethodGet, inboxTaskPath, "").Body.String()
	if strings.Contains(form, `id="content"`) || !strings.Contains(form, `id="task-form"`) {
		t.Fatalf("htmx does not get the form alone: %.120s", form)
	}
	_, token, _ := strings.Cut(form, `name="`+components.CSRFField+`" value="`)
	token, _, _ = strings.Cut(token, `"`)
	send := func(title string) *httptest.ResponseRecorder {
		return do(http.MethodPost, inboxTaskSave, url.Values{components.CSRFField: {token}, "title": {title}, "notes": {"two photos"}}.Encode())
	}
	if refused := send(" "); refused.Code != http.StatusOK || !strings.Contains(refused.Body.String(), "two photos") || !strings.Contains(refused.Body.String(), `role="alert"`) {
		t.Errorf("refused: %d %s", refused.Code, refused.Body)
	}
	if saved := send("Ask for photos"); saved.Header().Get("HX-Redirect") == "" {
		t.Errorf("saved: %d, no redirect", saved.Code)
	}
}
