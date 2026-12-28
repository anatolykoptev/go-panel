package components_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

// The same controls must change delivery together. A single remaining popover
// can hide the work the user needs to refer to.
func TestSplitView_AsideViews(t *testing.T) {
	link := components.Quiet(components.QuietOpts{Href: "/edit", Label: "Edit", Attrs: components.OpenInSheet("edit", "/edit")})
	menu := components.ActionList("", []components.ActionItem{{Label: "Date", Sheet: "date"}})
	pick := components.Pick(components.PickOpts{Sheet: "actions", Label: "Stage", Value: "New"})
	quick := components.QuickPicks(components.QuickPicksOpts{Picks: []components.QuickPick{{Label: "When", Sheet: "date"}}})
	view := components.Sheet(components.SheetOpts{ID: "edit", Form: true, Title: "Edit", Close: "Back"})
	html := render(t, components.SplitView(components.SplitViewOpts{
		Main:  templ.Join(pick, quick, components.Quiet(components.QuietOpts{Label: "Actions", Sheet: "actions"})),
		Aside: templ.Join(link, menu), Open: true,
		AsideViews: templ.Join(components.Sheet(components.SheetOpts{ID: "actions", Title: "Actions"}), view),
	}))
	for _, bad := range []string{"<dialog", " popover", `role="dialog"`} {
		if strings.Contains(html, bad) {
			t.Errorf("split view still has %q", bad)
		}
	}
	for _, id := range []string{"date", "actions"} {
		if strings.Count(html, `aria-controls="`+id+`"`) != 2 {
			t.Errorf("missing a control for %s", id)
		}
	}
	aside, _, _ := strings.Cut(html, "</aside>")
	_, aside, _ = strings.Cut(aside, `id="gp-aside"`)
	// The opening request must sync on the pane so Back can cancel it without aborting a submit.
	for _, want := range []string{`href="/edit"`, `hx-get="/edit"`, `hx-sync="#edit:replace"`, `<section class="gp-sheet" id="edit"`, "data-gp-form", "data-gp-close", "data-gp-unsent", "data-gp-signed-out"} {
		if !strings.Contains(aside, want) {
			t.Errorf("missing %s in aside", want)
		}
	}
	if !strings.Contains(render(t, view), "<dialog") || !strings.Contains(render(t, pick), "popovertarget=") {
		t.Fatal("the split option affected a stand-alone component")
	}
}

// A caller's Attrs cannot replace or duplicate the target a split gives a sheet
// control, in any letter case, nor bring back the modal trigger. Controls that open
// no sheet keep every attribute the caller gave, and outside a split with side
// views the popover target stays.
//
// Falsification: drop the aside keys from actionAsideOwned or iconButtonAsideOwned.
func TestSplitView_AsideKeepsPaneTarget(t *testing.T) {
	clash := func() templ.Attributes {
		return templ.Attributes{
			"Aria-Controls": "other", "aria-controls": "mine", "DATA-GP-VIEW": "other", "data-gp-view": "no",
			"PopoverTarget": "other", "popovertarget": "mine", "data-keep": "k",
		}
	}
	split := func(main templ.Component, views bool) string {
		o := components.SplitViewOpts{Main: main, Aside: templ.Raw("A"), Open: true}
		if views {
			o.AsideViews = templ.Raw("V")
		}
		return strings.ToLower(render(t, components.SplitView(o)))
	}
	post := components.PostAction{URL: "/move", Token: "tok"}
	attrs := clash()
	for name, main := range map[string]templ.Component{
		"action": components.ActionList("", []components.ActionItem{{Label: "Date", Sheet: "pane", Attrs: attrs}}),
		"quiet":  components.Quiet(components.QuietOpts{Label: "Date", Sheet: "pane", Attrs: attrs}),
	} {
		html := split(main, true)
		for want, n := range map[string]int{`aria-controls="pane"`: 1, "data-gp-view": 1, "aria-controls=": 1, "popovertarget": 0, `data-keep="k"`: 1} {
			if got := strings.Count(html, want); got != n {
				t.Errorf("%s: %d of %s, want %d in:\n%s", name, got, want, n, html)
			}
		}
		if strings.Contains(html, `data-gp-view=`) {
			t.Errorf("%s: the view marker has a value:\n%s", name, html)
		}
		if !maps.Equal(attrs, clash()) {
			t.Fatalf("%s: caller map changed: %v", name, attrs)
		}
	}
	for name, main := range map[string]templ.Component{
		"action": components.ActionList("", []components.ActionItem{{Label: "Date", Sheet: "pane", Attrs: templ.Attributes{"data-keep": "k"}}}),
		"quiet":  components.Quiet(components.QuietOpts{Label: "Date", Sheet: "pane", Attrs: templ.Attributes{"data-keep": "k"}}),
	} {
		if html := split(main, false); !strings.Contains(html, `popovertarget="pane"`) || strings.Contains(html, "data-gp-view") || strings.Contains(html, "aria-controls") {
			t.Errorf("%s: without side views the sheet opens as a popover:\n%s", name, html)
		}
	}
	// A control that opens no sheet keeps the caller's own aria-controls.
	for name, main := range map[string]templ.Component{
		"action link":  components.ActionList("", []components.ActionItem{{Label: "Go", Href: "/go", Sheet: "pane", Attrs: templ.Attributes{"Aria-Controls": "menu"}}}),
		"action post":  components.ActionList("", []components.ActionItem{{Label: "Go", Post: &post, Sheet: "pane", Attrs: templ.Attributes{"Aria-Controls": "menu"}}}),
		"action plain": components.ActionList("", []components.ActionItem{{Label: "Go", Attrs: templ.Attributes{"Aria-Controls": "menu"}}}),
		"quiet link":   components.Quiet(components.QuietOpts{Label: "Go", Href: "/go", Sheet: "pane", Attrs: templ.Attributes{"Aria-Controls": "menu"}}),
		"quiet plain":  components.Quiet(components.QuietOpts{Label: "Go", Attrs: templ.Attributes{"Aria-Controls": "menu"}}),
	} {
		html := split(main, true)
		if !strings.Contains(html, `aria-controls="menu"`) || strings.Contains(html, "data-gp-view") || strings.Contains(html, `"pane"`) {
			t.Errorf("%s: the caller's attribute was lost or a pane target added:\n%s", name, html)
		}
	}
}

