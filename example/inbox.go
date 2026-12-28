package main

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
	"github.com/anatolykoptev/go-panel/render"
	"github.com/anatolykoptev/go-panel/resource"
)

const (
	inboxPath     = "/admin/inbox/"
	inboxSendPath = "/admin/inbox/send"
	inboxStage    = "Offer sent"
	inboxCompany  = "Harbour Pottery Studio"
	inboxCustomer = "Dana Reyes"
	inboxCall     = "tel:+15550100"
	inboxChat     = "Chat"
	inboxPortal   = "Portal"
	inboxEmail    = "Email"
	inboxWaits    = "waiting"
	inboxText     = "text"
	inboxOffer    = "offer" // the sheet of offers, and the form field an inserted one fills
	inboxAgent    = "Sam Lee"
	inboxTaskPath = "/admin/inbox/task/"
	inboxTaskSave = "/admin/inbox/task"
	inboxTaskID   = "task-form"
	inboxDo       = "do" // the sheet the forms open in
)

// inboxData is one render of the demo inbox: one conversation of a shared inbox
// over two channels, the state picked by the query.
type inboxData struct {
	Token string
	Open  bool
	// Side keeps the same tools in the customer pane.
	Side bool
	// Strip shows the question asked after a message has been sent, Failed a message
	// that did not leave.
	Strip, Failed bool
	// Pinned shows older questions over the thread.
	Pinned bool
	// Closed shows what stands in place of the composer when nobody can be written to.
	Closed bool
	// Channels shows channels that differ: one that cannot be used, one with a button
	// of its own, one written to in another program. To is the one asked for ("note" is
	// the note); without it the composer asks first.
	Channels bool
	To       string
}

func (d inboxData) post(url string) components.PostAction {
	return components.PostAction{URL: url, Token: d.Token}
}

func (d inboxData) asideViews() templ.Component {
	if d.Side {
		return inboxSheets(d)
	}
	return nil
}

// mountInbox mounts GET /admin/inbox/, the split view with its thread and composer.
// It is reachable by URL only, so the sidebar of every other screen stays as it is.
func mountInbox(p *resource.Panel) {
	p.MountPage(resource.PageSpec{
		Path: "inbox",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			show := q.Get("show")
			d := inboxData{
				Token: p.CSRFToken(r), Open: q.Get("c") != "", To: q.Get("to"),
				Side: show == "aside", Strip: show == "strip", Failed: show == "failed",
				Closed: show == "closed", Channels: show == "channels", Pinned: show == "pinned",
			}
			if err := p.RenderPage(w, r, "Inbox", "inbox", Inbox(d)); err != nil {
				slog.Error("render page", "path", r.URL.Path, "err", err)
			}
		},
	})
	// Every control of the demo posts here and comes back to the conversation.
	p.MountAction(resource.ActionSpec{
		Path: "inbox/send",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, inboxPath+"?c=1&show=strip", http.StatusSeeOther)
		},
	})
}

// inboxTask is one render of the form of a new task: a page of its own that also opens
// in a sheet over the conversation.
type inboxTask struct {
	Post              components.PostAction
	Title, Err, Notes string
}

// mountInboxTask mounts the form's page and its POST. For htmx both answer with the form
// alone, and a saved task leads back to the conversation.
func mountInboxTask(p *resource.Panel) {
	show := func(w http.ResponseWriter, r *http.Request, t inboxTask) {
		t.Post = components.PostAction{URL: inboxTaskSave, Token: p.CSRFToken(r), Target: "#" + inboxTaskID, Swap: "outerHTML"}
		var err error
		if render.IsHTMX(r) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			// A refused form is a 200 too: on the page of its own htmx swaps nothing else.
			err = InboxTask(t).Render(r.Context(), w)
		} else {
			err = p.RenderPage(w, r, "New task", "inbox", InboxTask(t))
		}
		if err != nil {
			slog.Error("render page", "path", r.URL.Path, "err", err)
		}
	}
	p.MountPage(resource.PageSpec{Path: "inbox/task", Handler: func(w http.ResponseWriter, r *http.Request) { show(w, r, inboxTask{}) }})
	p.MountAction(resource.ActionSpec{Path: "inbox/task", Handler: func(w http.ResponseWriter, r *http.Request) {
		t := inboxTask{Title: strings.TrimSpace(r.PostFormValue("title")), Notes: r.PostFormValue("notes")}
		if t.Title == "" {
			t.Err = "Say what has to be done."
			show(w, r, t)
			return
		}
		resource.AddFlash(r.Context(), components.Notice{Text: "The task is saved."})
		to := inboxPath + "?c=1"
		if render.IsHTMX(r) {
			w.Header().Set("HX-Redirect", to)
			return
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}})
}

func (t inboxTask) titleField() components.FieldOpts {
	return components.FieldOpts{ID: "task-title", Label: "What has to be done", Required: true, Error: t.Err}
}

