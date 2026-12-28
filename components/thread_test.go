package components_test

import (
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/anatolykoptev/go-panel/components"
)

func threadHTML(t *testing.T, lines ...components.ThreadLine) string {
	t.Helper()
	return render(t, components.ThreadView(components.Thread{ID: "lines", Label: "Messages", Lines: lines}))
}

// TestThread_Sides: whose message it is decides the side, and a note is a third
// thing, never one of ours.
//
// Falsification: return "ours" for SideNote in sideName -> the note looks sent.
func TestThread_Sides(t *testing.T) {
	html := threadHTML(t,
		components.ThreadLine{Body: "question"},
		components.ThreadLine{Side: components.SideOurs, Body: "answer"},
		components.ThreadLine{Side: components.SideNote, Body: "aside", Via: "Not sent"},
	)
	at := 0
	for _, want := range []string{`data-side="theirs"`, "question", `data-side="ours"`, "answer", `data-side="note"`, "Not sent", "aside"} {
		i := strings.Index(html[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, html)
		}
		at += i
	}
}

// TestThread_AuthorOncePerRun: the author and the channel head a run. Another
// author, side or channel, a day or an event starts a new one.
//
// Falsification: drop a comparison from sameRun -> one heading is lost; render the
// heading without `if l.first` -> every line repeats it.
func TestThread_AuthorOncePerRun(t *testing.T) {
	dana := components.ThreadLine{Author: "Dana", Via: "Chat", Body: "x"}
	mail, lee, ours := dana, dana, dana
	mail.Via, lee.Author, ours.Side = "Email", "Lee", components.SideOurs
	doubt := dana
	doubt.Warn = "Not confirmed"
	for name, c := range map[string]struct {
		lines []components.ThreadLine
		heads int
	}{
		"one run":         {[]components.ThreadLine{dana, dana, dana}, 1},
		"another channel": {[]components.ThreadLine{dana, mail}, 2},
		"another author":  {[]components.ThreadLine{dana, lee}, 2},
		"another side":    {[]components.ThreadLine{dana, ours}, 2},
		"a warning":       {[]components.ThreadLine{dana, doubt}, 2},
		"a day between":   {[]components.ThreadLine{dana, {Kind: components.LineDay, Body: "Today"}, dana}, 2},
		"an event":        {[]components.ThreadLine{dana, {Kind: components.LineEvent, Body: "Paid"}, dana}, 2},
	} {
		html := threadHTML(t, c.lines...)
		if got := strings.Count(html, `class="gp-line-by"`); got != c.heads {
			t.Errorf("%s: %d headings, want %d", name, got, c.heads)
		}
		if a, b := strings.Count(html, "data-first"), strings.Count(html, "data-last"); a != c.heads || b != c.heads {
			t.Errorf("%s: %d first and %d last lines, want %d of each", name, a, b, c.heads)
		}
	}
	if html := threadHTML(t, doubt); !strings.Contains(html, `<span>Chat</span> <em>Not confirmed</em></p>`) {
		t.Errorf("the warning does not follow the author and the channel:\n%s", html)
	}
	// A screen reader still hears who speaks on every line of a run.
	if html := threadHTML(t, dana, dana); !strings.Contains(html, `<span class="gp-sr">Dana</span>`) {
		t.Errorf("the second line of a run has no author for a screen reader:\n%s", html)
	}
}

