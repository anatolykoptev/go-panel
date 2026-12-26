package components_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/anatolykoptev/go-panel/components"
)

func testComposer() components.Composer {
	return components.Composer{
		ID: "w",
		Message: components.ComposerForm{Post: components.PostAction{URL: "/send", Token: "tok", Fields: []components.HiddenField{{Name: "offer"}}},
			FieldID: "reply", Name: "text", Label: "Message", Placeholder: "Write", MaxLength: 2000, Submit: "Send"},
	}
}

// TestComposer_PlainForm: without any slot it is a labelled field and its button in
// one POST form, which is all it needs where no script runs.
//
// Falsification: drop postFields, the label or type="submit" from composerForm; draw
// an empty slot's box.
func TestComposer_PlainForm(t *testing.T) {
	html := render(t, components.ComposerView(testComposer()))
	for _, want := range []string{
		`<form id="w-message" method="post" action="/send"`, `name="_csrf" value="tok"`, `name="offer" value=""`,
		`<textarea id="reply" name="text"`, `aria-label="Message"`, `placeholder="Write"`, `maxlength="2000"`, "required",
		`type="submit"`, `aria-label="Send"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	for _, bad := range []string{"gp-composer-to", "gp-composer-strip", "gp-composer-steps", "gp-composer-subject", "data-note", "popover", "<fieldset"} {
		if strings.Contains(html, bad) {
			t.Errorf("%s without its slot:\n%s", bad, html)
		}
	}
}

// TestComposer_KeepsWhatWasTyped: a failed send comes back with the text and says so.
//
// Falsification: drop Value or the role from composerForm.
func TestComposer_KeepsWhatWasTyped(t *testing.T) {
	c := testComposer()
	c.Message.Value, c.Message.Error = "</textarea><b>draft", "Not sent"
	html := render(t, components.ComposerView(c))
	for _, want := range []string{`&lt;/textarea&gt;&lt;b&gt;draft</textarea>`, `role="alert">Not sent</p>`, `aria-invalid="true"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
}

// TestComposer_Channels: a disabled channel is never the one in force, says why, and
// the field speaks for the channel that is.
//
// Falsification: drop `if ch.Disabled` from chosen -> the message would leave by a
// channel that is off; drop why -> the reason is not tied to it.
func TestComposer_Channels(t *testing.T) {
	c := testComposer()
	c.ChannelName, c.ChannelsLabel, c.ToLabel, c.To = "via", "Send through", "To:", "Dana"
	c.Channels = []components.ComposerChannel{
		{Value: "portal", Label: "Portal", Selected: true, Disabled: true, Reason: "Nobody has signed in."},
		{Value: "chat", Label: "Chat", Placeholder: "Reply in the chat"},
		{Value: "mail", Label: "Email", Letter: true},
	}
	html := render(t, components.ComposerView(c))
	for _, want := range []string{
		`form="w-message" name="via" value="chat" checked`, `value="portal" disabled aria-describedby="w-to-0-why"`,
		`<p class="gp-composer-why" id="w-to-0-why">Nobody has signed in.</p>`,
		`placeholder="Reply in the chat"`, `<span>Dana · Chat</span>`, `<legend>Send through</legend>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if n := strings.Count(html, " checked"); n != 1 {
		t.Errorf("%d channels in force, want 1", n)
	}
	if n := strings.Count(html, "data-gp-letter"); n != 1 {
		t.Errorf("%d letter channels, want 1", n)
	}
}

// TestComposer_NoteIsAnotherForm: a note has a form, a field and an address of its
// own. No switch stands between a note and the customer.
//
// Falsification: post the note through c.Message.Post.
func TestComposer_NoteIsAnotherForm(t *testing.T) {
	c := testComposer()
	c.Note = &components.ComposerForm{Post: components.PostAction{URL: "/note", Token: "tok"}, FieldID: "note", Name: "text", Label: "Note, not sent", Submit: "Save"}
	c.NoteLabel = "Note"
	html := render(t, components.ComposerView(c))
	if n := strings.Count(html, "<form"); n != 2 {
		t.Fatalf("%d forms, want 2:\n%s", n, html)
	}
	note := html[strings.Index(html, `<form id="w-note"`):]
	for _, want := range []string{`action="/note"`, "data-note", `id="note"`, `name="_csrf"`} {
		if !strings.Contains(note, want) {
			t.Errorf("the note's form lacks %s:\n%s", want, note)
		}
	}
	if strings.Contains(note, "/send") {
		t.Errorf("the note's form can send:\n%s", note)
	}
}

// TestComposer_SlotsStandAlone: the strip, the steps and the tools come and go
// without one another, always in that order over the field.
//
// Falsification: nest one slot in the condition of another.
func TestComposer_SlotsStandAlone(t *testing.T) {
	set := []struct {
		name string
		put  func(*components.Composer)
	}{
		{"STRIP", func(c *components.Composer) { c.Strip = templ.Raw("STRIP") }},
		{"STEPS", func(c *components.Composer) { c.Steps = templ.Raw("STEPS") }},
		{"TOOLS", func(c *components.Composer) { c.Tools = templ.Raw("TOOLS") }},
	}
	all := testComposer()
	for _, s := range set {
		one := testComposer()
		s.put(&one)
		s.put(&all)
		html := render(t, components.ComposerView(one))
		for _, o := range set {
			if strings.Contains(html, o.name) != (o.name == s.name) {
				t.Errorf("with %s alone, %s is wrong:\n%s", s.name, o.name, html)
			}
		}
	}
	html := render(t, components.ComposerView(all))
	at := 0
	for _, want := range []string{"STRIP", "STEPS", "TOOLS", "<textarea"} {
		i := strings.Index(html[at:], want)
		if i < 0 {
			t.Fatalf("%s is missing or out of order in:\n%s", want, html)
		}
		at += i
	}
}

// TestInsertText_NeverSends: a ready text is attributes for a control, with the text
// and the hidden values it brings, and nothing that submits.
//
// Falsification: add type=submit or an hx-post to InsertText.
func TestInsertText_NeverSends(t *testing.T) {
	a := components.InsertText("reply", "Hello & welcome", components.HiddenField{Name: "offer", Value: "a=1&b"})
	html := render(t, components.Quiet(components.QuietOpts{Label: "Insert", Href: "/c/1?insert=7", Attrs: a}))
	for _, want := range []string{`href="/c/1?insert=7"`, `data-gp-insert="reply"`, `data-gp-text="Hello &amp; welcome"`, `data-gp-with="offer=a%3D1%26b"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	for _, bad := range []string{"submit", "hx-", "<form"} {
		if strings.Contains(html, bad) {
			t.Errorf("%s in an insert control:\n%s", bad, html)
		}
	}
	if _, ok := components.InsertText("reply", "x")["data-gp-with"]; ok {
		t.Error("data-gp-with without values")
	}
}
