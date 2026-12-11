package components

// VariantAttrForTest exposes the production Variant -> data-variant map to the
// external test package, so the CSS contract test iterates what Button actually
// emits instead of a hand-written copy of the variants that can drift.
var VariantAttrForTest = variantAttr

// KnownSizesForTest exposes the production Size validity set to the external
// test package, so the twin table is checked against the sizes Button accepts
// rather than a hand-written copy that can drift.
var KnownSizesForTest = knownSizes
