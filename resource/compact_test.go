package resource_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/resource"
)

func compactRows() []resource.Row {
	return []resource.Row{
		{ID: "1", Cells: []resource.Cell{{Value: "Anna"}, {Value: "new"}}, Compact: []components.InboxRow{
			{Title: "Anna <b>", Time: "until 12 May", Preview: "anna@example.test"},
			{Title: "Anna again", Href: "/admin/other/7"},
		}},
		{ID: "2", Href: "/admin/leads/2", Cells: []resource.Cell{{Value: "Boris"}, {Value: "won"}}},
	}
}

// Falsification: drop the InboxList of listRowsFragment, the Href default or the
// first-cell fallback of compactRows, or the out-of-band list of listRowsAppend.
func TestCompactRows(t *testing.T) {
	page := renderList(t, statusResource(compactRows(), nil), "")
	_, list, ok := strings.Cut(page, `<div class="gp-compact" id="leads-compact">`)
	if !ok {
		t.Fatal("no compact list on the page")
	}
	list, table, _ := strings.Cut(list, `<div class="crm-table-scroll"`)
	for _, want := range []string{"Anna &lt;b&gt;</strong>", "until 12 May", "anna@example.test", `href="/admin/other/7"`, `href="/admin/leads/2"`, "<strong>Boris</strong>"} {
		if !strings.Contains(list, want) {
			t.Errorf("compact list lacks %q:\n%s", want, list)
		}
	}
	if !strings.Contains(table, `data-label="Status"`) {
		t.Error("the table is gone: wide screens have no list")
	}

	more := renderList(t, statusResource(compactRows(), nil), "/rows?append=compact")
	if !strings.HasPrefix(strings.TrimSpace(more), "<tr") || !strings.Contains(more, `<ul hx-swap-oob="beforeend:#leads-compact&gt;ul">`) || strings.Count(more, "<li") != 3 {
		t.Errorf("load more does not extend the compact list:\n%s", more)
	}

	plain := compactRows()[1:]
	if strings.Contains(renderList(t, statusResource(plain, nil), ""), "gp-compact") {
		t.Error("a list without Compact lost its cards")
	}
}

// A page that Load more adds is seen on a phone, whatever its own rows declare.
//
// Falsification: decide by the rows of the page in listPageData.compact, or write
// append=1 in the link whatever the first page was drawn as.
func TestCompactRows_LoadMoreKeepsTheForm(t *testing.T) {
	list := func(rows []resource.Row, path string) string {
		res := statusResource(rows, nil)
		res.Lister = func(context.Context, resource.ListQuery) ([]resource.Row, int, error) { return rows, 500, nil }
		return renderList(t, res, path)
	}
	mixed, plain := compactRows(), compactRows()[1:]
	for _, c := range []struct {
		name, path, link string
		rows             []resource.Row
		toList           bool
	}{
		{"plain page after a compact one", "/rows?page=2&append=compact", "append=compact", plain, true},
		{"compact page after a plain one", "/rows?page=2&append=1", "append=1", mixed, false},
	} {
		body := list(c.rows, c.path)
		if got := strings.Contains(body, "leads-compact"); got != c.toList {
			t.Errorf("%s: goes to the compact list = %v, want %v:\n%s", c.name, got, c.toList, body)
		}
		if !strings.Contains(body, "Boris</a>") || !strings.Contains(body, c.link) {
			t.Errorf("%s: no table rows, or the next link forgets the form:\n%s", c.name, body)
		}
	}
	if !strings.Contains(list(mixed, ""), "append=compact") || !strings.Contains(list(plain, ""), "append=1&") && !strings.Contains(list(plain, ""), `append=1"`) {
		t.Error("the first page does not say which form it has")
	}
}

// Falsification: take Cells[0].Value as the title in rowText.
func TestCompactRows_TitleFromAnyCell(t *testing.T) {
	compact := []components.InboxRow{{Title: "x"}}
	page := renderList(t, statusResource([]resource.Row{
		{ID: "1", Cells: []resource.Cell{{Value: "a"}}, Compact: compact},
		{ID: "2", Href: "/x", Cells: []resource.Cell{{HTML: true, Value: `<a href="/y">Tom &amp; <b>Co</b></a>`}}},
		{ID: "3", Href: "/x", Cells: []resource.Cell{resource.ComponentCell(templ.Raw("<i>Part</i>"))}},
		{ID: "4", Href: "/x", Cells: []resource.Cell{{HTML: true, Value: "<img>"}, {Value: "second"}}},
		{ID: "row-5"},
	}, nil), "")
	_, list, _ := strings.Cut(page, `id="leads-compact">`)
	list, _, _ = strings.Cut(list, "</ul>")
	for _, want := range []string{"Tom &amp; Co", "Part", "second", "row-5"} {
		if !strings.Contains(list, "<strong>"+want+"</strong>") {
			t.Errorf("no row %q in:\n%s", want, list)
		}
	}
	if strings.Contains(list, `href=""`) {
		t.Errorf("a row without a page links to this one:\n%s", list)
	}
}

