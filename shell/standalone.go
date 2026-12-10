package shell

import (
	"bytes"
	"context"
	"html"
	"io"
	"strings"

	"github.com/a-h/templ"
)

// SPIKE (ADR-008): a document that carries only the design tokens (the
// :root / :root.dark / :root[data-skin] rules of layoutStyles and the skin
// head), none of the chrome component CSS. It lets a candidate component
// library be rendered against our tokens without go-panel's own .btn / .badge
// / .sidebar rules winning the cascade over the candidate's.

// StandaloneDocument wraps body in an html document for the current chrome
// state (theme class, skin), with tokens only plus the caller's head.
func StandaloneDocument(title string, head, body templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		cs := ChromeFromContext(ctx)
		var sb strings.Builder
		sb.WriteString("<!DOCTYPE html><html lang=\"en\" class=\"" + html.EscapeString(cs.ThemeClass()) + "\"")
		if sk := cs.SkinAttr(); sk != "" {
			sb.WriteString(" data-skin=\"" + html.EscapeString(sk) + "\"")
		}
		sb.WriteString("><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>" +
			html.EscapeString(title) + "</title>")
		if _, err := io.WriteString(w, sb.String()); err != nil {
			return err
		}
		var raw bytes.Buffer
		if err := layoutStyles().Render(ctx, &raw); err != nil {
			return err
		}
		if err := cs.skinHead(cs.StaticBase).Render(ctx, &raw); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "<style>"+tokenRules(raw.String())+"</style>"); err != nil {
			return err
		}
		if head != nil {
			if err := head.Render(ctx, w); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "</head><body>"); err != nil {
			return err
		}
		if err := body.Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, "</body></html>")
		return err
	})
}

// tokenRules keeps the top-level rules of the <style> blocks in s whose every
// selector starts at :root, and drops everything else (at-rules, component
// selectors). Brace-depth scan; comments are stripped first.
func tokenRules(s string) string {
	var css strings.Builder
	for {
		i := strings.Index(s, "<style>")
		if i < 0 {
			break
		}
		s = s[i+len("<style>"):]
		j := strings.Index(s, "</style>")
		if j < 0 {
			break
		}
		css.WriteString(s[:j])
		css.WriteByte('\n')
		s = s[j:]
	}
	src := stripComments(css.String())
	var out strings.Builder
	for {
		open := strings.IndexByte(src, '{')
		if open < 0 {
			break
		}
		sel := strings.TrimSpace(src[:open])
		depth, end := 1, open+1
		for end < len(src) && depth > 0 {
			switch src[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
			end++
		}
		if rootOnly(sel) {
			out.WriteString(sel + src[open:end] + "\n")
		}
		src = src[end:]
	}
	return out.String()
}

func rootOnly(sel string) bool {
	if sel == "" || strings.HasPrefix(sel, "@") {
		return false
	}
	for _, part := range strings.Split(sel, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, ":root") || strings.ContainsAny(part, " >+~") {
			return false
		}
	}
	return true
}

func stripComments(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return b.String()
		}
		s = s[i+2+j+2:]
	}
}
