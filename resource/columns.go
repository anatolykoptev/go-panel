package resource

import (
	"fmt"
	"time"

	"github.com/anatolykoptev/go-kit/admintable"
)

// ColumnKind says what a list column is FOR, and the table sizes it from that
// instead of from the width of whatever text happens to be in it.
//
// Without it every column was auto-sized, so the browser split the free width by
// each column's longest word: a long label (the thing the operator reads the row
// by) was squeezed to one word per line while a date column took a generous
// share. Mature tables (Filament's grow(), TanStack's size/minSize) decide the
// same way: one column grows, the rest hug their content.
type ColumnKind string

const (
	// ColumnAuto is the zero value: the framework picks. The first column is
	// ColumnPrimary, a column with Align "right" is ColumnNumeric, every other
	// column is ColumnCompact. Consumers that never set a kind get exactly this.
	ColumnAuto ColumnKind = ""
	// ColumnPrimary is the row's title: it takes the width the others leave, has
	// a readable minimum, wraps and clamps at two lines (full text in the
	// tooltip). Declare it on a column other than the first when the first is,
	// say, an icon or a checkbox.
	ColumnPrimary ColumnKind = "primary"
	// ColumnCompact hugs its content on one line (dates, ids, prefixes, status
	// pills, short names); an overlong value is cut with an ellipsis and keeps
	// the full text in the tooltip.
	ColumnCompact ColumnKind = "compact"
	// ColumnNumeric is ColumnCompact, right-aligned, tabular figures.
	ColumnNumeric ColumnKind = "numeric"
	// ColumnActions hugs its content on one line, right-aligned: a column of
	// buttons or links the consumer renders as Cell.HTML.
	ColumnActions ColumnKind = "actions"
)

// valid reports whether k is one of the declared kinds ("" included).
func (k ColumnKind) valid() bool {
	switch k {
	case ColumnAuto, ColumnPrimary, ColumnCompact, ColumnNumeric, ColumnActions:
		return true
	}
	return false
}

// columnKindAt resolves the kind of column i: the declared one (keyed by
// admintable.Column.Key), else the default described on ColumnAuto. An index
// past the declared columns (a row with extra cells) is compact.
func columnKindAt(cols []admintable.Column, declared map[string]ColumnKind, i int) ColumnKind {
	if i >= len(cols) {
		return ColumnCompact
	}
	if k := declared[cols[i].Key]; k != ColumnAuto {
		return k
	}
	switch {
	case cols[i].Align == "right":
		return ColumnNumeric
	case i == 0:
		return ColumnPrimary
	}
	return ColumnCompact
}

// colClass is the class attribute of a <th>/<td> of column i. One function for
// the list, the Trash and the header, so a column cannot be sized differently in
// two places.
func colClass(cols []admintable.Column, declared map[string]ColumnKind, i int) string {
	return "col-" + string(columnKindAt(cols, declared, i))
}

// validateColumnKinds fails fast on a ColumnKinds entry that can never apply: a
// key naming no column (a typo that would silently leave the column on its
// default) or an unknown kind.
func validateColumnKinds(r Resource) {
	keys := make(map[string]bool, len(r.Sort.Columns))
	for _, c := range r.Sort.Columns {
		keys[c.Key] = true
	}
	for key, kind := range r.ColumnKinds {
		if !keys[key] {
			panic(fmt.Sprintf("resource.Register %q: ColumnKinds key %q names no Sort.Columns Key", r.Name, key))
		}
		if !kind.valid() {
			panic(fmt.Sprintf("resource.Register %q: ColumnKinds[%q] = %q is not a ColumnKind", r.Name, key, kind))
		}
	}
}

// titleMinLen is the value length from which a cell carries its own text as a
// tooltip. Shorter text is never cut, so a tooltip repeating it is noise.
const titleMinLen = 24

// cellTitle is the tooltip of a plain cell: the declared Title, else the value
// itself when it is long enough to be clipped.
func cellTitle(c Cell) string {
	if c.Title != "" {
		return c.Title
	}
	if len(c.Value) >= titleMinLen {
		return c.Value
	}
	return ""
}

// TimeCell is a compact date cell: "Dec 13, 02:24" within the current year,
// "Dec 13, 2025" for an older or later year, with the full RFC 3339 instant as
// the tooltip. A zero time is an empty cell. The time is shown in t's own
// location, so convert it first (t.In(loc)) if the panel has an operator zone.
func TimeCell(t time.Time) Cell { return timeCellAt(t, time.Now()) }

// timeCellAt is TimeCell with the clock injected.
func timeCellAt(t, now time.Time) Cell {
	if t.IsZero() {
		return Cell{}
	}
	layout := "Jan 2, 15:04"
	if t.Year() != now.In(t.Location()).Year() {
		layout = "Jan 2, 2006"
	}
	return Cell{Value: t.Format(layout), Title: t.Format(time.RFC3339)}
}
