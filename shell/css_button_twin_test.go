package shell_test

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const cssRoot = "internal/assets/static/css"

// legacyButtonTwin maps every legacy .btn-* modifier to the Basecoat attribute
// form components.Button actually renders: class="btn" plus data-variant /
// data-size. gp.css lists each look under both names, so a skin rule that names
// only the legacy class silently stops styling every Button in that skin. This
// map is the single table the guard below derives its oracles from.
var legacyButtonTwin = map[string]string{
	".btn-primary":   ".btn[data-variant=primary]",
	".btn-secondary": ".btn[data-variant=secondary]",
	".btn-ghost":     ".btn[data-variant=ghost]",
	".btn-danger":    ".btn[data-variant=destructive]",
	".btn-sm":        ".btn[data-size=sm]",
	".btn-lg":        ".btn[data-size=lg]",
}

var (
	cssComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRuleText = regexp.MustCompile(`([^{};]+)\{`)
)

// Every rule that names a legacy .btn-* modifier must also name the matching
// attribute selector in the same selector list, so a skin cannot style legacy
// markup and skip components.Button. Files are read recursively (skins/*.css
// included), comments are stripped first and selector lists are split only on
// top-level commas so :where(...) / :not(...) stay one part.
//
// Falsification: remove the `.btn[data-variant=secondary]` twin from
// iris-chrome.css `.btn-secondary` -> that rule's selector list no longer holds
// the attribute form -> RED.
func TestCSS_LegacyButtonClassesHaveVariantTwin(t *testing.T) {
	var files []string
	err := filepath.WalkDir(cssRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".css") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no .css files under %s", cssRoot)
	}

	classes := make([]string, 0, len(legacyButtonTwin))
	for class := range legacyButtonTwin {
		classes = append(classes, class)
	}
	sort.Strings(classes)

	for _, p := range files {
		css := cssComment.ReplaceAllString(readText(t, p), "")
		for _, rule := range cssRuleText.FindAllStringSubmatch(css, -1) {
			prelude := strings.TrimSpace(rule[1])
			if strings.HasPrefix(prelude, "@") {
				continue // at-rule prelude, not a selector list
			}
			parts := splitSelectorList(prelude)
			seen := make(map[string]bool, len(parts))
			for _, part := range parts {
				seen[strings.TrimSpace(part)] = true
			}
			for _, part := range parts {
				part = strings.TrimSpace(part)
				for _, class := range classes {
					if !hasButtonClass(part, class) {
						continue
					}
					want := withButtonTwin(part, class, legacyButtonTwin[class])
					if !seen[want] {
						t.Errorf("%s: selector %q names %s without its twin %q", p, part, class, want)
					}
				}
			}
		}
	}
}

// splitSelectorList splits a rule prelude on top-level commas: a comma inside
// :where(...) / :not(...) / :is(...) belongs to one selector part.
func splitSelectorList(prelude string) []string {
	var parts []string
	depth, start := 0, 0
	for i, r := range prelude {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, prelude[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, prelude[start:])
}

// legacyClassRef matches class as a whole token, so ".btn-sm" is not found
// inside a longer class name and the trailing punctuation is captured.
func legacyClassRef(class string) *regexp.Regexp {
	return regexp.MustCompile(`\.` + regexp.QuoteMeta(strings.TrimPrefix(class, ".")) + `([^\w-]|$)`)
}

func hasButtonClass(part, class string) bool {
	return legacyClassRef(class).MatchString(part)
}

// withButtonTwin rewrites every whole-token occurrence of class to twin, keeping
// whatever punctuation followed it (":hover", ")").
func withButtonTwin(part, class, twin string) string {
	return legacyClassRef(class).ReplaceAllString(part, twin+"$1")
}