// TestThread_SaysWhoseItIs: colour and place are not the only signs of a side. Every
// line says it in words, also inside a run and without an author or a channel.
//
// Falsification: render the words only on the first line of a run, or drop l.Labels.
func TestThread_SaysWhoseItIs(t *testing.T) {
	lines := []components.ThreadLine{{Body: "a"}, {Body: "b"}, {Side: components.SideOurs, Body: "c"}, {Side: components.SideNote, Body: "d"}, {Side: components.SideNote, Body: "e"}}
	html := threadHTML(t, lines...)
	for word, n := range map[string]int{"Received": 2, "Sent": 1, "Internal note": 2} {
		if got := strings.Count(html, `<span class="gp-sr">`+word+`</span>`); got != n {
			t.Errorf("%q stands on %d lines, want %d:\n%s", word, got, n, html)
		}
	}
	html = render(t, components.ThreadView(components.Thread{Lines: lines, Labels: components.ThreadLabels{Theirs: "Recibido", Ours: "Enviado", Note: "Nota"}}))
	if strings.Count(html, ">Recibido<") != 2 || strings.Count(html, ">Enviado<") != 1 || strings.Count(html, ">Nota<") != 2 || strings.Contains(html, "Sent") {
		t.Errorf("the words are not the caller's:\n%s", html)
	}
}