// TestSplitView_Panes: the panes come in reading order, each a named landmark. Open
// is what a phone goes by, and without an aside there is nothing to unfold.
//
// Falsification: drop `if o.Open`, or draw the aside without its nil check.
func TestSplitView_Panes(t *testing.T) {
	o := components.SplitViewOpts{
		List: templ.Raw("LIST"), Main: templ.Raw("MAIN"), Aside: templ.Raw("ASIDE"), Open: true,
		ListLabel: "Conversations", MainLabel: "Conversation", AsideLabel: "Customer",
	}
	html := render(t, components.SplitView(o))
	at := 0
	for _, want := range []string{"data-open", `aria-label="Conversations"`, "LIST", `id="gp-main" aria-label="Conversation"`, "MAIN", `id="gp-aside" aria-label="Customer"`, "ASIDE"} {
		i := strings.Index(html[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, html)
		}
		at += i
	}
	o.Open, o.Aside = false, nil
	html = render(t, components.SplitView(o))
	for _, bad := range []string{"data-open", "gp-split-aside", "gp-aside"} {
		if strings.Contains(html, bad) {
			t.Errorf("%q without an open item and an aside:\n%s", bad, html)
		}
	}
}

// TestPaneHead_LinksWithoutAScript: the way back, the folded aside and a fact in it
// are plain links.
//
// Falsification: drop the Fact link, or point Aside away from SplitAsideID.
func TestPaneHead_LinksWithoutAScript(t *testing.T) {
	html := render(t, components.PaneHead(components.PaneHeadOpts{
		Title: "Harbour Studio", Sub: "Dana", State: "waits 3 h", Late: true,
		Back: "/inbox", BackLabel: "Conversations", Aside: "Customer",
		Fact: components.TextLink{Label: "Room 5 to 14 January", Href: "#rooms"},
	}))
	for _, want := range []string{
		`<h2>Harbour Studio</h2>`, `<span>Dana,</span>`, `<span class="gp-late">waits 3 h</span>`,
		`href="/inbox" aria-label="Conversations"`, `class="gp-pane-aside" href="#gp-aside"`,
		`class="gp-pane-fact" href="#rooms"`, `Room 5 to 14 January`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	html = render(t, components.PaneHead(components.PaneHeadOpts{Title: "Harbour Studio", State: "answered"}))
	for _, bad := range []string{"<a", "gp-late", ","} {
		if strings.Contains(html, bad) {
			t.Errorf("%q in a head that has none of it:\n%s", bad, html)
		}
	}
}

// TestInboxList_Row: one line per fact, the open conversation marked for a screen
// reader too, and lateness said by the caller alone.
//
// Falsification: drop aria-current, or the KV around gp-late.
func TestInboxList_Row(t *testing.T) {
	html := render(t, components.InboxList("Conversations", []components.InboxRow{
		{Href: "/c/2", Title: "Second", Time: "3 h", TimeLabel: "waiting", Late: true, Preview: "Price?", Meta: "Chat", Current: true},
		{Href: "/c/1", Title: "First <b>", Time: "yesterday", Preview: "You: hello"},
	}))
	if strings.Index(html, "Second") > strings.Index(html, "First") {
		t.Error("the caller's order is not kept")
	}
	for want, n := range map[string]int{`aria-current="true"`: 1, "gp-late": 1, `<span class="gp-sr">waiting</span>`: 1, "<small>": 1, `class="gp-inbox-preview"`: 2, "First &lt;b&gt;": 1} {
		if got := strings.Count(html, want); got != n {
			t.Errorf("%d of %s, want %d in:\n%s", got, want, n, html)
		}
	}
}

// TestInboxList_Group: a heading stands over the row that names it, and over no other.
//
// Falsification: drop the Group branch from InboxRows.
func TestInboxList_Group(t *testing.T) {
	html := render(t, components.InboxList("Conversations", []components.InboxRow{{Title: "First"}, {Title: "Second", Group: "Older <2"}, {Title: "Third"}}))
	head := strings.Index(html, "<h3>Older &lt;2</h3>")
	if head < strings.Index(html, "First") || head > strings.Index(html, "Second") || strings.Count(html, "<h3>") != 1 {
		t.Errorf("the heading is not over its row alone:\n%s", html)
	}
}

// TestPaneItems_StateLine: a line with a tone names a state and gets its dot, a plain
// line gets none.
//
// Falsification: drop toneDot from PaneItems.
func TestPaneItems_StateLine(t *testing.T) {
	html := render(t, components.PaneItems([]components.PaneItem{{
		Title: "Room 5", Href: "/rooms/5",
		Lines:  []components.PaneLine{{Text: "14 December – 14 January"}, {Text: "Live, 19 days left", Tone: components.ToneGreen}},
		Beside: &components.RowAction{Label: "Renew", Href: "/rooms/5/renew"},
		Under:  &components.RowAction{Label: "Insert", Href: "/c/1"},
	}}))
	if n := strings.Count(html, "gp-dot"); n != 1 {
		t.Errorf("%d dots, want 1:\n%s", n, html)
	}
	at := 0
	for _, want := range []string{"Room 5", "Renew", "14 December – 14 January", "tone-green", "Live, 19 days left", "Insert"} {
		i := strings.Index(html[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, html)
		}
		at += i
	}
}

// TestPaneItems_StrongLine: only the line that asks for it stands out.
//
// Falsification: drop data-strong from PaneItems, or set it on every line.
func TestPaneItems_StrongLine(t *testing.T) {
	html := render(t, components.PaneItems([]components.PaneItem{{Title: "Room 5", Lines: []components.PaneLine{{Text: "A month, 240", Strong: true}, {Text: "Offered today"}}}}))
	if !strings.Contains(html, "<p data-strong> A month, 240</p>") || !strings.Contains(html, "<p> Offered today</p>") {
		t.Errorf("the strong line is not the one that asked:\n%s", html)
	}
}

// TestPaneActions_ShortWord: a phone's bar has room for one word, a wider screen
// shows the whole label; both are in the markup and the link has one name.
//
// Falsification: drop the short label, or the aria-label.
func TestPaneActions_ShortWord(t *testing.T) {
	html := render(t, components.PaneActions("Next steps", []components.PaneAction{
		{Label: "Book a room", Short: "Booking", Href: "/book", Icon: components.IconCalendar, Main: true},
		{Label: "Task", Href: "/task"},
	}))
	for _, want := range []string{`aria-label="Next steps"`, `href="/book"`, "Book a room", "<small>Booking</small>", "<small>Task</small>"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if n := strings.Count(html, "data-main"); n != 1 {
		t.Errorf("%d main steps, want 1", n)
	}
}

// TestQuiet_Forms: one look for a link, a POST with its token and a sheet's opener.
//
// Falsification: drop postFields from Quiet, or type="submit".
func TestQuiet_Forms(t *testing.T) {
	post := components.PostAction{URL: "/move", Token: "tok", Fields: []components.HiddenField{{Name: "to", Value: "won"}}}
	for name, c := range map[string]struct {
		o    components.QuietOpts
		want []string
		bad  string
	}{
		"link":  {components.QuietOpts{Label: "Write", Href: "/new", Sheet: "s"}, []string{`<a class="gp-quiet" href="/new"`}, "popovertarget"},
		"post":  {components.QuietOpts{Label: "Move", Post: &post, Sheet: "s"}, []string{`action="/move"`, `name="_csrf" value="tok"`, `name="to" value="won"`, `type="submit"`}, "popovertarget"},
		"sheet": {components.QuietOpts{Label: "Stage", Sheet: "s"}, []string{`type="button"`, `popovertarget="s"`}, "<form"},
	} {
		html := render(t, components.Quiet(c.o))
		for _, want := range c.want {
			if !strings.Contains(html, want) {
				t.Errorf("%s: missing %s in:\n%s", name, want, html)
			}
		}
		if strings.Contains(html, c.bad) {
			t.Errorf("%s: %s in:\n%s", name, c.bad, html)
		}
	}
}

// TestPaneBody_AnId: a refresh finds the scrolling part by its id and swaps what is in it.
//
// Falsification: drop the attributes from PaneBody, or blockOwned from its merge.
func TestPaneBody_AnId(t *testing.T) {
	if html := render(t, components.PaneBody()); !strings.Contains(html, `<div class="gp-pane-body">`) {
		t.Errorf("without attributes: %s", html)
	}
	if html := render(t, components.PaneBody(templ.Attributes{"id": "rows", "class": "x"})); !strings.Contains(html, `<div class="gp-pane-body" id="rows">`) {
		t.Errorf("with an id: %s", html)
	}
}
