package resource_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anatolykoptev/go-kit/admintable"
	"github.com/anatolykoptev/go-panel/resource"
)

func keysLikeResource(kinds map[string]resource.ColumnKind, rows []resource.Row) resource.Resource {
	return resource.Resource{
		Name: "leads", Title: "Leads", Icon: "*",
		Sort: admintable.Spec{
			Columns: []admintable.Column{
				{Key: "label", Label: "Label", SQLExpr: "label", Sortable: true},
				{Key: "prefix", Label: "Prefix", SQLExpr: "prefix"},
				{Key: "uses", Label: "Uses", SQLExpr: "uses", Align: "right"},
			},
			DefaultKey: "label", DefaultDir: admintable.Asc,
		},
		ColumnKinds: kinds,
		Lister: func(context.Context, resource.ListQuery) ([]resource.Row, int, error) {
			return rows, len(rows), nil
		},
	}
}

func oneRow(sub, title string) []resource.Row {
	return []resource.Row{{ID: "1", Cells: []resource.Cell{
		{Value: "Quarterly export recheck for the owner review probe", Sub: sub, Title: title},
		{Value: "demo_tPu"}, {Value: "58213"},
	}}}
}

// Falsification: drop colClass from the <th>/<td> in list.templ -> RED (no col-* class).
// Make columnKindAt return ColumnCompact for index 0 -> the primary assertion goes RED.
func TestColumnKinds_DefaultsFirstPrimaryRightNumericRestCompact(t *testing.T) {
	body := renderList(t, keysLikeResource(nil, oneRow("", "")), "")
	for _, want := range []string{
		`<th class="col-primary"`,
		`<th class="col-compact"`,
		`<th class="col-numeric"`,
		`<td class="col-primary"`,
		`<td class="col-compact"`,
		`<td class="col-numeric"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// Falsification: ignore Resource.ColumnKinds in columnKindAt -> RED.
func TestColumnKinds_DeclaredKindWinsOverDefault(t *testing.T) {
	body := renderList(t, keysLikeResource(map[string]resource.ColumnKind{
		"label":  resource.ColumnCompact,
		"prefix": resource.ColumnPrimary,
		"uses":   resource.ColumnActions,
	}, oneRow("", "")), "")
	if strings.Contains(body, `<th class="col-numeric"`) {
		t.Errorf("declared ColumnActions on Align=right column still rendered numeric")
	}
	for _, want := range []string{`<th class="col-actions"`, `<th class="col-primary"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// Falsification: delete validateColumnKinds(r) from Register -> no panic -> RED.
func TestColumnKinds_RegisterPanicsOnUnknownKeyOrKind(t *testing.T) {
	for name, kinds := range map[string]map[string]resource.ColumnKind{
		"unknown key":  {"nope": resource.ColumnPrimary},
		"unknown kind": {"label": resource.ColumnKind("wide")},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: Register did not panic", name)
				}
			}()
			renderList(t, keysLikeResource(kinds, nil), "")
		}()
	}
}

// Falsification: drop @cellSub from listRow -> RED; drop the title attr -> RED.
func TestCell_SubLineAndLongValueTooltip(t *testing.T) {
	body := renderList(t, keysLikeResource(nil, oneRow("Ada Approver", "")), "")
	if !strings.Contains(body, `<span class="cell-sub" title="Ada Approver">Ada Approver</span>`) {
		t.Errorf("secondary line not rendered under the primary cell")
	}
	if !strings.Contains(body, `title="Quarterly export recheck for the owner review probe"`) {
		t.Errorf("a value long enough to clip carries no tooltip")
	}
	if strings.Contains(body, `title="58213"`) {
		t.Errorf("a short value must not repeat itself as a tooltip")
	}
	body = renderList(t, keysLikeResource(nil, oneRow("", "custom tip")), "")
	if !strings.Contains(body, `title="custom tip"`) {
		t.Errorf("Cell.Title ignored")
	}
}

// Falsification: change the layouts in timeCellAt -> RED.
func TestTimeCell_CompactWithISOTitle(t *testing.T) {
	old := time.Date(2025, 12, 13, 2, 24, 5, 0, time.UTC)
	c := resource.TimeCell(old)
	if c.Value != "Dec 13, 2025" || c.Title != "2025-12-13T02:24:05Z" {
		t.Errorf("other-year cell = %+v", c)
	}
	now := time.Now().UTC()
	t0 := time.Date(now.Year(), 12, 13, 2, 24, 0, 0, time.UTC)
	if got := resource.TimeCell(t0).Value; got != "Dec 13, 02:24" {
		t.Errorf("same-year cell = %q, want %q", got, "Dec 13, 02:24")
	}
	if c := resource.TimeCell(time.Time{}); c != (resource.Cell{}) {
		t.Errorf("zero time = %+v, want empty cell", c)
	}
}

// A scrolling table wrapper must be keyboard-focusable and named, or a wide
// read-only list hides its off-screen columns from keyboard operators.
// Falsification: drop tabindex/role/aria-label from the wrapper in list.templ -> RED.
func TestListScrollRegion_FocusableAndNamed(t *testing.T) {
	body := renderList(t, keysLikeResource(nil, oneRow("", "")), "")
	if !strings.Contains(body, `<div class="crm-table-scroll" role="region" tabindex="0" aria-label="Leads">`) {
		t.Errorf("scroll wrapper is not a focusable named region")
	}
}

// The sizing rules are the fix itself: a revert of the CSS leaves the markup
// intact and the table broken, so assert the rules.
// Falsification: delete the .col-compact rule or its white-space:nowrap in
// shell/internal/assets/static/css/gp.css -> RED; delete min-width on .col-primary -> RED.
func TestColumnKinds_CSSSizing(t *testing.T) {
	rules := map[string]string{}
	for _, r := range styleRules(t) {
		for _, sel := range strings.Split(r.sel, ",") {
			rules[strings.TrimSpace(sel)] += r.body + ";"
		}
	}
	compact := rules[".crm-table .col-compact"]
	if decl(compact, "white-space") != "nowrap" || decl(compact, "width") != "1%" {
		t.Errorf(".col-compact = %q, want nowrap + width:1%%", compact)
	}
	if !strings.Contains(decl(rules[".crm-table .col-primary"], "min-width"), "--col-primary-min") {
		t.Errorf(".col-primary has no min-width from --col-primary-min")
	}
	if decl(rules[".crm-table .col-numeric"], "text-align") != "right" {
		t.Errorf(".col-numeric is not right-aligned")
	}
	// Tabular figures widen the hyphen too: a name with one shows a gap.
	if decl(rules[".crm-table td"], "font-variant-numeric") != "" {
		t.Errorf("every cell has tabular figures, want numeric columns only")
	}
	if decl(rules[".crm-table .col-numeric"], "font-variant-numeric") != "tabular-nums" {
		t.Errorf(".col-numeric has no tabular figures")
	}
	if decl(rules[".crm-table td.crm-table-empty"], "padding") != "2rem" {
		t.Errorf("empty-state padding loses to the generic .crm-table td rule")
	}
	if decl(rules[".crm-table .row-edit"], "color") != "var(--text-secondary)" {
		t.Errorf("Edit link colour is not scoped under .crm-table, the generic .crm-table a rule overrides it")
	}
	if decl(rules[".crm-table td.col-primary .cell-sub"], "white-space") != "normal" {
		t.Errorf("primary sub line must wrap, or one long sub line sets the column's minimum width")
	}
	if !strings.Contains(rules[".crm-table td.col-primary .cell-text"], "line-clamp:2") {
		t.Errorf("primary cell text is not clamped to two lines")
	}
}