// Falsification: drop listSortLine from listRowsFragment, or list-sort from gp.css.
func TestList_SortsOnAPhone(t *testing.T) {
	for _, path := range []string{"", "/rows"} {
		body := renderList(t, statusResource(compactRows(), nil), path)
		_, line, _ := strings.Cut(body, `class="filter-group list-sort"`)
		line, _, _ = strings.Cut(line, "</div>")
		if strings.Count(line, `class="filter-chip active"`) != 1 || !strings.Contains(line, "dir=desc") || strings.Contains(line, "Status") {
			t.Errorf("%q: want one link per sortable column:\n%s", path, line)
		}
	}
	css := cssText(t, "css/gp.css")
	if !strings.Contains(css, ".list-sort{display:none}") || !strings.Contains(css, ".list-sort{display:flex") {
		t.Error("the sort line shows beside the header row, or never")
	}
	if strings.Contains(css, ".filter-group label:has(:checked){order") {
		t.Error("the chips are seen in another order than Tab reaches them")
	}
}

// TestFilterBar_PlainChipsWrapOnAPhone: the column and the lines that scroll are for the
// groups of a list. A bar of plain chips, such as the tabs of a record, stays a row.
//
// Falsification: take :has(>.filter-group) off the column, or let every chip keep its
// words on one line.
func TestFilterBar_PlainChipsWrapOnAPhone(t *testing.T) {
	css := cssText(t, "css/gp.css")
	_, phone, ok := strings.Cut(css, ".gp-compact+.crm-table-scroll{display:none}")
	phone, _, _ = strings.Cut(phone, "@media")
	if !ok || !strings.Contains(phone, "\t.filter-bar:has(>.filter-group):not(:has(>.filter-chip)){flex-flow:column;") || !strings.Contains(phone, "\t.filter-group .filter-chip{white-space:nowrap}") {
		t.Error("the groups of a list lost their lines")
	}
	for _, bad := range []string{"\t.filter-bar{flex-flow", "\t.filter-chip{", "\t.filter-caption{", "\t.filter-search{flex"} {
		if strings.Contains(phone, bad) {
			t.Errorf("%s reaches a bar of plain chips", strings.TrimSpace(bad))
		}
	}
	if !strings.Contains(phone, "\t.filter-bar>.filter-chip{position:relative;overflow-wrap:anywhere}") {
		t.Error("a long tab widens the page")
	}
}

// Falsification: call FilterNote after the fragment branch of makeListHandler.
func TestFilterNote(t *testing.T) {
	res := statusResource(nil, nil)
	res.FilterNote = func(context.Context, *http.Request) templ.Component { return templ.Raw("<i>note</i>") }
	for _, path := range []string{"", "/rows"} {
		body := renderList(t, res, path)
		bar, note, table := strings.Index(body, "filter-bar"), strings.Index(body, "<i>note</i>"), strings.Index(body, "crm-table-scroll")
		if bar < 0 || note < bar || table < note {
			t.Errorf("%q: filter bar %d, note %d, table %d: want this order", path, bar, note, table)
		}
	}
}

// Falsification: restore the bare submit input, or drop the branch without Target.
func TestFilterBar_SubmitButton(t *testing.T) {
	groups := []resource.FilterGroup{{Key: "status", Options: []resource.View{{Key: "new"}}}}
	for target, inNoscript := range map[string]bool{"#r": true, "": false} {
		body := renderControl(t, resource.FilterBar(resource.FilterBarOptions{BaseURL: "/report", Target: target, Groups: groups}))
		if strings.Count(body, `type="submit"`) != 1 || strings.Contains(body, "<input type=\"submit\"") || !strings.Contains(body, "Show") {
			t.Errorf("target %q: want one labelled submit button:\n%s", target, body)
		}
		if got := strings.Contains(body, "<noscript>"); got != inNoscript {
			t.Errorf("target %q: inside noscript = %v, want %v", target, got, inNoscript)
		}
	}
	if s := resource.RussianStrings(); s.ApplyFilters != "Показать" {
		t.Errorf("ApplyFilters = %q", s.ApplyFilters)
	}
}

// Falsification: give the header row of a stacked table a display again.
func TestStackedTable_HasNoHeaderRow(t *testing.T) {
	if css := cssText(t, "css/gp.css"); !strings.Contains(css, ".crm-table[data-stack]:not([data-stack=figures]) thead{display:none}") {
		t.Error("the header row stands above the cards as loose words")
	}
}
