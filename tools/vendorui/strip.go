package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// Strip returns css with every selector that names the class `.<class>`
// removed. It works on byte ranges of the original, so everything it does not
// touch stays byte-identical (the input is minified; this tool never
// re-serialises it).
//
// Rules, per selector in a selector list:
//   - a member that names the class outside a :is()/:where() list is dropped;
//   - inside :is()/:where() the matching alternatives are pruned, the list
//     stays if an alternative survives (`:is(.sidebar,.card)` -> `:is(.card)`),
//     and the member is dropped if none does;
//   - a ruleset left with no selector is dropped, and so is an at-rule block
//     (@media, @layer, @supports, @container) left with no content.
//
// `.sidebar-x` and `--sidebar` (custom properties) are different tokens and
// are kept. A `:not(.sidebar)` argument counts as naming the class and drops
// its member: conservative, and absent from Basecoat 1.4.5.
func Strip(in []byte, class string) ([]byte, error) {
	if class == "" || strings.ContainsAny(class, " .,:#[]()") {
		return nil, fmt.Errorf("strip: bad class name %q", class)
	}
	re := regexp.MustCompile(`\.` + regexp.QuoteMeta(class) + `(?:[^-\w\\]|$)`)
	return rewrite(in, func(sel string) (string, bool, bool) {
		pruned, keep := pruneList(sel, re)
		return pruned, keep, false
	})
}

// DropBare returns css without the bare element rules BareElementRules lists:
// in a selector list the bare members are removed (`.a,ul` -> `.a`), a ruleset
// left with no selector is dropped, and so is an at-rule block left empty.
// A ruleset that only declares custom properties is kept as is.
func DropBare(in []byte) ([]byte, error) {
	return rewrite(in, func(sel string) (string, bool, bool) {
		var kept []string
		for _, m := range splitTop(sel) {
			if !isBare(m) {
				kept = append(kept, m)
			}
		}
		return strings.Join(kept, ","), len(kept) > 0, true
	})
}

// rewrite walks css and lets decide rewrite each top-level ruleset's selector
// list: it returns the new list and whether any member survives. When needsDecl
// is true the rewrite only applies to a ruleset that declares at least one real
// (non custom-property) property; one that does not is left untouched.
func rewrite(in []byte, decide func(sel string) (pruned string, keep, needsDecl bool)) ([]byte, error) {
	type frame struct {
		start   int // offset where the at-rule began
		kept    int // children kept
		dropped int // children dropped or pruned away
		skip    bool
	}
	var (
		edits    []editRange
		stack    []frame
		last     int // offset after the previous grammar
		rsStart  = -1
		rsDrop   bool
		rsDepth  int
		rsMark   int  // len(edits) before this ruleset's own edits
		rsNeeds  bool // the decision only applies if a real declaration shows up
		rsReal   bool
		inKeyfrm int
	)
	p := css.NewParser(parse.NewInputBytes(in), false)
	note := func(kept bool) {
		if len(stack) == 0 {
			return
		}
		if kept {
			stack[len(stack)-1].kept++
		} else {
			stack[len(stack)-1].dropped++
		}
	}
	for {
		gt, _, data := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if err := p.Err(); !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("strip: css parse error at %d: %w", off, err)
			}
			return apply(in, edits), nil
		case css.BeginAtRuleGrammar:
			kf := strings.Contains(strings.ToLower(string(data)), "keyframes")
			if kf {
				inKeyfrm++
			}
			stack = append(stack, frame{start: last, skip: kf})
		case css.EndAtRuleGrammar:
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.skip {
				inKeyfrm--
			}
			if f.kept == 0 && f.dropped > 0 {
				// the block is empty now: replace its child edits by one deletion
				j := sort.Search(len(edits), func(i int) bool { return edits[i].start >= f.start })
				edits = append(edits[:j], editRange{f.start, off, ""})
				note(false)
			} else {
				note(true)
			}
		case css.BeginRulesetGrammar:
			if rsDepth == 0 && inKeyfrm == 0 {
				rsStart = last
				rsMark = len(edits)
				rsReal = false
				// selector bytes are everything before the "{" that ends this grammar
				sel := in[last : off-1]
				pruned, keep, needs := decide(string(sel))
				rsNeeds = needs
				switch {
				case !keep:
					rsDrop = true
				case pruned != string(sel):
					edits = append(edits, editRange{last, off - 1, pruned})
					rsDrop = false
				default:
					rsDrop = false
				}
			}
			rsDepth++
		case css.DeclarationGrammar:
			rsReal = true
		case css.EndRulesetGrammar:
			rsDepth--
			if rsDepth == 0 && inKeyfrm == 0 {
				if rsNeeds && !rsReal {
					edits = edits[:rsMark] // only custom properties: not ours to touch
					rsDrop = false
				}
				if rsDrop {
					edits = append(edits, editRange{rsStart, off, ""})
					note(false)
				} else {
					note(true)
				}
				rsDrop = false
			}
		case css.AtRuleGrammar, css.CustomPropertyGrammar, css.QualifiedRuleGrammar, css.CommentGrammar, css.TokenGrammar:
			if rsDepth == 0 {
				note(true)
			}
		}
		last = off
	}
}

