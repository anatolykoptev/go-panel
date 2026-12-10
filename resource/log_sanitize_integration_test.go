package resource_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/csrf"
	"github.com/anatolykoptev/go-panel/resource"
	"github.com/anatolykoptev/go-panel/tenant"
)

// doDeleteRequestErr sends an authenticated POST /{id}/delete with a CSRF
// token. The Writer.Delete closure returns an error to trigger the error log
// path where the id is emitted as a structured log attribute. Returns the
// captured slog text output.
func doDeleteRequestErr(t *testing.T, p *resource.Panel, idPath string) (logOut string, statusCode int) {
	t.Helper()
	cookieVal, _ := loginAndGetCookie(t, p)
	tok := csrf.Issue(testCSRFKey, cookieVal, csrf.DefaultTTL)
	form := url.Values{"_csrf": {tok}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/admin/items/"+idPath+"/delete",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)
	slog.SetDefault(prev)

	return buf.String(), w.Code
}

// TestDeleteHandler_LogSanitisation_NoControlChars (F1) verifies that an id
// containing a newline and an ANSI escape sequence is sanitised before
// reaching the structured log. The sanitised id attribute must not contain
// the escaped control-character sequences that the TextHandler produces when
// fed raw control chars.
//
// Mutation: at the call site (resource.go deleteHandler slog.Error), pass the
// raw id instead of sanitizeForLog(id). F1 → RED: the log would contain
// id="evil\nlog\x1b[31mforge" (quoted, with \n and \x1b escape sequences).
func TestDeleteHandler_LogSanitisation_NoControlChars(t *testing.T) {
	p := newWriterPanel()
	r := writerResource(
		func(_ context.Context, _ tenant.Tenant, _ string) (map[string]string, error) {
			return map[string]string{}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, _ map[string]string) error {
			return nil
		},
	)
	r.Writer.Delete = func(_ context.Context, _ tenant.Tenant, _ string) error {
		return errors.New("forced delete error")
	}
	resource.Register(p, r)

	// Craft an id with a newline (log forgery) and an ANSI red escape (terminal
	// control). Percent-encode them so the mux URL-decodes them into the path
	// value: %0A = \n, %1B = ESC.
	craftedID := "evil%0Alog%1B[31mforge"
	logOut, code := doDeleteRequestErr(t, p, craftedID)

	if code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from delete error, got %d", code)
	}

	// F1: the id attribute must be the sanitised value (control chars stripped),
	// not the raw value (which the TextHandler would quote and escape).
	// Sanitised: id=evillog[31mforge (unquoted, no escape sequences)
	// Raw (mutation): id="evil\nlog\x1b[31mforge" (quoted, with \n and \x1b)
	if strings.Contains(logOut, `\x1b`) {
		t.Errorf("F1: ESC escape sequence \\x1b found in log — control char not stripped from id\nlog:\n%s", logOut)
	}
	if strings.Contains(logOut, `\n`) {
		// Check it's in the id attribute, not the msg or err fields.
		// The msg is "resource: delete failed" (no \n), err is "forced delete error" (no \n).
		// So any \n in the output must come from the id.
		t.Errorf("F1: newline escape sequence \\n found in log — control char not stripped from id\nlog:\n%s", logOut)
	}
	// Verify the sanitised id value is present (control chars gone, not just escaped).
	if !strings.Contains(logOut, "id=evillog[31mforge") {
		t.Errorf("F1: expected sanitised id=evillog[31mforge in log, not found\nlog:\n%s", logOut)
	}
}

// TestDeleteHandler_LogSanitisation_BoundedLength (F2) verifies that an
// oversized id is truncated to maxLogIDLen (256) runes in the log attribute.
//
// Mutation: raise maxLogIDLen to a value larger than the test input (e.g.
// 10000). F2 → RED: the id attribute would be 1000 runes, far exceeding 256.
func TestDeleteHandler_LogSanitisation_BoundedLength(t *testing.T) {
	p := newWriterPanel()
	r := writerResource(
		func(_ context.Context, _ tenant.Tenant, _ string) (map[string]string, error) {
			return map[string]string{}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, _ map[string]string) error {
			return nil
		},
	)
	r.Writer.Delete = func(_ context.Context, _ tenant.Tenant, _ string) error {
		return errors.New("forced delete error")
	}
	resource.Register(p, r)

	// An id far over the 256-rune cap: 1000 'A' characters.
	oversizedID := strings.Repeat("A", 1000)
	logOut, code := doDeleteRequestErr(t, p, oversizedID)

	if code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from delete error, got %d", code)
	}

	// F2: extract the id= value from the log and check its rune length.
	// TextHandler format: ... id=AAAA... err=...
	idStart := strings.Index(logOut, "id=")
	if idStart < 0 {
		t.Fatalf("F2: no id= attribute found in log output\nlog:\n%s", logOut)
	}
	idStart += len("id=")
	idEnd := strings.Index(logOut[idStart:], " err=")
	if idEnd < 0 {
		t.Fatalf("F2: could not find end of id attribute (no ' err=' after id=)\nlog:\n%s", logOut)
	}
	idValue := logOut[idStart : idStart+idEnd]
	if got := len([]rune(idValue)); got > 256 {
		t.Errorf("F2: id attribute length = %d runes, want <= 256\nid value (first 300 runes): %.300q", got, idValue)
	}
}

