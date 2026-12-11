// settings_style_internal_test.go — the security page is a components page: its
// buttons come from components.Button and nothing on it carries a static inline
// style. Both are visible only in the markup, so they are pinned here; the HTTP
// tests in settings_test.go cannot tell a components.Button from a hand-written
// <button> that happens to look the same.
package resource

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// renderSecurityParts renders the parts a security page render is made of, for
// the whole tree at once: both forms, the flash with an error AND a success
// (either branch alone would leave the other wrapper unchecked), the
// sign-in-again page, and the link button and link pair the two-factor rows
// use.
func renderSecurityParts(t *testing.T) string {
	t.Helper()
	parts := []struct {
		name string
		comp templ.Component
	}{
		{"password form", passwordForm(passwordFormData{Action: "/admin/settings/security/password/", Token: "csrf-token"})},
		{"sessions form", sessionsForm(passwordFormData{Action: "/admin/settings/security/sessions/", Token: "csrf-token"})},
		{"flash", flashView(settingsFlash{Err: "Текущий пароль неверный", OK: "Пароль изменён"})},
		{"sign in again", signInAgain("Пароль изменён. Войдите снова.", "/admin/login", "Войти")},
		{"link button", linkButton("/admin/security/totp/enroll/", "Включить")},
		{"link pair", linkPair("/admin/security/totp/regenerate/", "Новые коды", "/admin/security/totp/disable/", "Выключить")},
	}
	var buf bytes.Buffer
	for _, p := range parts {
		if err := p.comp.Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", p.name, err)
		}
	}
	return buf.String()
}

// Falsification: put `style="margin-bottom:1rem"` back on either flash wrapper
// in resource/settings.templ flashView -> RED.
func TestSettings_NoStaticInlineStyle(t *testing.T) {
	body := renderSecurityParts(t)
	if i := strings.Index(body, `style="`); i >= 0 {
		end := min(i+120, len(body))
		t.Errorf("the security page carries a static inline style at %d: %s", i, body[i:end])
	}
	// The margin the inline style used to carry still has to be there: one
	// .gp-set-flash wrapper per message - error and success on the flash view,
	// one on the sign-in-again page.
	if n := strings.Count(body, `class="gp-set-flash"`); n != 3 {
		t.Errorf("%d flash wrappers carry class=\"gp-set-flash\", want 3 (error, success, sign in again)", n)
	}
}

// Falsification: revert any button in resource/settings.templ to
// `class="btn btn-primary"` / `class="btn btn-secondary"` -> RED (the legacy
// class is back and components.Button's data-variant is gone).
func TestSettings_ButtonsAreComponents(t *testing.T) {
	body := renderSecurityParts(t)
	for _, legacy := range []string{"btn-primary", "btn-secondary"} {
		if strings.Contains(body, legacy) {
			t.Errorf("the security page still emits the legacy class %q; buttons are components.Button", legacy)
		}
	}
	for _, want := range []string{`data-variant="primary"`, `data-variant="secondary"`, `type="submit"`} {
		if !strings.Contains(body, want) {
			t.Errorf("components.Button output lacks %q in:\n%s", want, body)
		}
	}
	// Five secondary controls: the two links in the link pair, the single-link
	// button, the sign-in-again link (sign-out-elsewhere is a submit button).
	if n := strings.Count(body, `data-variant="secondary"`); n != 5 {
		t.Errorf("%d secondary buttons, want 5 (sessions submit, link button, sign in again, two in the pair)", n)
	}
}