func (t inboxTask) titleInput() components.InputOpts {
	f := t.titleField()
	o := components.InputOpts{ID: f.ID, Name: "title", Value: t.Title}
	if components.FieldInvalid(f) {
		o.Attrs = templ.Attributes{"aria-invalid": strconv.FormatBool(true), "aria-describedby": components.FieldDescribedBy(f)}
	}
	return o
}

// inboxPins are the questions further up; each leads to the line with the same ID.
func inboxPins(d inboxData) components.PinnedLinesOpts {
	o := components.PinnedLinesOpts{ID: "pins", Label: "Unanswered, above:"}
	if d.Pinned {
		o.Lines = []components.PinnedLine{{Author: inboxCustomer, Time: "25 Nov", Body: "We would like one more place for the holidays. Where?", Href: "#line-place"}}
		o.Rest = []components.PinnedLine{{Author: inboxCustomer, Time: "24 Nov", Body: "The invoice is paid. Please send the papers to this address.", Href: "#line-papers"}}
		o.More = "and 1 more"
	}
	return o
}

func inboxRows(d inboxData) []components.InboxRow {
	open := inboxPath + "?c=1"
	return []components.InboxRow{
		{Href: open, Title: inboxCompany, Time: "3 h", TimeLabel: inboxWaits, Late: true, Preview: "Could you send the price and the terms?", Meta: "Chat · " + inboxStage, Current: d.Open},
		{Href: open, Title: "Northside Stretch Club", Time: "2 h", TimeLabel: inboxWaits, Late: true, Preview: "We moved. How do we change the address?", Meta: "Portal · Live"},
		{Href: open, Title: "Corner Coffee", Time: "40 min", TimeLabel: inboxWaits, Preview: "We would like the first place in the breakfast guide", Meta: "Web form · Received"},
		{Href: open, Title: "Cipher Escape Rooms", Time: "10:20", Preview: "You: the contract is in your portal", Meta: "Email · In review"},
		{Href: open, Title: "Quiet Yoga", Time: "yesterday", Preview: "Thank you, that is all for now", Meta: "Portal · Live"},
	}
}

func inboxThread(d inboxData) components.Thread {
	lines := []components.ThreadLine{
		{Kind: components.LineDay, Body: "24 November"},
		{ID: "line-papers", Author: inboxCustomer, Via: inboxEmail, Title: "Closing papers", Body: "The invoice is paid. Please send the papers to this address.", Links: []components.TextLink{{Label: "Payment order 118.pdf", Href: "#"}}, Time: "11:05", DateTime: "2026-11-24T11:05"},
		{Kind: components.LineEvent, Body: "Payment recorded: 180", Href: "#"},
		{Kind: components.LineEvent, Body: "Live: Pottery classes, place 5, 14 December – 14 January", Href: "#"},
		{Kind: components.LineDay, Body: "25 November"},
		{ID: "line-place", Author: inboxCustomer, Via: inboxPortal, Body: "We would like one more place for the holidays. Where?", Time: "17:40"},
		{Side: components.SideOurs, Author: inboxAgent, Via: inboxPortal, Body: "The second place in Where to go with children is free. Families read it.", Time: "17:52", State: "Read"},
		{Side: components.SideNote, Author: inboxAgent, Via: "Note, not sent", Body: "They paid monthly in autumn.", Time: "17:55"},
		{Kind: components.LineEvent, Body: "Stage: Understood"},
		{Kind: components.LineDay, Body: "26 November"},
		{Author: inboxCustomer, Via: inboxChat, Body: "Agreed, from 12 January for a month.", Time: "11:28"},
		{Author: inboxCustomer, Via: inboxChat, Body: "Could you send the price and the terms?", Time: "11:29"},
	}
	answer := components.ThreadLine{Side: components.SideOurs, Author: inboxAgent, Via: inboxChat, Body: "Second place, 12 January to 11 February, 240 a month.", Time: "14:41"}
	switch {
	case d.Failed:
		answer.Failed, answer.State = true, "Not sent, the chat does not answer"
		answer.Actions = []components.RowAction{{Label: "Retry", Post: inboxAction(d)}, {Label: "Edit", Href: "#"}, {Label: "Delete", Post: inboxAction(d)}}
		lines = append(lines, answer)
	case d.Strip:
		lines = append(lines, answer, components.ThreadLine{
			Kind: components.LineEvent, Body: "Stage: " + inboxStage,
			Actions: []components.RowAction{{Label: "Undo", Post: inboxAction(d)}},
		})
	}
	return components.Thread{ID: "thread", Label: "Messages", Lines: lines, MoreHref: inboxPath + "?c=1", MoreLabel: "Show earlier"}
}

func inboxAction(d inboxData) *components.PostAction {
	p := d.post(inboxSendPath)
	return &p
}

