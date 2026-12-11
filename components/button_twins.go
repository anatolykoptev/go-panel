package components

import "strings"

// ButtonClassTwins returns the ONE table of legacy button class selectors to
// the selector Button actually renders for the same look:
//
//	".btn-primary" -> ".btn[data-variant=primary]"
//	".btn-danger"  -> ".btn[data-variant=destructive]"
//	".btn-sm"      -> ".btn[data-size=sm]"
//
// It exists so the CSS guards (shell, resource) key off the component's own
// tables: the variant side is built from variantAttr with its legacy name taken
// from btnClass, and the size side from knownSizes, so a Variant or Size added
// there reaches every guard with no hand-written list to keep in sync.
func ButtonClassTwins() map[string]string {
	twins := make(map[string]string, len(variantAttr)+len(knownSizes))
	for v, attr := range variantAttr {
		legacy := strings.TrimPrefix(btnClass(v), "btn ")
		twins["."+legacy] = ".btn[data-variant=" + attr + "]"
	}
	for size := range knownSizes {
		twins[".btn-"+string(size)] = ".btn[data-size=" + string(size) + "]"
	}
	return twins
}