type editRange struct {
	start, end int
	repl       string
}

func apply(in []byte, edits []editRange) []byte {
	var out bytes.Buffer
	pos := 0
	for _, e := range edits {
		if e.start < pos {
			continue
		}
		out.Write(in[pos:e.start])
		out.WriteString(e.repl)
		pos = e.end
	}
	out.Write(in[pos:])
	return out.Bytes()
}

// pruneList removes the members of a selector list that name the class.
// keep is false when no member survives.
func pruneList(list string, re *regexp.Regexp) (string, bool) {
	members := splitTop(list)
	var kept []string
	for _, m := range members {
		pm, ok := pruneMember(m, re)
		if ok {
			kept = append(kept, pm)
		}
	}
	if len(kept) == 0 {
		return "", false
	}
	return strings.Join(kept, ","), true
}

// pruneMember rewrites the :is()/:where() groups of one complex selector and
// reports false if the selector still names the class afterwards.
func pruneMember(m string, re *regexp.Regexp) (string, bool) {
	var b strings.Builder
	i := 0
	for i < len(m) {
		c := m[i]
		switch {
		case c == '\\':
			b.WriteString(m[i:min(i+2, len(m))])
			i += 2
		case c == '"' || c == '\'':
			j := skipString(m, i)
			b.WriteString(m[i:j])
			i = j
		case c == '[':
			j := skipBracket(m, i)
			b.WriteString(m[i:j])
			i = j
		case c == ':':
			// pseudo: maybe :is( / :where(
			j := i + 1
			for j < len(m) && (m[j] == '-' || m[j] == '_' || isAlnum(m[j]) || m[j] == ':') {
				j++
			}
			name := strings.ToLower(strings.TrimLeft(m[i:j], ":"))
			if j < len(m) && m[j] == '(' && (name == "is" || name == "where" || name == "matches" || name == "-webkit-any" || name == "-moz-any") {
				end := matchParen(m, j)
				inner := m[j+1 : end]
				pruned, keep := pruneList(inner, re)
				if !keep {
					return "", false
				}
				b.WriteString(m[i : j+1])
				b.WriteString(pruned)
				b.WriteString(")")
				i = end + 1
				continue
			}
			b.WriteString(m[i:j])
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	out := b.String()
	if mentions(out, re) {
		return "", false
	}
	return out, true
}

// mentions reports whether s names the class outside strings and attribute
// selectors.
func mentions(s string, re *regexp.Regexp) bool {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			i += 2
		case '"', '\'':
			i = skipString(s, i)
		case '[':
			i = skipBracket(s, i)
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return re.MatchString(b.String())
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func skipString(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		if s[j] == '\\' {
			j++
			continue
		}
		if s[j] == q {
			return j + 1
		}
	}
	return len(s)
}

func skipBracket(s string, i int) int {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '"', '\'':
			j = skipString(s, j) - 1
		case ']':
			return j + 1
		}
	}
	return len(s)
}

// matchParen returns the index of the ")" closing the "(" at open.
func matchParen(s string, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '"', '\'':
			j = skipString(s, j) - 1
		case '[':
			j = skipBracket(s, j) - 1
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return len(s) - 1
}

// splitTop splits on commas outside parentheses, brackets and strings.
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for j := 0; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '"', '\'':
			j = skipString(s, j) - 1
		case '[':
			j = skipBracket(s, j) - 1
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:j])
				start = j + 1
			}
		}
	}
	return append(out, s[start:])
}

// LayerVars wraps every top-level ruleset that declares custom properties only
// (Basecoat's `:root{--background:..}` and `.dark{..}` theme defaults, which
// Tailwind emits outside any layer) in `@layer <layer>{...}`. Unlayered, those
// defaults beat every layered rule of the same specificity, the panel's token
// contract included; in the layer they are what they are meant to be: defaults.
// A `color-scheme` declaration counts as part of the theme. Rulesets inside
// at-rules and rulesets with any other real declaration are untouched.
func LayerVars(in []byte, layer string) ([]byte, error) {
	if layer == "" || strings.ContainsAny(layer, " {};,") {
		return nil, fmt.Errorf("layer-vars: bad layer name %q", layer)
	}
	var (
		edits       []editRange
		last, start int
		atDepth     int
		rsDepth     int
		real        bool
	)
	p := css.NewParser(parse.NewInputBytes(in), false)
	for {
		gt, _, data := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if err := p.Err(); !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("layer-vars: css parse error at %d: %w", off, err)
			}
			return apply(in, edits), nil
		case css.BeginAtRuleGrammar:
			atDepth++
		case css.EndAtRuleGrammar:
			atDepth--
		case css.BeginRulesetGrammar:
			if atDepth == 0 && rsDepth == 0 {
				start, real = last, false
			}
			rsDepth++
		case css.DeclarationGrammar:
			if string(data) != "color-scheme" { // Basecoat's .dark block pairs its tokens with it
				real = true
			}
		case css.EndRulesetGrammar:
			rsDepth--
			if atDepth == 0 && rsDepth == 0 && !real {
				edits = append(edits, editRange{start, start, "@layer " + layer + "{"}, editRange{off, off, "}"})
			}
		}
		last = off
	}
}
