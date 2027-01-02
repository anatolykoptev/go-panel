package email

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
)

type failingData struct {
	*fakeSMTPClient
	closeErr error
}

type closer struct {
	io.Writer
	err error
}

func (c closer) Close() error { return c.err }

func (f failingData) Data() (io.WriteCloser, error) { return closer{io.Discard, f.closeErr}, nil }

type failingQuit struct{ *fakeSMTPClient }

func (failingQuit) Quit() error { return errors.New("connection reset") }

func senderOn(c smtpClient) *SMTPSender {
	s := NewSMTPSender(SMTPConfig{Host: "h", Port: 587, From: "noreply@example.test"})
	s.dial = func(context.Context, SMTPConfig) (smtpClient, bool, error) { return c, true, nil }
	return s
}

func TestSendMessage_ThreadHeaders(t *testing.T) {
	f := &fakeSMTPClient{}
	long := strings.Repeat("длинное слово ", 200)
	err := senderOn(f).SendMessage(context.Background(), Message{To: "a@example.test", ReplyTo: "b@example.test",
		Subject: "Re: тема", Text: long, MessageID: "<3@example.test>", InReplyTo: "<2@example.test>",
		References: "<1@example.test> <2@example.test>"})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(f.data)
	for _, line := range strings.Split(raw, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("a line of %d octets", len(line))
		}
	}
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for header, want := range map[string]string{"Message-Id": "<3@example.test>", "In-Reply-To": "<2@example.test>",
		"References": "<1@example.test> <2@example.test>", "Reply-To": "b@example.test"} {
		if got := m.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); subject != "Re: тема" {
		t.Errorf("subject %q", subject)
	}
	if ct := m.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("a letter without HTML is plain text, got %q", ct)
	}
}

func TestSendMessage_RefusesCRLFInEveryHeader(t *testing.T) {
	const bad = "x\r\nBcc: victim@example.test"
	ok := Message{To: "a@example.test", Subject: "s", Text: "t"}
	for name, change := range map[string]func(*Message){
		"to": func(m *Message) { m.To = bad }, "replyTo": func(m *Message) { m.ReplyTo = bad },
		"subject": func(m *Message) { m.Subject = bad }, "messageID": func(m *Message) { m.MessageID = bad },
		"inReplyTo": func(m *Message) { m.InReplyTo = bad }, "references": func(m *Message) { m.References = bad },
	} {
		m, f := ok, &fakeSMTPClient{}
		change(&m)
		if err := senderOn(f).SendMessage(context.Background(), m); err == nil || len(f.data) > 0 {
			t.Errorf("%s: sent with a CR/LF in a header (err %v)", name, err)
		}
	}
}

func TestSendMessage_Outcome(t *testing.T) {
	m := Message{To: "a@example.test", Subject: "s", Text: "t"}
	send := func(c smtpClient) error { return senderOn(c).SendMessage(context.Background(), m) }

	if err := send(failingQuit{&fakeSMTPClient{}}); err != nil {
		t.Errorf("accepted, then QUIT failed: %v", err)
	}
	if err := senderOn(failingQuit{&fakeSMTPClient{}}).Send(context.Background(), m.To, "s", "<p>h</p>", "t"); err != nil {
		t.Errorf("Send, accepted, then QUIT failed: %v", err)
	}
	if err := send(failingData{&fakeSMTPClient{}, errors.New("i/o timeout")}); !errors.Is(err, ErrDeliveryUnknown) {
		t.Errorf("no answer to the message: %v, want ErrDeliveryUnknown", err)
	}
	refused := send(failingData{&fakeSMTPClient{}, &textproto.Error{Code: 554, Msg: "no"}})
	var reply *textproto.Error
	if errors.Is(refused, ErrDeliveryUnknown) || !errors.As(refused, &reply) {
		t.Errorf("a refusal is definite: %v", refused)
	}
}

