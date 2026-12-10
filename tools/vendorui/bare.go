package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// BareElementRules lists the selectors of every ruleset in in that sets a real
// property on elements without naming a class, id or attribute: `h1`, `ul`,
// `*`, `a:hover`, `html,:host`. Such a rule restyles the consumer's own markup,
// not the library's components (Tailwind's preflight is made of them).
//
// Rulesets that only declare custom properties (`*{--tw-x:0}`, `:root{--c:1}`)
// are not reported: they cannot change how anything renders by themselves.
func BareElementRules(in []byte) ([]string, error) {
	var (
		bad   []string
		sel   string
		depth int
		real  bool
		last  int
		kf    []bool // enclosing at-rules: is each a @keyframes
		inKf  int
	)
	p := css.NewParser(parse.NewInputBytes(in), false)
	for {
		gt, _, data := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if err := p.Err(); !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("css parse error at %d: %w", off, err)
			}
			return bad, nil
		case css.BeginAtRuleGrammar:
			k := strings.Contains(strings.ToLower(string(data)), "keyframes")
			kf = append(kf, k)
			if k {
				inKf++
			}
		case css.EndAtRuleGrammar:
			if kf[len(kf)-1] {
				inKf--
			}
			kf = kf[:len(kf)-1]
		case css.BeginRulesetGrammar:
			if depth == 0 && inKf == 0 {
				sel, real = string(in[last:off-1]), false
			}
			depth++
		case css.DeclarationGrammar:
			if depth > 0 {
				real = true
			}
		case css.EndRulesetGrammar:
			depth--
			if depth == 0 && inKf == 0 && real {
				for _, m := range splitTop(sel) {
					if isBare(m) {
						bad = append(bad, strings.TrimSpace(sel))
						break
					}
				}
			}
		}
		last = off
	}
}

// isBare reports whether the complex selector m is not scoped to a library
// component. A class, an id or a `data-*` attribute (Basecoat's own opt-ins:
// [data-popover], [data-tooltip]) scopes it, also through :is()/:where()/:has()
// when every alternative is scoped. Other attributes do not: `[type=button]`,
// `[hidden]`, `[title]`, `[multiple]`, `[aria-orientation]`, `[role]` select
// consumer markup, so `abbr:where([title])` or `hr:where([aria-orientation=vertical])`
// still restyle it. A :not() argument never scopes: `:not(.card)` matches
// everything else.
func isBare(m string) bool { return !scoped(m) }

func scoped(m string) bool {
	found := false
	for i := 0; i < len(m); {
		switch c := m[i]; {
		case c == '\\':
			i += 2
		case c == '.' || c == '#':
			found = true
			i++
		case c == '[':
			j := skipBracket(m, i)
			if strings.HasPrefix(m[i:j], "[data-") {
				found = true
			}
			i = j
		case c == '"' || c == '\'':
			i = skipString(m, i)
		case c == ':':
			j := i + 1
			for j < len(m) && (m[j] == '-' || m[j] == '_' || isAlnum(m[j]) || m[j] == ':') {
				j++
			}
			name := strings.ToLower(strings.TrimLeft(m[i:j], ":"))
			if j < len(m) && m[j] == '(' {
				end := matchParen(m, j)
				switch name {
				case "is", "where", "matches", "-webkit-any", "-moz-any", "has":
					all := true
					for _, alt := range splitTop(m[j+1 : end]) {
						if !scoped(alt) {
							all = false
						}
					}
					found = found || all
				}
				i = end + 1
				continue
			}
			i = j
		default:
			i++
		}
	}
	return found
}
