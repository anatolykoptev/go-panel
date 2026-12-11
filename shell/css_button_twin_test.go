package shell_test

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

const cssRoot = "internal/assets/static/css"

var (
	cssComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRuleText = regexp.MustCompile(`([^{};]+)\{`)
)

// Every rule that names a legacy .btn-* modifier must also name the matching
// attribute selector in the same selector list, so a skin cannot style legacy
// markup and skip components.Button. The legacy -> attribute table is
// components.ButtonClassTwins, derived from variantAttr and knownSizes, so a new
// Variant or Size reaches this guard on its own. Files are read recursively
// (skins/*.css included), comments are stripped first and selector lists are
// split only on top-level commas so :where(...) / :not(...) stay one part.
//
// Falsification: remove the `.btn[data-variant=secondary]` twin from
// iris-chrome.css `.btn-secondary` -> that rule's selector list no longer holds
// the attribute form -> RED.
func TestCSS_LegacyButtonClassesHaveVariantTwin(t *testing.T) {
	twins := components.ButtonClassTwins()
	if len(twins) == 0 {
		t.Fatal("components.ButtonClassTwins is empty; the guard has no oracle")
	}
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

	classes := make([]string, 0, len(twins))
	for class := range twins {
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
					want := withButtonTwin(part, class, twins[class])
					if !seen[want] {
						t.Errorf("%s: selector %q names %s without its twin %q", p, part, class, want)
					}
				}
				// The reverse: an attribute twin whose legacy part was dropped leaves
				// legacy markup (btnClass) without the rule.
				for _, class := range classes {
					attr := twins[class]
					if !strings.Contains(part, attr) {
						continue
					}
					if legacy := strings.Replace(part, attr, class, 1); !seen[legacy] {
						t.Errorf("%s: selector %q names %s without its legacy part %q", p, part, attr, legacy)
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
