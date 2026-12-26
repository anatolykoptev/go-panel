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

	more := renderList(t, statusResource(compactRows(), nil), "/rows?append=1")
	if !strings.HasPrefix(strings.TrimSpace(more), "<tr") || !strings.Contains(more, `<ul hx-swap-oob="beforeend:#leads-compact&gt;ul">`) || strings.Count(more, "<li") != 3 {
		t.Errorf("load more does not extend the compact list:\n%s", more)
	}

	plain := compactRows()[1:]
	if strings.Contains(renderList(t, statusResource(plain, nil), ""), "gp-compact") {
		t.Error("a list without Compact lost its cards")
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
	if css := cssText(t, "css/gp.css"); !strings.Contains(css, ".crm-table[data-stack=cards] thead{display:none}") {
		t.Error("the header row stands above the cards as loose words")
	}
}