// Falsification: drop a check from Message.validate, or validate from LogSender.SendMessage.
func TestSendMessage_RefusesMalformedHeaders(t *testing.T) {
	ok := Message{To: "a@example.test", Subject: "s", Text: "t"}
	cases := map[string]func(*Message){
		"no recipient":        func(m *Message) { m.To = "" },
		"recipient with name": func(m *Message) { m.To = "Dana <a@example.test>" },
		"reply-to":            func(m *Message) { m.ReplyTo = "nobody" },
		"reply-to not ASCII":  func(m *Message) { m.ReplyTo = "Дана <b@example.test>" },
		"id without brackets": func(m *Message) { m.MessageID = "3@example.test" },
		"two own ids":         func(m *Message) { m.MessageID = "<1@example.test> <2@example.test>" },
		"empty id":            func(m *Message) { m.InReplyTo = "<>" },
		"words for ids":       func(m *Message) { m.References = "<1@example.test> and more" },
		"id not ASCII":        func(m *Message) { m.References = "<й@example.test>" },
		"id over a line":      func(m *Message) { m.MessageID = "<" + strings.Repeat("a", 1000) + ">" },
		"subject over a line": func(m *Message) { m.Subject = strings.Repeat("a", 1000) },
		"unsubscribe http":    func(m *Message) { m.ListUnsubscribe = "http://example.test/u" },
		"unsubscribe CRLF":    func(m *Message) { m.ListUnsubscribe = "https://example.test/u\r\nBcc: v@example.test" },
		"unsubscribe bracket": func(m *Message) { m.ListUnsubscribe = "https://example.test/u>,<mailto:v@example.test" },
		"unsubscribe long":    func(m *Message) { m.ListUnsubscribe = "https://example.test/" + strings.Repeat("a", 1000) },
	}
	for name, change := range cases {
		m, f := ok, &fakeSMTPClient{}
		change(&m)
		if err := senderOn(f).SendMessage(context.Background(), m); err == nil || len(f.data) > 0 {
			t.Errorf("%s: sent (err %v)", name, err)
		}
	}
	dev := NewLogSender(slog.New(slog.DiscardHandler))
	bad := ok
	bad.MessageID = "3@example.test"
	if dev.SendMessage(context.Background(), ok) != nil || dev.SendMessage(context.Background(), bad) == nil {
		t.Error("LogSender and SMTPSender disagree on what may be sent")
	}
}

var (
	_ MessageSender = (*SMTPSender)(nil)
	_ MessageSender = (*LogSender)(nil)
)

// Falsification: write the subject on one line.
func TestSendMessage_FoldsHeaders(t *testing.T) {
	f, subject := &fakeSMTPClient{}, strings.Repeat("тема ", 200)
	ids := strings.TrimSpace(strings.Repeat("<1@example.test> ", 100))
	if err := senderOn(f).SendMessage(context.Background(), Message{To: "a@example.test", Subject: subject, InReplyTo: ids, References: ids}); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(f.data), "\r\n") {
		if len(line) > maxHeaderLine {
			t.Fatalf("a line of %d octets", len(line))
		}
	}
	m, err := mail.ReadMessage(strings.NewReader(string(f.data)))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); strings.TrimSpace(got) != strings.TrimSpace(subject) {
		t.Errorf("subject = %q", got)
	}
	if m.Header.Get("In-Reply-To") != ids || m.Header.Get("References") != ids {
		t.Error("ids are lost in folding")
	}
}

