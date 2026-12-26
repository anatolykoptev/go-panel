package resource_test

import (
	"os"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/resource"
)

func renderTable(t *testing.T, spec resource.TableSpec) string {
	t.Helper()
	var b strings.Builder
	if err := resource.TableView(spec).Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func wantTableMarkup(t *testing.T, body string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(body, fragment) {
			t.Errorf("missing %q in %s", fragment, body)
		}
	}
}

// Falsification: restore the first-column link branch before HTML or Content
// and the explicit cells turn into links to the wrong destination.
func TestCellContentPrecedence(t *testing.T) {
	c := resource.ComponentCell(templ.Raw("<strong>custom</strong>"))
	c.Value, c.HTML, c.Title, c.Sub = "<b>hidden</b>", true, "A&B", "<secondary>"
	rows := []resource.Row{
		{Href: "/wrong-1", Cells: []resource.Cell{c, resource.CodeCell("<key>")}},
		{Href: "/wrong-2", Cells: []resource.Cell{{HTML: true, Value: "<i>trusted</i>"}, resource.LinkCell("<open>", "javascript:alert(1)")}},
		{Href: "/detail", Cells: []resource.Cell{{Value: "<name>"}, {Value: "plain"}}},
	}
	body := renderList(t, statusResource(rows, nil), "?sort=name&dir=desc")
	wantTableMarkup(t, body, "<strong>custom</strong>", `title="A&amp;B"`, "&lt;secondary&gt;", "<i>trusted</i>",
		`href="/detail">&lt;name&gt;</a>`, "<code>&lt;key&gt;</code>", "TemplFailedSanitizationURL", "&lt;open&gt;</a>", `aria-sort="descending"`)
	if strings.Contains(body, "/wrong-") || strings.Contains(body, "<b>hidden") || strings.Contains(body, "javascript:alert") || strings.Count(body, `href="/detail"`) != 1 {
		t.Fatal("a suppressed value or unsafe or duplicate link reached the list")
	}
}

// Falsification: omit the TableView scroll wrapper, ignore column overrides,
// or emit a Resource sort target for a standalone sortable column.
func TestTableView(t *testing.T) {
	spec := resource.TableSpec{
		Caption:     "A & B",
		Columns:     []admintable.Column{{Key: "name", Label: "Name", Sortable: true}, {Key: "amount", Label: "Amount", Align: "right"}},
		ColumnKinds: map[string]resource.ColumnKind{"name": resource.ColumnCompact},
		Rows:        []resource.Row{{Href: "/one", Emphasis: true, Cells: []resource.Cell{{Value: "One"}, {Value: "3"}}}},
		Pager:       templ.Raw("<nav>Next</nav>"),
	}
	body := renderTable(t, spec)
	wantTableMarkup(t, body, `role="region" tabindex="0" aria-label="A &amp; B"`, "<caption>A &amp; B</caption>",
		`data-stack="cards"`, `<th class="col-compact" scope="col"`, `<td class="col-numeric"`, `data-label="Amount"`,
		`class="row-emphasis"`, `href="/one">One</a>`, "</table></div><nav>Next</nav>")
	if strings.Contains(body, "hx-get") {
		t.Error("standalone table generated a sort route")
	}

	// Falsification: hard-code the default empty message or lose the colspan.
	spec.Rows, spec.Empty = nil, templ.Raw("<em>Nothing here</em>")
	wantTableMarkup(t, renderTable(t, spec), `colspan="2"`, "<em>Nothing here</em>")
}

// Falsification: render data-stack="cards" unconditionally, or delete the
// figures rules from gp.css.
func TestTableViewPhoneFigures(t *testing.T) {
	spec := resource.TableSpec{
		Columns:      []admintable.Column{{Key: "name", Label: "Name"}, {Key: "views", Label: "Views", Align: "right"}},
		Rows:         []resource.Row{{Cells: []resource.Cell{{Value: "One"}, {Value: "3"}}}},
		PhoneFigures: true,
	}
	wantTableMarkup(t, renderTable(t, spec), `data-stack="figures"`, `<td class="col-numeric" style="text-align:right;" data-label="Views"`)
	css, err := os.ReadFile("../shell/internal/assets/static/css/gp.css")
	if err != nil {
		t.Fatal(err)
	}
	wantTableMarkup(t, string(css), `:root .crm-table[data-stack=figures] tr>td.col-numeric{flex:1 1 4.5rem`,
		`:root .crm-table[data-stack=figures] tr>td,`, `:root .crm-table[data-stack=figures] tr>td:first-child{order:0}`,
		`.crm-table[data-stack=figures] td.col-numeric[data-label]:not([data-label=""])::before{content:attr(data-label);display:block;`,
		`.crm-table[data-stack=figures] tbody tr:last-child{border-bottom:0}`)
}

// Falsification: check RawHTML first or restore the old detail-only table.
func TestDetailSectionContent(t *testing.T) {
	sections := []resource.DetailSection{
		{Title: "Custom", Content: templ.Raw("<strong>chosen</strong>"), RawHTML: "<em>hidden</em>", Items: []resource.DetailItem{{Label: "hidden-item"}}},
		{Title: "Totals", Table: resource.DetailTable{Columns: []resource.DetailColumn{{Label: "Amount", Align: "right"}}, Rows: [][]resource.DetailCell{{{Value: "12"}}}}},
	}
	body := renderDetail(t, detailTableResource("orders", sections), "1")
	wantTableMarkup(t, body, ">Custom</div>", "<strong>chosen</strong>", `aria-label="Totals"`, `data-stack="cards"`, `data-label="Amount"`, `<td class="col-numeric"`)
	if strings.Contains(body, "<em>hidden") || strings.Contains(body, "hidden-item") {
		t.Fatal("section content leaked a fallback")
	}
}

// Falsification: revert trashRow to the old HTML/text branch and code markup disappears.
func TestTrashCellContent(t *testing.T) {
	p := newWriterPanel()
	rows := []resource.Row{{ID: "a", Href: "/live", Cells: []resource.Cell{resource.CodeCell("a")}}}
	resource.Register(p, trashResource("items", rows, 1, nil))
	cookie, _ := loginAndGetCookie(t, p)
	_, body := getTrashPage(t, p, cookie, "/admin/trash")
	wantTableMarkup(t, body, "<code>a</code>")
	if strings.Contains(body, `href="/live"`) {
		t.Fatal("trash linked to the live row")
	}
}
