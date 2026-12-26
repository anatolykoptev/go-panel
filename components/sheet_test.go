package components_test

import (
	"strings"
	"testing"

	"github.com/anatolykoptev/go-panel/components"
)

// TestSheet_NativePopover: the browser opens, closes and names the sheet, so it works
// without a script.
//
// Falsification: drop popover="auto", or popovertarget from Pick or the close button.
func TestSheet_NativePopover(t *testing.T) {
	html := render(t, components.Sheet(components.SheetOpts{ID: "stage", Title: "Stage", Close: "Done", Stay: true, Attrs: map[string]any{"popover": "manual"}}))
	for _, want := range []string{`id="stage" popover="auto"`, `role="dialog" aria-label="Stage"`, "data-gp-stay", `popovertarget="stage" popovertargetaction="hide">Done</button>`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "manual") {
		t.Errorf("a caller replaced popover:\n%s", html)
	}
	html = render(t, components.Pick(components.PickOpts{Sheet: "stage", Label: "Stage", Value: "Won", Tone: components.ToneGreen}))
	for _, want := range []string{`type="button"`, `popovertarget="stage"`, `aria-label="Stage: Won"`, "tone-green"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
}

// TestActionList_OneKindPerItem: a POST with its token, a link, a sheet's opener or a
// disabled line that can do nothing.
//
// Falsification: render a.Post before a.Disabled -> a disabled choice can be posted.
func TestActionList_OneKindPerItem(t *testing.T) {
	post := &components.PostAction{URL: "/stage", Token: "tok", Fields: []components.HiddenField{{Name: "to", Value: "won"}}}
	one := func(a components.ActionItem) string {
		return render(t, components.ActionList("", []components.ActionItem{a}))
	}
	html := one(components.ActionItem{Label: "Won", Post: post, Current: true})
	for _, want := range []string{`action="/stage"`, `name="_csrf" value="tok"`, `name="to" value="won"`, `type="submit" aria-current="true"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if html := one(components.ActionItem{Label: "Live", Post: post, Href: "/x", Disabled: true, Detail: "after it is live"}); strings.Contains(html, "<form") || strings.Contains(html, "href") || !strings.Contains(html, "disabled") || !strings.Contains(html, "<small>after it is live</small>") {
		t.Errorf("a disabled item can act or does not say why:\n%s", html)
	}
	if html := one(components.ActionItem{Label: "Book", Href: "/book"}); !strings.Contains(html, `<a href="/book"`) || strings.Contains(html, "aria-current") {
		t.Errorf("a link item is wrong:\n%s", html)
	}
	if html := one(components.ActionItem{Label: "Date", Sheet: "date"}); !strings.Contains(html, `popovertarget="date"`) {
		t.Errorf("a sheet item opens nothing:\n%s", html)
	}
}

// TestQuickPicks_OnePress: every ready value is a button of one form, and a value
// that has to be typed opens its sheet without sending anything.
//
// Falsification: make the sheet's button a submit.
func TestQuickPicks_OnePress(t *testing.T) {
	html := render(t, components.QuickPicks(components.QuickPicksOpts{
		Title: "When to write again", Post: components.PostAction{URL: "/again", Token: "tok"}, Name: "at",
		Picks:    []components.QuickPick{{Label: "Tomorrow", Value: "1d"}, {Label: "Date", Sheet: "date"}, {Label: "3 days", Value: "3d", Current: true}},
		NoteName: "note", NoteLabel: "What was agreed",
	}))
	for _, want := range []string{
		`action="/again"`, `name="_csrf" value="tok"`, `aria-label="When to write again"`, `name="note" aria-label="What was agreed"`,
		`<button type="submit" name="at" value="1d">Tomorrow</button>`,
		`<button type="button" popovertarget="date">Date</button>`,
		`<button type="submit" name="at" value="3d" aria-current="true">3 days</button>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
}

// TestIconButton_HasAName: an icon says nothing to a screen reader, its button does.
//
// Falsification: drop aria-label, or aria-hidden from Icon.
func TestIconButton_HasAName(t *testing.T) {
	html := render(t, components.IconButton(components.IconButtonOpts{Icon: components.IconPhone, Label: "Call", Href: "tel:+15550100"}))
	for _, want := range []string{`href="tel:+15550100"`, `aria-label="Call"`, `aria-hidden="true"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if html := render(t, components.Icon("no-such-icon")); html != "" {
		t.Errorf("an unknown icon drew %q", html)
	}
	html = render(t, components.PostButton(components.PostButtonOpts{Label: "Settle", Post: components.PostAction{URL: "/settle", Token: "tok"}}))
	if !strings.Contains(html, `method="post" action="/settle"`) || !strings.Contains(html, `value="tok"`) || !strings.Contains(html, `type="submit"`) {
		t.Errorf("PostButton is not a form with its token:\n%s", html)
	}
}
