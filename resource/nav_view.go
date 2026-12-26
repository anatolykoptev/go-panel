package resource

import (
	"context"

	"github.com/anatolykoptev/go-panel/shell"
)

// NavView reshapes one session's sidebar: it gets the items this session may see,
// headers included and the current page marked Active, and returns what to draw.
// The slice is the call's own, so it may be edited and returned.
type NavView func(ctx context.Context, items []shell.NavItem) []shell.NavItem

// SetNavView installs the panel's NavView, for a role that needs a shorter menu
// than the registry. Call it at setup time, like AddNav.
//
// It changes what is drawn and nothing else: every registered page keeps its
// address and its own role gate. A page the view drops must stay reachable from a
// page it keeps; SessionNav lists them.
func (p *Panel) SetNavView(v NavView) { p.navView = v }

// SessionNav is every sidebar item the session on ctx may see, headers included,
// before SetNavView: the source for a page that links to what the menu leaves out.
func (p *Panel) SessionNav(ctx context.Context) []shell.NavItem {
	return p.sessionNav(ctx, "")
}
