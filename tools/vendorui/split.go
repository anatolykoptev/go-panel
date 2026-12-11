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

// SplitVars sorts the declarations of css into two sheets, each keeping its
// selector and its enclosing at-rules (@media ...); a block left without a
// declaration is dropped from that sheet:
//   - vars: every custom-property declaration (`--pm7-primary: ...`);
//   - rest: everything else. An @keyframes block goes here untouched.
//
// Why: a layered sheet loses to an unlayered one whatever the specificity, so a
// compat sheet's variable blocks, left unlayered, would beat the panel's tokens
// (which are layered), while its rules must keep competing with the panel's own
// unlayered rules on specificity and source order, exactly as before. Variables go
// in a low layer, rules stay where they were.
func SplitVars(in []byte) (vars, rest []byte, err error) {
	type frame struct {
		head      string
		raw       int // offset where the at-rule began, for @keyframes
		keyframes bool
		v, n      bytes.Buffer
	}
	var (
		stack    = []*frame{{}}
		last     int // offset after the previous grammar
		sel      string
		rsDepth  int
		declN    []string
		declV    []string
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
				return nil, nil, fmt.Errorf("split: css parse error at %d: %w", off, e)
			}
			if len(stack) != 1 {
				return nil, nil, errors.New("split: unbalanced at-rule")
			}
			return stack[0].v.Bytes(), stack[0].n.Bytes(), nil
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
			if f.v.Len() > 0 {
				fmt.Fprintf(&par.v, "%s{%s}", f.head, f.v.Bytes())
			}
			if f.n.Len() > 0 {
				fmt.Fprintf(&par.n, "%s{%s}", f.head, f.n.Bytes())
			}
		case css.BeginRulesetGrammar:
			if inKeyfrm == 0 && rsDepth == 0 {
				sel = strings.TrimSpace(string(in[last : off-1]))
				declN, declV = nil, nil
			}
			rsDepth++
		case css.DeclarationGrammar, css.CustomPropertyGrammar:
			if inKeyfrm == 0 {
				d := strings.TrimSpace(string(in[last:off]))
				if strings.Count(d, "}") > strings.Count(d, "{") {
					d = strings.TrimSpace(strings.TrimSuffix(d, "}")) // the parser's offset can run on to the ruleset's closing brace
				}
				d = strings.TrimSuffix(d, ";")
				if gt == css.CustomPropertyGrammar {
					declV = append(declV, d)
				} else {
					declN = append(declN, d)
				}
			}
		case css.EndRulesetGrammar:
			rsDepth--
			if inKeyfrm == 0 && rsDepth == 0 {
				f := top()
				if len(declN) > 0 {
					fmt.Fprintf(&f.n, "%s{%s}", sel, strings.Join(declN, ";"))
				}
				if len(declV) > 0 {
					fmt.Fprintf(&f.v, "%s{%s}", sel, strings.Join(declV, ";"))
				}
			}
		}
		last = off
	}
}
