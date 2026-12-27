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

// TestComposer_ChannelParts: a channel that cannot be used is chosen and says why in
// place of the field; one written to in another program has the way there as its main
// button and says apart that it is done.
//
// Falsification: drop Blocked from why -> the reason is not tied to its channel; drop
// SubmitURL -> what was written elsewhere is sent again; drop Way from channelBar, or
// Attrs from textLink -> the better way out is not there, or not in the sheet.
func TestComposer_ChannelParts(t *testing.T) {
	c := testComposer()
	c.ChannelName, c.ChannelsLabel, c.ChannelsOpen = "via", "Send through", true
	c.Channels = []components.ComposerChannel{
		{Value: "portal", Label: "Portal", Blocked: "Nobody has signed in.", Way: &components.TextLink{Label: "Invite", Href: "/invite"}},
		{Value: "chat", Label: "Chat", Selected: true, Submit: "Send to the chat"},
		{Value: "mail", Label: "Email", Submit: "Written", SubmitURL: "/written", Hint: "Opens your mail program.",
			Way:  &components.TextLink{Label: "Invite", Href: "/invite", Attrs: components.OpenInSheet("form", "/invite")},
			Away: &components.ComposerAway{Label: "Open mail", Href: "mailto:dana@example.com", TextParam: "body"}},
		{Value: "web", Label: "Web", Submit: "Written", Away: &components.ComposerAway{Label: "Open it", Href: "https://chat.example/dana", TextParam: "text"}},
	}
	html := render(t, components.ComposerView(c))
	for _, want := range []string{
		// Blocked: can be looked at, says why and what to do.
		`value="portal" aria-describedby="w-to-0-why"`, `data-gp-way="0" data-gp-blocked`,
		`<p class="gp-composer-blocked" id="w-to-0-why" data-gp-for="0">Nobody has signed in. <a href="/invite">Invite</a></p>`,
		// A button of its own, in force or not.
		`value="chat" checked`, `data-variant="primary"><span>Send to the chat</span>`,
		// Written elsewhere: the link is the main button and the form goes to another address.
		`<small data-gp-for="2">Opens your mail program. <a href="/invite" data-gp-opens="form" hx-get="/invite"`, `data-variant="secondary" formaction="/written"><span>Written</span>`,
		`href="mailto:dana@example.com" data-gp-carry="reply" data-gp-param="body"><span>Open mail</span>`,
		`href="https://chat.example/dana" data-gp-carry="reply" data-gp-param="text" rel="noopener" target="_blank"><span>Open it</span>`,
		`<div class="gp-composer-to" data-open>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	for _, bad := range []string{"popover", "data-gp-chosen", "gp-composer-first"} {
		if strings.Contains(html, bad) {
			t.Errorf("%s with the channels in their row:\n%s", bad, html)
		}
	}
}

// TestComposer_First: until a channel is chosen none is in force, and the note is one
// more choice; a channel asked for on the server is in force at once.
//
// Falsification: drop `if c.First != nil` from chosen -> the first channel is taken
// for the person; make the note a checkbox -> it does not take the choice's place.
func TestComposer_First(t *testing.T) {
	c := testComposer()
	c.ChannelName, c.First = "via", templ.Raw("CHOOSE")
	c.Channels = []components.ComposerChannel{{Value: "chat", Label: "Chat"}, {Value: "mail", Label: "Email"}}
	c.Note = &components.ComposerForm{Post: components.PostAction{URL: "/note"}, FieldID: "note", Name: "text", Label: "Note", Submit: "Save"}
	html := render(t, components.ComposerView(c))
	if strings.Contains(html, " checked") {
		t.Errorf("a channel is chosen for the person:\n%s", html)
	}
	for _, want := range []string{`<div class="gp-composer-first">CHOOSE</div>`, `data-gp-note type="radio"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	c.Channels[1].Selected = true
	if html = render(t, components.ComposerView(c)); !strings.Contains(html, `value="mail" checked`) {
		t.Errorf("the channel asked for is not in force:\n%s", html)
	}
	c.Channels[1].Selected, c.Noting = false, true
	if html = render(t, components.ComposerView(c)); !strings.Contains(html, `name="via" value="" checked`) {
		t.Errorf("the note asked for is not in force:\n%s", html)
	}
	if a := components.ChooseChannel("w", 1); a["data-gp-check"] != "w-to-1" {
		t.Errorf("ChooseChannel = %v, want the id of the second channel", a)
	}
}

// TestComposer_ChannelDefaults: what a caller leaves out draws nothing that misleads.
//
// Falsification: take the first channel in back whatever it is; test Submit alone in
// own; put the bars of the channels before the button of the form; take chosen for
// back in chosenText.
func TestComposer_ChannelDefaults(t *testing.T) {
	c := testComposer()
	c.ID, c.ChannelName = "w", "via"
	c.Channels = []components.ComposerChannel{
		{Value: "portal", Label: "Portal", Blocked: "Nobody has signed in."},
		{Value: "chat", Label: "Chat"},
		{Value: "mail", Label: "Email", Away: &components.ComposerAway{Label: "Open mail", Href: "mailto:dana@example.com"}},
	}
	html := render(t, components.ComposerView(c))
	if !strings.Contains(html, `value="chat" checked`) {
		t.Errorf("a blocked channel is in force while another can be written to:\n%s", html)
	}
	if !strings.Contains(html, `data-gp-for="2" href="mailto:dana@example.com"><span>Open mail</span>`) {
		t.Errorf("a way out without Submit or TextParam is not a plain link:\n%s", html)
	}
	two := c
	two.Channels = append([]components.ComposerChannel{{Value: "app", Label: "App", Blocked: "Not installed."}}, c.Channels...)
	if html = render(t, components.ComposerView(two)); !strings.Contains(html, `value="chat" checked`) {
		t.Errorf("the second blocked channel is in force:\n%s", html)
	}
	c.Channels[1].Submit = "Send to the chat"
	c.First = templ.Raw("CHOOSE")
	html = render(t, components.ComposerView(c))
	if own, form := strings.Index(html, "Send to the chat"), strings.Index(html, `aria-label="`+c.Message.Submit+`"`); own < form || form < 0 {
		t.Errorf("Enter without a script presses the button of a channel (%d, form %d)", own, form)
	}
	if !strings.Contains(html, `popovertarget="w-channels"`) {
		t.Errorf("a phone cannot change the channel after First:\n%s", html)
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
	_, note, _ := strings.Cut(html, `<form id="w-note"`)
	for _, want := range []string{`action="/note"`, "data-note", `id="note"`, `name="_csrf"`} {
		if !strings.Contains(note, want) {
			t.Errorf("the note's form lacks %s:\n%s", want, note)
		}
	}
	if strings.Contains(note, "/send") {
		t.Errorf("the note's form can send:\n%s", note)
	}
}

// TestComposer_SlotsStandAlone: the strip, the steps, the tools and the start come and go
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
		{"START", func(c *components.Composer) { c.Start = templ.Raw("START") }},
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
	for _, want := range []string{"STRIP", "STEPS", "TOOLS", "START", "<textarea"} {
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