// TestThread_StateAndActions: the word under a message, a failed message and what can
// be done about it.
//
// Falsification: drop data-failed or lineActions from threadLineView.
func TestThread_StateAndActions(t *testing.T) {
	post := components.PostAction{URL: "/retry", Token: "tok"}
	html := threadHTML(t,
		components.ThreadLine{Side: components.SideOurs, Body: "one", State: "Read"},
		components.ThreadLine{Side: components.SideOurs, Body: "two", State: "Not sent", Failed: true, Actions: []components.RowAction{{Label: "Retry", Post: &post}}},
		components.ThreadLine{Kind: components.LineEvent, Body: "Stage: Won", Href: "/deals/7", Actions: []components.RowAction{{Label: "Undo", Post: &post}}},
	)
	for _, want := range []string{
		`<p class="gp-line-state">Read</p>`, `<p class="gp-line-state">Not sent</p>`,
		`action="/retry"`, `>Retry</button>`, `>Undo</button>`, `<a href="/deals/7">Stage: Won</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	if n := strings.Count(html, "data-failed"); n != 1 {
		t.Errorf("%d failed lines, want 1", n)
	}
	if n := strings.Count(html, `name="_csrf" value="tok"`); n != 2 {
		t.Errorf("%d of 2 actions carry the token", n)
	}
}

// An event with a breakdown needs no script, and a button remains in reach
// while the list is closed. A plain event keeps its original link.
func TestThread_EventBreakdown(t *testing.T) {
	lines := threadHTML(t,
		components.ThreadLine{Kind: components.LineEvent, Body: "2 bookings", Links: []components.TextLink{
			{Label: "A & B", Href: "/sales/1"}, {Label: "C", Href: "/sales/2"},
		}},
		components.ThreadLine{Kind: components.LineEvent, Body: "Paid", Href: "/sales/3"},
	)
	for _, want := range []string{"<details>", "<summary>2 bookings</summary>", `href="/sales/1">A &amp; B</a>`, `href="/sales/2">C</a>`, "</details>", `href="/sales/3">Paid</a>`} {
		var ok bool
		_, lines, ok = strings.Cut(lines, want)
		if !ok {
			t.Fatalf("missing or misplaced %q in %s", want, lines)
		}
	}
}

// TestThread_TextIsText: a message is what somebody else typed.
//
// Falsification: render Body with templ.Raw.
func TestThread_TextIsText(t *testing.T) {
	html := threadHTML(t, components.ThreadLine{Author: `<b>x</b>`, Title: `<i>y</i>`, Body: "<script>alert(1)</script>\nsecond", Links: []components.TextLink{{Label: "file", Href: "javascript:alert(1)"}}})
	for _, bad := range []string{"<script", "<b>", "<i>y", "javascript:"} {
		if strings.Contains(html, bad) {
			t.Errorf("%q reached the page unescaped:\n%s", bad, html)
		}
	}
	if !strings.Contains(html, "\nsecond") {
		t.Error("the line break of a message is lost")
	}
}

// TestThread_AFileAlone: a line that is only a link starts with the link; an empty text
// before it would leave an empty row at the top of the bubble.
//
// Falsification: render the text always.
func TestThread_AFileAlone(t *testing.T) {
	file := []components.TextLink{{Label: "Open picture", Href: "/f/1"}}
	const text = `<span class="gp-bubble-text">`
	if html := threadHTML(t, components.ThreadLine{Links: file, Time: "10:00"}); strings.Contains(html, text) || !strings.Contains(html, "Open picture") {
		t.Errorf("a file alone stands under an empty text:\n%s", html)
	}
	if html := threadHTML(t, components.ThreadLine{Body: "See this", Links: file}); !strings.Contains(html, text+"See this</span>") {
		t.Errorf("the text of a line with a file is lost:\n%s", html)
	}
}

// TestThread_LinesAreARefresh: ThreadLines is exactly the part of ThreadView that a
// refresh replaces, with the id and the attributes it needs to go on refreshing.
//
// The log around them stays, so that a screen reader hears what a refresh adds.
//
// Falsification: put threadAttrs or role="log" on the other element.
func TestThread_LinesAreARefresh(t *testing.T) {
	th := components.Thread{ID: "lines", Label: "Messages", Lines: []components.ThreadLine{{Body: "hello"}}, MoreHref: "/c?before=7", MoreLabel: "Show earlier",
		Attrs: map[string]any{"hx-get": "/c/lines", "class": "other", "id": "other"}}
	lines, view := render(t, components.ThreadLines(th)), render(t, components.ThreadView(th))
	if !strings.Contains(view, lines) {
		t.Fatalf("ThreadView does not hold ThreadLines as it is:\n%s\n%s", view, lines)
	}
	if !strings.Contains(view, `role="log" aria-label="Messages"`) || strings.Contains(lines, "role=") {
		t.Errorf("the log with its name is not the part that stays:\n%s", view)
	}
	for _, want := range []string{`id="lines"`, `hx-get="/c/lines"`, `<a href="/c?before=7">Show earlier</a>`} {
		if !strings.Contains(lines, want) {
			t.Errorf("missing %s in:\n%s", want, lines)
		}
	}
	if strings.Contains(lines, "other") {
		t.Errorf("a caller's attribute replaced an owned one:\n%s", lines)
	}
}

// TestPinnedLines: a pinned line leads to where it stands, and an empty strip stays
// in the page with its id, so that a refresh can fill it.
//
// Falsification: drop href from gp-pin; return nothing for no lines; draw More
// without looking at Rest; leave Rest out.
func TestPinnedLines(t *testing.T) {
	html := render(t, components.PinnedLines(components.PinnedLinesOpts{ID: "pins", Label: "Unanswered, above:", More: "and 1 more", Rest: []components.PinnedLine{{Body: "third", Href: "#line-1"}}, Lines: []components.PinnedLine{
		{Author: "Dana", Time: "3 Dec", Body: "first <b>", Href: "/talks/7?before=x#line-4"},
		{Body: "second", Href: "/talks/7?before=y#line-2"},
	}}))
	at := 0
	for _, want := range []string{`id="pins"`, `href="/talks/7?before=x#line-4"`, "Unanswered, above:", "Dana", "3 Dec", "first &lt;b&gt;", `href="/talks/7?before=y#line-2"`, "second", "<summary>and 1 more</summary>", `href="#line-1"`, "third"} {
		i := strings.Index(html[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", want, html)
		}
		at += i
	}
	empty := render(t, components.PinnedLines(components.PinnedLinesOpts{ID: "pins", Label: "Unanswered, above:", More: "and 1 more", Attrs: templ.Attributes{"hx-swap-oob": "true"}}))
	if !strings.Contains(empty, `id="pins"`) || !strings.Contains(empty, `hx-swap-oob="true"`) {
		t.Errorf("a refresh cannot fill the empty strip: %s", empty)
	}
	for _, not := range []string{"Unanswered", "and 1 more", "<a"} {
		if strings.Contains(empty, not) {
			t.Errorf("the empty strip says %q: %s", not, empty)
		}
	}
}
