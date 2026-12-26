package resource

import (
	"strconv"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-kit/admintable"
)

// TableSpec describes an embedded table. Columns are presentation metadata
// here. Only a Resource supplies sorting routes and write controls.
type TableSpec struct {
	Columns     []admintable.Column
	ColumnKinds map[string]ColumnKind
	Rows        []Row
	Caption     string          // visible table caption
	Label       string          // scroll region name, defaults to Caption or the first column label
	Empty       templ.Component // defaults to the panel's translated NoResults
	Pager       templ.Component // optional navigation outside the scroll region
	// PhoneFigures changes the phone card of an embedded table of figures: the
	// first cell heads the card, the right-aligned cells sit side by side with
	// their column labels above, and every other cell follows on its own line.
	// The header row is hidden there, so keep it for tables without sort links.
	PhoneFigures bool
	// PhoneLabels renames a column on a phone, by Column.Key; "" shows that
	// column's cells with no label.
	PhoneLabels map[string]string

	list *listPageData
}

func listSpec(d listPageData) TableSpec {
	return TableSpec{
		Columns: d.Resource.Sort.Columns, ColumnKinds: d.Resource.ColumnKinds,
		Rows: d.Rows, Label: d.Resource.Title, Pager: pagination(d), list: &d,
	}
}

// DetailTable has a fixed row width. Pad short rows and ignore surplus cells.
func (d DetailTable) spec(label string) TableSpec {
	t := TableSpec{Label: label, Columns: make([]admintable.Column, len(d.Columns)), Rows: make([]Row, len(d.Rows))}
	for i, col := range d.Columns {
		t.Columns[i] = admintable.Column{Label: col.Label, Align: col.Align}
	}
	for i, row := range d.Rows {
		cells := make([]Cell, len(d.Columns))
		for j, cell := range row[:min(len(row), len(cells))] {
			if cell.Href != "" {
				cells[j] = LinkCell(cell.Value, cell.Href)
			} else {
				cells[j].Value = cell.Value
			}
		}
		t.Rows[i].Cells = cells
	}
	return t
}

// stackMode names the phone layout. A Resource list keeps its sort links in the
// header row, so it always stacks as plain cards.
func (t TableSpec) stackMode() string {
	if t.PhoneFigures && t.list == nil {
		return "figures"
	}
	return "cards"
}

func (t TableSpec) columnLabel(i int) string {
	if i < len(t.Columns) {
		return t.Columns[i].Label
	}
	return ""
}

func (t TableSpec) phoneLabel(i int) string {
	if i < len(t.Columns) {
		if s, ok := t.PhoneLabels[t.Columns[i].Key]; ok {
			return s
		}
	}
	return t.columnLabel(i)
}

func (t TableSpec) regionLabel() string {
	if t.Label != "" {
		return t.Label
	}
	if t.Caption != "" {
		return t.Caption
	}
	return t.columnLabel(0)
}

func (t TableSpec) colspan() string {
	if t.list != nil {
		return listColspan(*t.list)
	}
	return strconv.Itoa(max(1, len(t.Columns)))
}

func (t TableSpec) detailHref(row Row, i int) string {
	if i != 0 {
		return ""
	}
	if t.list != nil {
		return rowDetailHref(*t.list, row)
	}
	return row.Href
}

func sortDirection(state admintable.State) string {
	if state.Dir == admintable.Asc {
		return "ascending"
	}
	return "descending"
}

// colHeaderStyle builds the inline style for a <th> element from Column.Width and Column.Align.
// Empty styles are inert.
func colHeaderStyle(col admintable.Column) string {
	s := ""
	if col.Width != "" {
		s += "width:" + col.Width + ";"
	}
	if col.Align != "" {
		s += "text-align:" + col.Align + ";"
	}
	return s
}

func colCellStyleAt(cols []admintable.Column, i int) string {
	if i >= len(cols) {
		return ""
	}
	col := cols[i]
	s := ""
	if col.Align != "" {
		s += "text-align:" + col.Align + ";"
	}
	return s
}
