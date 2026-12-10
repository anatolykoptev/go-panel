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

// isBare reports whether the complex selector m names no class, id or
// attribute outside a :where()/:is()/:not() argument that merely narrows it.
// Narrowing by a class inside `:where(.x)` still counts as named.
func isBare(m string) bool {
	for i := 0; i < len(m); i++ {
		switch m[i] {
		case '\\':
			return false
		case '.', '#':
			return false
		case '[':
			return false
		}
	}
	return true
}
