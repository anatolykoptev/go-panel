package components_test

import (
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

// TestButtonClassTwins_CoversEveryVariantAndSize pins the twin table to the
// component's own tables: every Variant in variantAttr and every Size in
// knownSizes must answer a selector in ButtonClassTwins, so a CSS guard that
// reads the twins can never miss a look Button can render.
//
// Falsification: add a Variant to variantAttr (components/ui.templ) without a
// btnClass case or a knownSizes entry without iterating it in
// ButtonClassTwins -> that look has no twin -> RED.
func TestButtonClassTwins_CoversEveryVariantAndSize(t *testing.T) {
	twins := components.ButtonClassTwins()
	if len(twins) == 0 {
		t.Fatal("ButtonClassTwins is empty; the CSS guards have no oracle")
	}
	seen := make(map[string]string, len(twins))
	for legacy, attr := range twins {
		seen[attr] = legacy
	}

	if len(components.VariantAttrForTest) == 0 {
		t.Fatal("VariantAttrForTest is empty; the variant coverage cannot be checked")
	}
	for v, attr := range components.VariantAttrForTest {
		want := ".btn[data-variant=" + attr + "]"
		legacy, ok := seen[want]
		if !ok {
			t.Errorf("Variant(%d) emits %s, but ButtonClassTwins has no %s", int(v), want, want)
			continue
		}
		if !strings.HasPrefix(legacy, ".btn-") {
			t.Errorf("Variant(%d): legacy class for %s is %q, want a .btn-* modifier", int(v), attr, legacy)
		}
	}

	if len(components.KnownSizesForTest) == 0 {
		t.Fatal("KnownSizesForTest is empty; the size coverage cannot be checked")
	}
	for size := range components.KnownSizesForTest {
		want := ".btn[data-size=" + string(size) + "]"
		if _, ok := seen[want]; !ok {
			t.Errorf("Size(%q) emits %s, but ButtonClassTwins has no %s", string(size), want, want)
		}
	}
}
