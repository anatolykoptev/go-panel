package components

import (
	"context"
	"maps"

	"github.com/a-h/templ"
)

// A split chooses how all its sheet controls work, including the ones in
// nested composers and menus. Rendering a separate component is unaffected.
type asideViewsKey struct{}

func splitContext(ctx context.Context, o SplitViewOpts) context.Context {
	if o.Aside == nil || o.AsideViews == nil {
		return ctx
	}
	return context.WithValue(ctx, asideViewsKey{}, true)
}

func inAside(ctx context.Context) bool { return ctx.Value(asideViewsKey{}) == true }

func sheetTarget(ctx context.Context, id string) templ.Attributes {
	if inAside(ctx) {
		return templ.Attributes{"aria-controls": id, "data-gp-view": true}
	}
	return SheetTarget(id)
}

// The keys a sheet control writes in a split with side views. Caller Attrs
// cannot set them in any letter case: a second target or the modal trigger
// would send the press to the wrong place. Outside such a split, and on a
// control that opens no sheet, the caller keeps these keys as before.
var (
	asideTargetKeys      = []string{"aria-controls", "data-gp-view", "popovertarget"}
	actionAsideOwned     = withOwned(actionOwned, asideTargetKeys...)
	iconButtonAsideOwned = withOwned(iconButtonOwned, asideTargetKeys...)
)

func withOwned(base map[string]bool, keys ...string) map[string]bool {
	out := make(map[string]bool, len(base)+len(keys))
	maps.Copy(out, base)
	for _, k := range keys {
		out[k] = true
	}
	return out
}

func actionAttrs(ctx context.Context, a ActionItem) templ.Attributes {
	own := currentAttrs(a.Current)
	owned := actionOwned
	if a.Sheet != "" && a.Post == nil && a.Href == "" {
		maps.Copy(own, sheetTarget(ctx, a.Sheet))
		if inAside(ctx) {
			owned = actionAsideOwned
		}
	}
	return mergeAttrs(own, a.Attrs, owned)
}

func quietAttrs(ctx context.Context, o QuietOpts) templ.Attributes {
	own := templ.Attributes{"data-main": o.Main}
	owned := iconButtonOwned
	if o.Sheet != "" && o.Href == "" && o.Post == nil {
		maps.Copy(own, sheetTarget(ctx, o.Sheet))
		if inAside(ctx) {
			owned = iconButtonAsideOwned
		}
	}
	return mergeAttrs(own, o.Attrs, owned)
}
