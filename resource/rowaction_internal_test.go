package resource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anatolykoptev/go-panel/auth"
)

// issueActionToken is the only place the row-action CSRF token is minted. A
// resource without RowActions must not get one (the template alone hides the
// forms, so a rendering test cannot see an unconditional issue). Falsification:
// delete the early return in issueActionToken -> the "none declared" case goes RED.
func TestIssueActionToken_OnlyWhenRowActionsDeclared(t *testing.T) {
	a := auth.NewHMACAuth(auth.HMACConfig{Username: "a", Password: "b",
		HMACKey: []byte("test-hmac-key-32-bytes-long-here"), BasePath: "/admin"})
	p := New(Config{Title: "t", BasePath: "/admin", Auth: a, CSRFKey: []byte("test-csrf-key-32-bytes-long-here")})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/admin/x", nil)
	req.AddCookie(&http.Cookie{Name: a.SessionCookieName(), Value: "sess"})

	none := listPageData{}
	p.issueActionToken(Resource{Name: "none"}, req, &none)
	if none.ActionToken != "" {
		t.Errorf("no RowActions declared, but a token was issued: %q", none.ActionToken)
	}
	with := listPageData{}
	p.issueActionToken(Resource{Name: "with", RowActions: []RowAction{{Key: "k"}}}, req, &with)
	if with.ActionToken == "" {
		t.Error("RowActions declared, but no token was issued")
	}
}