// --- #119: r.URL.Path must reach log attributes sanitised at the four
// request-path log sites (requireTenant, csrfProtect, and CSRFToken's two
// fail-closed branches). The oracle is the JSON handler: TextHandler escapes
// control characters and so hides the forgery, while a JSON-decoded "path"
// value carrying a real control rune proves the raw path reached the log.

// evilPath119 builds a request path carrying a newline (%0A), an ANSI red
// escape (%1B[31m) and a segment far over the 256-rune cap — the three
// payload classes #119 names — percent-encoded so the mux URL-decodes them
// into r.URL.Path. suffix is the route shape the evil segment must fit
// (e.g. a single {id} segment), so the returned URL string still matches
// the mounted route.
func evilPath119(prefix string) string {
	longSeg := strings.Repeat("A", 1000)
	return prefix + "evil%0Alog%1B[31m" + longSeg
}

// captureJSONLog runs fn with the default slog logger swapped for a
// JSONHandler writing to a buffer and returns the captured output.
func captureJSONLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	defer slog.SetDefault(prev)
	fn()
	return buf.String()
}

// assertSanitisedPathAttr asserts the captured output is exactly one JSON
// record whose "path" attribute carries no control character and at most 256
// runes (maxLogIDLen — unexported, so the cap is restated here).
func assertSanitisedPathAttr(t *testing.T, logOut string) {
	t.Helper()
	trimmed := strings.TrimRight(logOut, "\n")
	if trimmed == "" {
		t.Fatalf("no log output captured")
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) != 1 {
		t.Fatalf("expected exactly ONE JSON log record, got %d — a newline in the path forged extra records\nlog:\n%s", len(lines), logOut)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("log line does not decode as one JSON record: %v\nline: %s", err, lines[0])
	}
	pathVal, ok := rec["path"].(string)
	if !ok {
		t.Fatalf("no string \"path\" attribute in log record: %v", rec)
	}
	for _, r := range pathVal {
		if (r < 0x20 && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			t.Errorf("path attribute carries control rune %#U — raw r.URL.Path reached the log\npath: %q", r, pathVal)
			break
		}
	}
	if got := len([]rune(pathVal)); got > 256 {
		t.Errorf("path attribute length = %d runes, want <= 256 (maxLogIDLen)", got)
	}
}

// Mutation: passing r.URL.Path unwrapped at the requireTenant log call makes this fail.
func TestRequireTenant_LogSanitisation_Path(t *testing.T) {
	p := newTenantTestPanel(denyAllAuthorizer{})
	resource.Register(p, writerResource(
		func(_ context.Context, _ tenant.Tenant, _ string) (map[string]string, error) {
			return map[string]string{}, nil
		},
		func(_ context.Context, _ tenant.Tenant, _ string, _ map[string]string) error {
			return nil
		},
	))
	cookieVal, _ := loginAndGetCookie(t, p)

	logOut := captureJSONLog(t, func() {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
			"/admin/items/"+evilPath119("")+"/edit", nil)
		req.AddCookie(&http.Cookie{Name: "panel_admin", Value: cookieVal})
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 from the denying tenant authorizer, got %d", w.Code)
		}
	})
	assertSanitisedPathAttr(t, logOut)
}

// Mutation: passing r.URL.Path unwrapped at the csrfProtect log call makes this fail.
func TestCSRFProtect_LogSanitisation_Path(t *testing.T) {
	p := newWriterPanel()
	p.MountAction(resource.ActionSpec{
		Path:    "act/{id}",
		Handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
	})
	cookieVal, _ := loginAndGetCookie(t, p)

	logOut := captureJSONLog(t, func() {
		// POST with no valid CSRF token — csrfProtect logs and 403s before the handler.
		w := httptest.NewRecorder()
		p.Handler().ServeHTTP(w, actionPostRequest("/admin/"+evilPath119("act/"), cookieVal, url.Values{}))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 from CSRF verification, got %d", w.Code)
		}
	})
	assertSanitisedPathAttr(t, logOut)
}

// Mutation: passing r.URL.Path unwrapped at the CSRFToken no-CSRFKey log call makes this fail.
func TestCSRFToken_NoKey_LogSanitisation_Path(t *testing.T) {
	a := auth.NewHMACAuth(auth.HMACConfig{
		Username: "admin", Password: "secret",
		HMACKey: []byte("test-hmac-key-32-bytes-long-here"), BasePath: "/admin",
	})
	p := resource.New(resource.Config{Title: "t", BasePath: "/admin", Auth: a})

	logOut := captureJSONLog(t, func() {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, evilPath119("/admin/"), nil)
		req.AddCookie(&http.Cookie{Name: "panel_admin", Value: "v"})
		if tok := p.CSRFToken(req); tok != "" {
			t.Fatalf("keyless panel issued token %q", tok)
		}
	})
	assertSanitisedPathAttr(t, logOut)
}

// Mutation: passing r.URL.Path unwrapped at the CSRFToken no-SessionCookieName log call makes this fail.
func TestCSRFToken_NoSessionCookieName_LogSanitisation_Path(t *testing.T) {
	p := resource.New(resource.Config{Title: "t", BasePath: "/admin", Auth: noSessionNameAuth{}, CSRFKey: testCSRFKey})

	logOut := captureJSONLog(t, func() {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, evilPath119("/admin/"), nil)
		if tok := p.CSRFToken(req); tok != "" {
			t.Fatalf("panel without SessionCookieName issued token %q", tok)
		}
	})
	assertSanitisedPathAttr(t, logOut)
}
