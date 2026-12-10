package resource_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/resource"
)

const profileHintEN = "Only an owner can change these details."

func profilePageBody(t *testing.T, role string, cfg resource.SettingsConfig) string {
	t.Helper()
	store := newTestAccountStore()
	seedAccount(t, store, "u1", "who@example.com", "s3cret", role)
	p, a := newBcryptPanelWithStore(store)
	p.MountSettings(cfg)
	cookie := bcryptLogin(t, a, "who@example.com", "s3cret")
	req := httptest.NewRequest(http.MethodGet, "/admin/settings/profile/", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("profile page = %d", w.Code)
	}
	return w.Body.String()
}

// Red-on-revert: show the hint unconditionally again (profileSubtitle returns
// s.ProfileHint) and the owner case goes RED; ignore HideProfileHint and the
// third case does.
func TestProfilePage_HintIsRoleAwareAndSwitchable(t *testing.T) {
	cases := []struct {
		name     string
		role     string
		cfg      resource.SettingsConfig
		wantHint bool
	}{
		{"non-owner sees it", "manager", resource.SettingsConfig{}, true},
		{"owner does not", auth.RoleOwner, resource.SettingsConfig{}, false},
		{"opt-out hides it from a non-owner", "manager", resource.SettingsConfig{HideProfileHint: true}, false},
	}
	for _, c := range cases {
		got := strings.Contains(profilePageBody(t, c.role, c.cfg), profileHintEN)
		if got != c.wantHint {
			t.Errorf("%s: hint shown = %v, want %v", c.name, got, c.wantHint)
		}
	}
}

// Red-on-revert: put the Logout row back in profileBody and the page carries
// two sign-out forms.
func TestProfilePage_NoSecondLogout(t *testing.T) {
	body := profilePageBody(t, auth.RoleOwner, resource.SettingsConfig{})
	if n := strings.Count(body, `action="/admin/logout"`); n != 1 {
		t.Errorf("sign-out forms on the profile page = %d, want exactly the sidebar's one", n)
	}
}
