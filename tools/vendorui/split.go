package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// SplitLayers sorts the declarations of css into three sheets, each keeping its
// selector and its enclosing at-rules (@media ...); a block left without a
// declaration is dropped from that sheet:
//   - important: every declaration flagged `!important`;
//   - base: the rest of the rulesets that name no class (the page defaults, the
//     `:root`/`.dark` variable blocks): they compete with the panel's own bare
//     rules (`*`, `body`, `a`) on specificity and then on source order;
//   - normal: the rest (class rules). An @keyframes block goes here untouched.
//
// Why a layer needs this: cascade layers reverse for `!important`. A normal
// declaration in a later layer beats an earlier one, an important declaration
// in an EARLIER layer beats a later one. A compat sheet that sits below the
// panel's own rules (so the panel wins every normal tie) would therefore win
// every important one too. Putting its important declarations in a layer after
// the panel's restores the intended order: the panel wins both.
func SplitLayers(in []byte) (base, normal, important []byte, err error) {
	type frame struct {
		head      string
		raw       int // offset where the at-rule began, for @keyframes
		keyframes bool
		b, n, i   bytes.Buffer
	}
	var (
		stack    = []*frame{{}}
		last     int // offset after the previous grammar
		sel      string
		rsDepth  int
		declN    []string
		declI    []string
		inKeyfrm int
	)
	top := func() *frame { return stack[len(stack)-1] }
	p := css.NewParser(parse.NewInputBytes(in), false)
	for {
		gt, _, _ := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if e := p.Err(); !errors.Is(e, io.EOF) {
				return nil, nil, nil, fmt.Errorf("split: css parse error at %d: %w", off, e)
			}
			if len(stack) != 1 {
				return nil, nil, nil, errors.New("split: unbalanced at-rule")
			}
			return stack[0].b.Bytes(), stack[0].n.Bytes(), stack[0].i.Bytes(), nil
		case css.BeginAtRuleGrammar:
			head := strings.TrimSpace(string(in[last : off-1]))
			kf := strings.Contains(strings.ToLower(head), "keyframes")
			if kf {
				inKeyfrm++
			}
			stack = append(stack, &frame{head: head, raw: last, keyframes: kf})
		case css.EndAtRuleGrammar:
			f := top()
			stack = stack[:len(stack)-1]
			par := top()
			if f.keyframes {
				inKeyfrm--
				par.n.Write(bytes.TrimSpace(in[f.raw:off]))
				break
			}
			if f.b.Len() > 0 {
				fmt.Fprintf(&par.b, "%s{%s}", f.head, f.b.Bytes())
			}
			if f.n.Len() > 0 {
				fmt.Fprintf(&par.n, "%s{%s}", f.head, f.n.Bytes())
			}
			if f.i.Len() > 0 {
				fmt.Fprintf(&par.i, "%s{%s}", f.head, f.i.Bytes())
			}
		case css.BeginRulesetGrammar:
			if inKeyfrm == 0 && rsDepth == 0 {
				sel = strings.TrimSpace(string(in[last : off-1]))
				declN, declI = nil, nil
			}
			rsDepth++
		case css.DeclarationGrammar, css.CustomPropertyGrammar:
			if inKeyfrm == 0 {
				d := strings.TrimSpace(string(in[last:off]))
				if strings.Count(d, "}") > strings.Count(d, "{") {
					d = strings.TrimSpace(strings.TrimSuffix(d, "}")) // the parser's offset can run on to the ruleset's closing brace
				}
				d = strings.TrimSuffix(d, ";")
				if strings.Contains(strings.ToLower(d), "!important") {
					declI = append(declI, d)
				} else {
					declN = append(declN, d)
				}
			}
		case css.EndRulesetGrammar:
			rsDepth--
			if inKeyfrm == 0 && rsDepth == 0 {
				f := top()
				if len(declN) > 0 {
					dst := &f.n
					if bareSelector(sel) {
						dst = &f.b
					}
					fmt.Fprintf(dst, "%s{%s}", sel, strings.Join(declN, ";"))
				}
				if len(declI) > 0 {
					fmt.Fprintf(&f.i, "%s{%s}", sel, strings.Join(declI, ";"))
				}
			}
		}
		last = off
	}
}

// bareSelector reports a selector list that names no class (the root element
// and theme switches do not count).
func bareSelector(sel string) bool {
	for _, m := range splitTop(sel) {
		flat := blank(strings.TrimSpace(m))
		if !isVarBlockSelector(flat) && classToken.MatchString(flat) {
			return false
		}
	}
	return true
}
