// Package shell provides the admin page chrome for go-panel: layout, sidebar
// navigation, static asset serving (htmx, pm7 CSS/JS), and security headers.
//
// The shell is templ-based: Layout renders the full HTML document wrapping a
// content component. For htmx fragment swaps, callers render the content
// component directly without the Layout wrapper.
//
// Static assets (htmx.min.js, pm7.css, pm7.js, admin.js) are embedded via
// embed.FS and served via StaticHandler at /admin/static/.
// No CDN dependency — safe for RU-audience deployments behind ТСПУ.
//
// Usage:
//
//	mux.Handle("/admin/static/", shell.StaticHandler())
//	// In a page handler:
//	if !render.IsHTMX(r) {
//	    return shell.Layout(title, nav, content).Render(r.Context(), w)
//	}
//	return content.Render(r.Context(), w)
package shell

import "net/http"

// StaticHandler returns an http.Handler that serves embedded static assets
// at /admin/static/<name>. A URL built by AssetURL (?v= equal to the file's
// content hash) is served "public, max-age=31536000, immutable"; the bare path
// and a stale ?v= get "public, max-age=86400".
// Mount at /admin/static/ in the admin mux.
func StaticHandler() http.Handler { return staticHandler() }

// ContentSecurityPolicy is the admin CSP served on every panel response.
// It is exported so tests and consumers can pin or assert the exact value.
//
// script-src keeps htmx 2.x 'unsafe-eval' (used by hx-on::* handlers) until
// the remaining flows are verified under a strict policy; frame-ancestors,
// base-uri, form-action and object-src close the directives default-src does
// not cover.
const ContentSecurityPolicy = "default-src 'self'; " +
	"img-src 'self' data:; " +
	"script-src 'self' 'unsafe-eval'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; " +
	"frame-ancestors 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"object-src 'none'"

// SecurityHeaders sets the standard admin CSP + cache-control headers.
// resource.Panel.Handler applies it to every response, so handlers no longer
// need to call it; it stays exported and idempotent (every header is Set, never
// Added) for handlers mounted outside a Panel.
func SecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", ContentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Cache-Control", "no-store")
}