func inboxComposer(d inboxData) components.Composer {
	c := components.Composer{
		ID: "composer",
		Message: components.ComposerForm{
			Post: components.PostAction{URL: inboxSendPath, Token: d.Token, Fields: []components.HiddenField{{Name: inboxOffer}}}, FieldID: "reply", Name: inboxText,
			Label: "Message", Placeholder: "Message to the customer", MaxLength: 2000, Submit: "Send",
		},
		Note:      &components.ComposerForm{Post: d.post(inboxSendPath), FieldID: "note", Name: inboxText, Label: "Note, not sent", Placeholder: "Only the team sees it", Submit: "Save note"},
		NoteLabel: "Internal note", ReplyLabel: "Back to reply",
		ToLabel: "To:", To: "Dana", ChannelName: "channel", ChannelsLabel: "Send through",
		Channels: []components.ComposerChannel{
			{Value: "portal", Label: inboxPortal, Disabled: true, Reason: "Portal opens when the customer has signed in once."},
			{Value: "chat", Label: inboxChat, Selected: true, Placeholder: "Reply in the chat"},
			{Value: "email", Label: inboxEmail, Letter: true, Placeholder: "Reply by email"},
		},
		Subject:   &components.ComposerSubject{Name: "subject", Label: "Subject", Value: "Re: Closing papers"},
		Tools:     components.Quiet(components.QuietOpts{Label: "Ready answers", Icon: components.IconReply, Sheet: "ready"}),
		Steps:     InboxSteps(),
		Start:     InboxStart(),
		MoreSheet: "more", MoreLabel: "More actions",
		Hint: "Enter sends", LetterHint: "Ctrl or Cmd + Enter sends",
	}
	if d.Channels {
		c.Channels = inboxChannels(d.To)
		c.ChannelsOpen, c.First, c.Noting = true, InboxFirst(), d.To == "note"
	}
	if d.Strip {
		c.Strip = components.QuickPicks(inboxDates(d, "When to write again, if there is no answer"))
	}
	return c
}

// inboxChannels are the channels of ?show=channels; to is the Value of the chosen one.
func inboxChannels(to string) []components.ComposerChannel {
	chs := []components.ComposerChannel{
		{Value: "portal", Label: inboxPortal, Blocked: "Dana has not signed in to the portal yet.", Way: &components.TextLink{Label: "Send an invitation", Href: "#"}},
		{Value: "chat", Label: inboxChat, Placeholder: "Reply in the chat", Submit: "Send to the chat"},
		{
			Value: "email", Label: inboxEmail, Letter: true, Placeholder: "Reply by email", Hint: "Opens your mail program with this text",
			Submit: "I have sent it", SubmitURL: inboxSendPath + "?written=1",
			Away: &components.ComposerAway{Label: "Open mail", Href: "mailto:dana@pottery.example?subject=Closing%20papers", TextParam: "body"},
		},
	}
	for i := range chs {
		chs[i].Selected = chs[i].Value == to
	}
	return chs
}

func inboxChoose(to string) string { return inboxPath + "?c=1&show=channels&to=" + to }

func inboxDates(d inboxData, title string) components.QuickPicksOpts {
	return components.QuickPicksOpts{
		Title: title, Post: d.post(inboxSendPath), Name: "at",
		Picks: []components.QuickPick{{Label: "Tomorrow", Value: "1d"}, {Label: "3 days", Value: "3d", Current: !d.Strip}, {Label: "Week", Value: "7d"}, {Label: "Date", Sheet: "pick-date"}, {Label: "None", Value: "none"}},
	}
}

func inboxStages(d inboxData) []components.ActionItem {
	return []components.ActionItem{
		{Label: "Received", Tone: components.ToneYellow, Post: inboxAction(d)},
		{Label: "Understood", Tone: components.ToneBlue, Post: inboxAction(d)},
		{Label: inboxStage, Tone: components.TonePurple, Current: true, Post: inboxAction(d)},
		{Label: "Live", Tone: components.ToneGreen, Disabled: true, Detail: "after it is on the site"},
		{Label: "Declined", Tone: components.ToneGray, Post: inboxAction(d)},
	}
}

func inboxOffers() []components.PaneItem {
	insert := func(label, text, code string) *components.RowAction {
		return &components.RowAction{Label: label, Href: inboxPath + "?c=1", Attrs: components.InsertText("reply", text, components.HiddenField{Name: inboxOffer, Value: code})}
	}
	return []components.PaneItem{
		{Title: "Place 2 in Where to go with children", Lines: []components.PaneLine{{Text: "12 January – 11 February, 240", Strong: true}, {Text: "Offered yesterday, 17:52"}}, Under: insert("Insert price and terms", "Second place, 12 January to 11 February, 240 a month.", "place-2")},
		{Title: "Place 2 in place of 5 in Pottery classes", Lines: []components.PaneLine{{Text: "15 January – 14 February, 310, now 180"}}, Under: insert("Insert in reply", "Place 2 in Pottery classes is 310 a month, now you pay 180.", "raise")},
	}
}

func inboxPeople() []components.Contact {
	return []components.Contact{
		{Name: inboxCustomer, Role: "owner", Links: []components.TextLink{{Label: "+1 555 0100", Href: inboxCall}, {Label: "dana@pottery.example", Href: "mailto:dana@pottery.example"}}},
		{Name: "Lee Park", Role: "accounts"},
	}
}