// The bytes of the older senders, so that a change to them is made on purpose.
func TestSend_WireFormat(t *testing.T) {
	f := &fakeSMTPClient{}
	if err := senderOn(f).SendWithReplyTo(context.Background(), "a@example.test", "b@example.test", "s", "<p>h</p>", "t"); err != nil {
		t.Fatal(err)
	}
	raw := string(f.data)
	_, rest, _ := strings.Cut(raw, "\r\nDate: ")
	date, rest, _ := strings.Cut(rest, "\r\nMessage-ID: ")
	id, rest, _ := strings.Cut(rest, "\r\n")
	_, rest, _ = strings.Cut(rest, `boundary="`)
	b, _, _ := strings.Cut(rest, `"`)
	want := "From: noreply@example.test\r\nTo: a@example.test\r\nReply-To: b@example.test\r\nSubject: s\r\nDate: " + date +
		"\r\nMessage-ID: " + id + "\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=\"" + b + "\"\r\n\r\n--" + b +
		"\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nt\r\n--" + b +
		"\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n<p>h</p>\r\n--" + b + "--\r\n"
	if raw != want {
		t.Errorf("wire format changed:\n%q\nwant\n%q", raw, want)
	}
}

// Falsification: drop either List-Unsubscribe line from composeMessage, or write them for a letter with no URL.
func TestSendMessage_ListUnsubscribe(t *testing.T) {
	const u = "https://example.test/notice/one-click/?t=a.b"
	for _, want := range []string{u, ""} {
		f := &fakeSMTPClient{}
		if err := senderOn(f).SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t", ListUnsubscribe: want}); err != nil {
			t.Fatal(err)
		}
		m, err := mail.ReadMessage(strings.NewReader(string(f.data)))
		if err != nil {
			t.Fatal(err)
		}
		url, post := "", ""
		if want != "" {
			url, post = "<"+want+">", "List-Unsubscribe=One-Click"
		}
		if got := m.Header.Get("List-Unsubscribe"); got != url {
			t.Errorf("List-Unsubscribe %q, want %q", got, url)
		}
		if got := m.Header.Get("List-Unsubscribe-Post"); got != post {
			t.Errorf("List-Unsubscribe-Post %q, want %q", got, post)
		}
	}
}

// A Cyrillic display name leaves as an RFC 2047 encoded word before the bare address. Falsification: write FromName
// into the header as it is, or drop it from headerFrom.
func TestSendMessage_CyrillicFromName(t *testing.T) {
	f := &fakeSMTPClient{}
	s := senderOn(f)
	s.cfg.FromName = "Анна Тестова"
	if err := s.SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	const want = "From: =?utf-8?q?=D0=90=D0=BD=D0=BD=D0=B0_=D0=A2=D0=B5=D1=81=D1=82=D0=BE=D0=B2?= =?utf-8?q?=D0=B0?= <noreply@example.test>\r\n"
	header, _, _ := strings.Cut(string(f.data), "To: ")
	if header != want {
		t.Errorf("From header %q, want %q", header, want)
	}
}

// Falsification: log the URL instead of its presence, or drop the attribute.
func TestLogSender_ListUnsubscribeNotLogged(t *testing.T) {
	const u = "https://example.test/u?t=secret-token"
	for _, set := range []string{u, ""} {
		var out bytes.Buffer
		s := NewLogSender(slog.New(slog.NewTextHandler(&out, nil)))
		if err := s.SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t", ListUnsubscribe: set}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "secret-token") {
			t.Errorf("the URL reached the log: %s", out.String())
		}
		if want := "list_unsubscribe=" + strconv.FormatBool(set != ""); !strings.Contains(out.String(), want) ||
			strings.Count(out.String(), "list_unsubscribe=") != 1 {
			t.Errorf("log %q: want %q once", out.String(), want)
		}
	}
}

// The longest URL that fits the header line is sent, one byte more is refused. Falsification: > becomes >= in the check.
func TestSendMessage_ListUnsubscribeLength(t *testing.T) {
	longest := "https://example.test/" + strings.Repeat("a", maxHeaderLine-len("List-Unsubscribe: <>")-len("https://example.test/"))
	for u, ok := range map[string]bool{longest: true, longest + "a": false} {
		err := senderOn(&fakeSMTPClient{}).SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "t", ListUnsubscribe: u})
		if (err == nil) != ok {
			t.Errorf("%d bytes: err %v", len(u), err)
		}
	}
}
