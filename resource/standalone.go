package resource

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/i18n"
	"github.com/anatolykoptev/go-panel/shell"
)

// RenderStandalone is the SPIKE (ADR-008) counterpart of RenderPage: same
// per-request chrome state, security headers and strings, but the document is
// tokens-only (shell.StandaloneDocument) with head supplied by the caller.
func (p *Panel) RenderStandalone(w http.ResponseWriter, r *http.Request, title string, head, body templ.Component) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	shell.SecurityHeaders(w)
	ctx := i18n.WithMerged(shell.ContextWithChrome(r.Context(), p.pageChrome(r)), p.strings)
	return shell.StandaloneDocument(title, head, body).Render(ctx, w)
}
