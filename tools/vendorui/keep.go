package main

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// KeepOptions drives Keep.
type KeepOptions struct {
	// Classes are the class names (no leading dot) a kept selector may name.
	Classes []string
	// Layer wraps the output in `@layer <Layer>{...}` when non-empty.
	Layer string
	// VarLayer, instead of Layer, puts only the custom-property declarations in
	// `@layer <VarLayer>{...}` and leaves every rule unlayered (see SplitVars).
	VarLayer string
	// Fallbacks maps a custom-property name (`--accent`) to the literal a bare
	// `var(--accent)` falls back to. A bare var() whose name is neither defined
	// in the output nor listed here fails the run.
	Fallbacks map[string]string
	// Rewrites are exact substrings of the compacted output and their
	// replacements: a declaration upstream hard-codes where a token exists. Each
	// old string must occur exactly once, so an upstream change fails the run
	// instead of silently skipping the rewrite.
	Rewrites [][2]string
}

// ambient class names and selectors that carry no component of their own: the
// theme switches (`.dark`, `[data-theme=...]`) and the root element.
var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

var (
	ambientClass = map[string]bool{"dark": true, "light": true}
	classToken   = regexp.MustCompile(`\.(-?[_a-zA-Z][_a-zA-Z0-9-]*)`)
	themeAttr    = regexp.MustCompile(`\[data-theme[^\]]*\]`)
	rootToken    = regexp.MustCompile(`(^|[^\w-])(:root|html)([^\w-]|$)`)
	bareVar      = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*\)`)
)

// Keep returns css reduced to the rules a fixed set of classes needs.
//
// A rule survives when every member of its selector list is either
//   - a root/theme selector (`:root`, `html`, `.dark`, `[data-theme=..]` and
//     combinations of those), kept whole: its custom properties are the token
//     blocks, and its few plain declarations (font, colour, text rendering)
//     are the page defaults the pixels depend on, or
//   - a complex selector that names at least one listed class and no unlisted
//     one (`.dark .pm7-button:hover` qualifies; `.pm7-button .pm7-icon` does not
//     unless pm7-icon is listed), or
//   - a selector that names no class at all (`*`, `body`, `:focus-visible`,
//     `::selection`): the page defaults every pixel inherits. One that hooks a
//     pm7 widget through a `[data-pm7*]` attribute is dropped.
//
// Members that fail are dropped from a list, rulesets left without a selector
// go, and so do at-rule blocks left empty. An @keyframes block survives only
// when a surviving declaration names it. Comments are removed. Then every
// bare var(--x) is given a fallback (see KeepOptions.Fallbacks) and the result
// is wrapped in the layer.
func Keep(in []byte, o KeepOptions) ([]byte, error) {
	out, err := keepCore(in, o)
	if err != nil {
		return nil, err
	}
	for _, rw := range o.Rewrites {
		if n := strings.Count(string(out), rw[0]); n != 1 {
			return nil, fmt.Errorf("keep: rewrite %q matches %d times, want 1", rw[0], n)
		}
		out = []byte(strings.Replace(string(out), rw[0], rw[1], 1))
	}
	return out, nil
}

func keepCore(in []byte, o KeepOptions) ([]byte, error) {
	if len(o.Classes) == 0 {
		return nil, errors.New("keep: no classes")
	}
	listed := make(map[string]bool, len(o.Classes))
	for _, c := range o.Classes {
		if c == "" || strings.ContainsAny(c, " .,:#[]()") {
			return nil, fmt.Errorf("keep: bad class name %q", c)
		}
		listed[c] = true
	}
	out, err := rewrite(in, func(sel string) (string, bool, bool) {
		var kept []string
		for _, m := range splitTop(sel) {
			if keepMember(m, listed) {
				kept = append(kept, m)
			}
		}
		return strings.Join(kept, ","), len(kept) > 0, false
	})
	if err != nil {
		return nil, err
	}
	if out, err = dropUnusedKeyframes(out); err != nil {
		return nil, err
	}
	out = compact(out)
	if out, err = applyFallbacks(out, o.Fallbacks); err != nil {
		return nil, err
	}
	if o.VarLayer != "" {
		vars, rest, err := SplitVars(out)
		if err != nil {
			return nil, err
		}
		res := append([]byte("@layer "+o.VarLayer+"{\n"), vars...)
		res = append(res, "\n}\n"...)
		return append(res, rest...), nil
	}
	if o.Layer != "" {
		out = append(append([]byte("@layer "+o.Layer+"{\n"), out...), "}\n"...)
	}
	return out, nil
}

// keepMember decides one complex selector of a selector list.
func keepMember(m string, listed map[string]bool) bool {
	m = strings.TrimSpace(m)
	flat := blank(m)
	if isVarBlockSelector(flat) {
		return true
	}
	if strings.Contains(m, "[data-pm7") {
		return false // a pm7 widget hook (dialogs): nothing here renders one
	}
	seen := false
	for _, t := range classToken.FindAllStringSubmatch(flat, -1) {
		name := t[1]
		if ambientClass[name] {
			continue
		}
		if !listed[name] {
			return false
		}
		seen = true
	}
	if seen {
		return true
	}
	// No class at all: the page defaults (box-sizing, margin reset, line-height,
	// focus ring, scrollbars, selection). Every page's pixels depend on them.
	return !classToken.MatchString(flat)
}

// isVarBlockSelector reports a selector made of the root element and theme
// switches only (`:root`, `html.dark`, `.dark`, `:root[data-theme=dark]`).
func isVarBlockSelector(flat string) bool {
	s := themeAttr.ReplaceAllString(flat, "")
	s = classToken.ReplaceAllStringFunc(s, func(tok string) string {
		if ambientClass[tok[1:]] {
			return ""
		}
		return tok
	})
	s = strings.TrimSpace(s)
	if s == "" {
		return flat != "" && (themeAttr.MatchString(flat) || strings.Contains(flat, ".dark") || strings.Contains(flat, ".light"))
	}
	return s == ":root" || s == "html" || s == "html:root"
}

// blank returns s with strings and attribute selectors replaced by spaces
// except `[data-theme..]`, which isVarBlockSelector needs to see.
func blank(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			b.WriteString(s[i:min(i+2, len(s))])
			i += 2
		case '"', '\'':
			i = skipString(s, i)
			b.WriteByte(' ')
		case '[':
			j := skipBracket(s, i)
			if themeAttr.MatchString(s[i:j]) {
				b.WriteString(s[i:j])
			} else {
				b.WriteByte(' ')
			}
			i = j
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

var kfName = regexp.MustCompile(`@(?:-webkit-)?keyframes\s+([^\s{]+)`)

// dropUnusedKeyframes removes every top-level @keyframes block whose name no
// declaration outside keyframes mentions.
func dropUnusedKeyframes(in []byte) ([]byte, error) {
	type kf struct {
		start, end int
		name       string
	}
	var (
		blocks []kf
		start  = -1
		name   string
		depth  int
		last   int
		body   strings.Builder // everything outside a keyframes block
		pos    int
	)
	p := css.NewParser(parse.NewInputBytes(in), false)
loop:
	for {
		gt, _, _ := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if err := p.Err(); !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("keep: css parse error at %d: %w", off, err)
			}
			break loop
		case css.BeginAtRuleGrammar:
			if depth == 0 {
				if m := kfName.FindSubmatch(in[last:off]); m != nil {
					start, name = last, string(m[1])
				}
			}
			depth++
		case css.EndAtRuleGrammar:
			depth--
			if depth == 0 && start >= 0 {
				blocks = append(blocks, kf{start, off, name})
				body.Write(in[pos:start])
				pos = off
				start = -1
			}
		case css.BeginRulesetGrammar:
			depth++
		case css.EndRulesetGrammar:
			depth--
		}
		last = off
	}
	body.Write(in[pos:])
	text := body.String()
	var edits []editRange
	for _, b := range blocks {
		if !regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(b.name) + `([^\w-]|$)`).MatchString(text) {
			edits = append(edits, editRange{b.start, b.end, ""})
		}
	}
	return apply(in, edits), nil
}

// compact removes comments and collapses blank lines and trailing blanks. It
// never touches a string.
func compact(in []byte) []byte {
	var b strings.Builder
	s := string(in)
	for i := 0; i < len(s); {
		switch {
		case s[i] == '"' || s[i] == '\'':
			j := skipString(s, i)
			b.WriteString(s[i:j])
			i = j
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += end + 4
			}
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	lines := strings.Split(b.String(), "\n")
	var out []string
	for _, l := range lines {
		l = strings.TrimRight(l, " \t\r")
		if l == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, l)
	}
	return []byte(strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n")
}

// applyFallbacks gives every bare var(--x) a fallback unless the output
// defines --x itself.
func applyFallbacks(in []byte, fb map[string]string) ([]byte, error) {
	text := string(in)
	var missing []string
	out := bareVar.ReplaceAllStringFunc(text, func(m string) string {
		name := bareVar.FindStringSubmatch(m)[1]
		if regexp.MustCompile(`(^|[\s;{])` + regexp.QuoteMeta(name) + `\s*:`).MatchString(text) {
			return m
		}
		lit, ok := fb[name]
		if !ok {
			missing = append(missing, name)
			return m
		}
		return "var(" + name + ", " + lit + ")"
	})
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("keep: no fallback for %s", strings.Join(uniq(missing), ", "))
	}
	return []byte(out), nil
}

func uniq(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// VarBlock returns the custom properties that apply under the given selectors
// (the first top-level ruleset of each, later ones overriding earlier ones:
// `:root`, then `:root.dark`), with every `var(--x)` value resolved against
// the merged set so the result is made of literals.
func VarBlock(in []byte, sels ...string) (map[string]string, error) {
	raw := map[string]string{}
	for _, sel := range sels {
		if err := varBlockInto(raw, in, sel); err != nil {
			return nil, err
		}
	}
	return resolveVars(raw)
}

func varBlockInto(raw map[string]string, in []byte, sel string) error {
	p := css.NewParser(parse.NewInputBytes(in), false)
	var (
		last, depth int
		inside      bool
		done        bool
	)
	for {
		gt, _, data := p.Next()
		off := p.Offset()
		switch gt {
		case css.ErrorGrammar:
			if err := p.Err(); !errors.Is(err, io.EOF) {
				return fmt.Errorf("keep: css parse error at %d: %w", off, err)
			}
			if !done {
				return fmt.Errorf("keep: no ruleset %q", sel)
			}
			return nil
		case css.BeginRulesetGrammar:
			if depth == 0 && !done && strings.TrimSpace(cssComment.ReplaceAllString(string(in[last:off-1]), "")) == sel {
				inside = true
			}
			depth++
		case css.EndRulesetGrammar:
			depth--
			if depth == 0 && inside {
				inside, done = false, true
			}
		case css.CustomPropertyGrammar:
			if inside {
				var v strings.Builder
				for _, t := range p.Values() {
					v.Write(t.Data)
				}
				raw[string(data)] = strings.TrimSpace(v.String())
			}
		}
		last = off
	}
}

var anyVar = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*(?:,[^)]*)?\)`)

func resolveVars(raw map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(raw))
	for k := range raw {
		v := raw[k]
		for i := 0; anyVar.MatchString(v); i++ {
			if i > 8 {
				return nil, fmt.Errorf("keep: %s does not resolve to a literal (%s)", k, raw[k])
			}
			bad := ""
			v = anyVar.ReplaceAllStringFunc(v, func(m string) string {
				ref := anyVar.FindStringSubmatch(m)[1]
				r, ok := raw[ref]
				if !ok {
					bad = ref
					return m
				}
				return r
			})
			if bad != "" {
				return nil, fmt.Errorf("keep: %s references undefined %s", k, bad)
			}
		}
		out[k] = v
	}
	return out, nil
}
