// totp_style_internal_test.go — the 2FA pages are components pages: their
// buttons and inputs come from components.Button / components.Input and
// nothing on them carries a static inline style. Both are visible only in
// the markup, so they are pinned here, rendering every templ in
// resource/totp.templ directly; the HTTP tests in totp_test.go cannot tell
// a components.Button from a hand-written <button> that happens to look
// the same. (The settings twins of these tests are in
// settings_style_internal_test.go.)
package resource

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// totpPart is one rendered piece of a 2FA page, named for failure messages.
type totpPart struct {
	name string
	comp templ.Component
}

// totpParts is every templ in totp.templ: the enroll page with an error (so
// the error banner renders), the already-enabled page, the recovery-codes
// list on its own, confirm success, the re-auth form with an error, the
// disabled page, and regenerate success.
func totpParts() []totpPart {
	return []totpPart{
		{"enroll with error", totpEnrollContent(totpEnrollPageData{
			Secret:     "JBSWY3DPEHPK3PXP",
			OTPAuthURI: "otpauth://totp/test?secret=x",
			QRImageURL: "/admin/security/totp/qr.png/",
			QRPixels:   "256",
			ConfirmURL: "/admin/security/totp/confirm/",
			CSRFToken:  "csrf-token",
			ErrorMsg:   "That code did not match.",
		})},
		{"already enabled", totpAlreadyEnabledContent("/admin", "/admin/security/totp/disable/")},
		{"recovery codes", totpRecoveryCodesList([]string{"aaaa-bbbb", "cccc-dddd"})},
		{"confirm success", totpConfirmSuccessContent("/admin", []string{"aaaa-bbbb"})},
		{"reauth form with error", totpReauthFormContent("/admin/security/totp/disable/", "csrf-token", "Incorrect password.", "Disable Two-Factor Authentication", "Disable 2FA")},
		{"disabled", totpDisabledContent("/admin")},
		{"regenerate success", totpRegenerateSuccessContent("/admin", []string{"eeee-ffff"})},
	}
}

// renderTOTPParts renders every part in totpParts for the whole tree at once.
func renderTOTPParts(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	for _, p := range totpParts() {
		if err := p.comp.Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", p.name, err)
		}
	}
	return buf.String()
}

// renderTOTPPart renders the named part on its own.
func renderTOTPPart(t *testing.T, name string) string {
	t.Helper()
	for _, p := range totpParts() {
		if p.name != name {
			continue
		}
		var buf bytes.Buffer
		if err := p.comp.Render(context.Background(), &buf); err != nil {
			t.Fatalf("render %s: %v", p.name, err)
		}
		return buf.String()
	}
	t.Fatalf("no TOTP part named %q", name)
	return ""
}

// Falsification: put any static `style="..."` back on an element in resource/totp.templ -> RED.
func TestTOTP_NoStaticInlineStyle(t *testing.T) {
	body := renderTOTPParts(t)
	if i := strings.Index(body, `style="`); i >= 0 {
		end := min(i+120, len(body))
		t.Errorf("the 2FA pages carry a static inline style at %d: %s", i, body[i:end])
	}
	for _, legacy := range []string{"pm7-button", "pm7-input"} {
		if strings.Contains(body, legacy) {
			t.Errorf("the 2FA pages still emit the legacy class %q; buttons and inputs are components", legacy)
		}
	}
}

// Falsification: revert the enroll or reauth submit button in resource/totp.templ to class="pm7-button pm7-button--primary" -> RED.
func TestTOTP_ButtonsAreComponents(t *testing.T) {
	for _, name := range []string{"enroll with error", "reauth form with error"} {
		body := renderTOTPPart(t, name)
		if !strings.Contains(body, `data-variant="primary"`) {
			t.Errorf("the %s render lacks data-variant=\"primary\"; its submit button is not components.Button:\n%s", name, body)
		}
	}
}
