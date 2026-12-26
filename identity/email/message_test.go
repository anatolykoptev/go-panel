package email

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/mail"
	"net/textproto"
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
	s.dial = func(SMTPConfig) (smtpClient, bool, error) { return c, true, nil }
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
	if err := send(failingData{&fakeSMTPClient{}, errors.New("i/o timeout")}); !errors.Is(err, ErrDeliveryUnknown) {
		t.Errorf("no answer to the message: %v, want ErrDeliveryUnknown", err)
	}
	refused := send(failingData{&fakeSMTPClient{}, &textproto.Error{Code: 554, Msg: "no"}})
	var reply *textproto.Error
	if errors.Is(refused, ErrDeliveryUnknown) || !errors.As(refused, &reply) {
		t.Errorf("a refusal is definite: %v", refused)
	}
}
