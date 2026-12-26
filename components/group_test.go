package components_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

func renderGroupWithChild(t *testing.T, title, subtitle string, child templ.Component) string {
	t.Helper()
	ctx := templ.WithChildren(context.Background(), child)
	var buf bytes.Buffer
	if err := components.Group(title, subtitle).Render(ctx, &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

// TestGroup_TitleAndSubtitle — the Group is the one container and its title is
// the sentence-style heading; the subtitle is one muted line that renders only
// when present.
//
// Mutation: drop the `<h3 class="group-title">{ title }</h3>` block in
// group.templ → RED.
func TestGroup_TitleAndSubtitle(t *testing.T) {
	html := renderGroupWithChild(t, "Read most", "Pages read more than once", templ.NopComponent)
	for _, want := range []string{
		`class="group"`, `<h3 class="group-title">Read most</h3>`,
		`<p class="group-subtitle">Pages read more than once</p>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
}

// Mutation: drop the `if subtitle != ""` guard in group.templ → RED.
func TestGroup_EmptySubtitleRendersNoElement(t *testing.T) {
	html := renderGroupWithChild(t, "Read most", "", templ.NopComponent)
	if strings.Contains(html, "group-subtitle") {
		t.Errorf("empty subtitle rendered a .group-subtitle element:\n%s", html)
	}
	if !strings.Contains(html, "group-title") {
		t.Errorf("title vanished with the subtitle:\n%s", html)
	}
}

// TestGroup_ChildrenRenderInside — the container is meaningless if the slotted
// content escapes it.
//
// Mutation: drop the `{ children... }` line in group.templ → RED.
func TestGroup_ChildrenRenderInside(t *testing.T) {
	html := renderGroupWithChild(t, "G", "", components.ListRowView(components.ListRow{Title: "inside"}))
	if !strings.Contains(html, "inside") {
		t.Errorf("child did not render:\n%s", html)
	}
	if strings.Index(html, `class="group"`) > strings.Index(html, "inside") {
		t.Errorf("child rendered before the group opens:\n%s", html)
	}
}

func TestListRow_TitleOnly(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{Title: "BMW DME Unlock"}))
	if !strings.Contains(html, `<span class="list-title">BMW DME Unlock</span>`) {
		t.Errorf("title missing:\n%s", html)
	}
	for _, absent := range []string{"list-row-secondary", "list-row-value", "list-row-action"} {
		if strings.Contains(html, absent) {
			t.Errorf("%s rendered for a title-only row:\n%s", absent, html)
		}
	}
}

// Mutation: drop the `if r.Secondary != ""` guard (or the secondary div) in
// group.templ → RED.
func TestListRow_WithSecondaryAndValue(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{
		Title: "Anna Belova", Secondary: "Coffee shop", Value: "1 h ago",
	}))
	if !strings.Contains(html, `<div class="list-row-secondary">Coffee shop</div>`) {
		t.Errorf("secondary line missing:\n%s", html)
	}
	if !strings.Contains(html, `<div class="list-row-value">1 h ago`) {
		t.Errorf("trailing value missing:\n%s", html)
	}
}

// Mutation: drop the `<a class="list-title"` branch in group.templ (always
// render the span) → RED.
func TestListRow_HrefMakesTitleALink(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{Title: "Reviews", Href: "/admin/pages/7"}))
	if !strings.Contains(html, `<a class="list-title" href="/admin/pages/7">Reviews</a>`) {
		t.Errorf("linked title missing:\n%s", html)
	}
}

// Mutation: swap the Action/Value precedence in group.templ (render the value
// branch first) → RED.
func TestListRow_ActionWinsOverValue(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{
		Title: "t", Value: "42",
		Action: &components.RowAction{Label: "Open", Variant: components.VariantGhost, Href: "/x"},
	}))
	if !strings.Contains(html, `list-row-action`) || !strings.Contains(html, `>Open</a>`) {
		t.Errorf("action missing:\n%s", html)
	}
	if strings.Contains(html, "list-row-value") {
		t.Errorf("value rendered beside an action — the row must carry one trailing thing:\n%s", html)
	}
}

// Mutation: drop the POST form branch in group.templ (always render the link)
// → RED.
func TestListRow_PostActionIsRealForm(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{
		Title: "t",
		Action: &components.RowAction{
			Label: "Answer", Variant: components.VariantPrimary,
			Post: &components.PostAction{URL: "/admin/answer", Token: "tok"},
		},
	}))
	for _, want := range []string{
		`<form method="post" action="/admin/answer"`, `hx-target="closest .list-row"`,
		`<input type="hidden" name="_csrf" value="tok">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
}

// Mutation: render Title (or Secondary/Value) through templ.Raw in
// group.templ → RED.
func TestListRow_EscapesEveryField(t *testing.T) {
	html := render(t, components.ListRowView(components.ListRow{
		Title: xss, Secondary: xss, Value: xss,
	}))
	mustNotContainRaw(t, html)
	if n := strings.Count(html, "&lt;script&gt;"); n < 3 {
		t.Errorf("want all 3 fields escaped, found %d:\n%s", n, html)
	}
}

func TestListRows_RoleAndID(t *testing.T) {
	html := render(t, components.ListRows([]components.ListRow{
		{ID: "lr-1", Title: "a"}, {Title: "b"},
	}))
	if !strings.Contains(html, `class="list-rows" role="list"`) {
		t.Errorf("list wrapper missing:\n%s", html)
	}
	if !strings.Contains(html, `id="lr-1"`) {
		t.Errorf("row id missing:\n%s", html)
	}
	if n := strings.Count(html, `role="listitem"`); n != 2 {
		t.Errorf("want 2 rows, found %d:\n%s", n, html)
	}
}

// Mutation: in group.templ make the Href+Action branch skip the chevron again
// (drop the `@rowChevronLink(r.Href)` inside .list-row-action) → RED.
// Mutation: render the chevron as a bare `@rowChevron()` (no anchor) → RED on
// the list-row-chevron-link assertions.
func TestListRow_ChevronIsATappableAnchor(t *testing.T) {
	// Href+Action: the chevron cue survives next to the control, after it,
	// and points at the row Href.
	withAction := render(t, components.ListRowView(components.ListRow{
		Title: "t", Href: "/admin/x/1",
		Action: &components.RowAction{Label: "Open", Variant: components.VariantGhost, Href: "/edit"},
	}))
	if !strings.Contains(withAction, `class="list-row-chevron"`) {
		t.Errorf("Href+Action row has no chevron:\n%s", withAction)
	}
	if !strings.Contains(withAction, `<a class="list-row-chevron-link" href="/admin/x/1" aria-hidden="true" tabindex="-1">`) {
		t.Errorf("chevron anchor missing or not pointing at the row Href:\n%s", withAction)
	}
	if strings.Index(withAction, "list-row-chevron-link") < strings.Index(withAction, `>Open</a>`) {
		t.Errorf("chevron must sit after the action control:\n%s", withAction)
	}

	// Href+Value: same anchor inside the value cell.
	withValue := render(t, components.ListRowView(components.ListRow{Title: "t", Href: "/admin/x/2", Value: "3"}))
	if !strings.Contains(withValue, `<a class="list-row-chevron-link" href="/admin/x/2" aria-hidden="true" tabindex="-1">`) {
		t.Errorf("Href+Value row chevron anchor missing:\n%s", withValue)
	}

	// Href only: anchor present even without a value or an action.
	hrefOnly := render(t, components.ListRowView(components.ListRow{Title: "t", Href: "/admin/x/3"}))
	if !strings.Contains(hrefOnly, `<a class="list-row-chevron-link" href="/admin/x/3" aria-hidden="true" tabindex="-1">`) {
		t.Errorf("Href-only row chevron anchor missing:\n%s", hrefOnly)
	}

	// No Href: no chevron, no anchor, even with a value or an action.
	plain := render(t, components.ListRowView(components.ListRow{Title: "t", Value: "3"}))
	for _, absent := range []string{"list-row-chevron", "list-row-chevron-link"} {
		if strings.Contains(plain, absent) {
			t.Errorf("unlinked row rendered %s:\n%s", absent, plain)
		}
	}
	plainAction := render(t, components.ListRowView(components.ListRow{
		Title:  "t",
		Action: &components.RowAction{Label: "Open", Variant: components.VariantGhost, Href: "/edit"},
	}))
	for _, absent := range []string{"list-row-chevron", "list-row-chevron-link"} {
		if strings.Contains(plainAction, absent) {
			t.Errorf("unlinked action row rendered %s:\n%s", absent, plainAction)
		}
	}
}

// Mutation: drop the `@rowChevron()` call in group.templ → RED.
func TestListRow_ChevronOnlyOnLinkedRows(t *testing.T) {
	linked := render(t, components.ListRowView(components.ListRow{Title: "a", Href: "/x", Value: "3"}))
	if !strings.Contains(linked, `class="list-row-chevron"`) {
		t.Errorf("linked row has no chevron:\n%s", linked)
	}
	linkedNoValue := render(t, components.ListRowView(components.ListRow{Title: "a", Href: "/x"}))
	if !strings.Contains(linkedNoValue, `class="list-row-chevron"`) {
		t.Errorf("linked row without a value has no chevron:\n%s", linkedNoValue)
	}
	plain := render(t, components.ListRowView(components.ListRow{Title: "a", Value: "3"}))
	if strings.Contains(plain, "list-row-chevron") {
		t.Errorf("unlinked row rendered a chevron:\n%s", plain)
	}
}

// Falsification: drop the link from ActionGroup, or draw it outside the title's row.
func TestActionGroup(t *testing.T) {
	var b strings.Builder
	action := components.RowAction{Label: "Report", Href: "/report", Variant: components.VariantSecondary}
	if err := components.ActionGroup("Results", "today", action).Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	_, head, found := strings.Cut(got, `class="group-head"`)
	if !found {
		t.Fatalf("no title row in %s", got)
	}
	for _, want := range []string{">Results</h3>", ">today</p>", `href="/report"`, ">Report</a></div>"} {
		if !strings.Contains(head, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}
