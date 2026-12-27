package email

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
)

// receive runs send against a server that takes one letter, over a real connection, and
// returns the letter as the server read it: dots unstuffed, lines ending in "\n".
func receive(t *testing.T, send func(*SMTPSender) error) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	got := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		in := textproto.NewReader(bufio.NewReader(conn))
		for _, answer := range []string{"220 ready", "250 hello", "250 sender", "250 recipient", "354 go on"} {
			_, _ = io.WriteString(conn, answer+"\r\n")
			if answer != "354 go on" {
				_, _ = in.ReadLine()
			}
		}
		letter, _ := in.ReadDotBytes()
		_, _ = io.WriteString(conn, "250 taken\r\n")
		_, _ = in.ReadLine()
		_, _ = io.WriteString(conn, "221 bye\r\n")
		got <- string(letter)
	}()
	s := NewSMTPSender(SMTPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, From: "noreply@example.test"})
	s.dial = func(ctx context.Context, cfg SMTPConfig) (smtpClient, bool, error) {
		c, _, err := dialSMTP(ctx, cfg) // the real client, without the TLS a test server lacks
		return c, true, err
	}
	if err := send(s); err != nil {
		t.Fatal(err)
	}
	return <-got
}

// TestBodies_SurviveTheWire: a long paragraph is one line for the person who wrote it and
// not on the wire, and what arrives is what was written, for every sender.
//
// Falsification: write a body raw; drop a Content-Transfer-Encoding; put a blank line
// before the boundaries.
func TestBodies_SurviveTheWire(t *testing.T) {
	const link = `<a href="https://example.test/a?token=abc=&amp;next=%2Fb&amp;x=1">open</a>`
	// Shifted by one octet each, so that some fold falls inside every character.
	var edges strings.Builder
	for i := range 80 {
		edges.WriteString(strings.Repeat("a", i) + "\u00ad\U0001F469\u200d\U0001F4BBж\n")
	}
	text := strings.Repeat("Длинный абзац без переноса. ", 80) + "\n.\n.dot first\n..two\n" +
		strings.Repeat("....", 60) + "\na=b, 1+1=2, =3D stays\ntrailing space \n\n" + edges.String() + "end"
	html := "<p>" + strings.Repeat("Длинный абзац. ", 400) + link + "</p>\n.<b>&shy;</b>" + strings.Repeat(link, 30)

	for name, c := range map[string]struct {
		send func(*SMTPSender) error
		html string
	}{
		"Send": {func(s *SMTPSender) error {
			return s.Send(context.Background(), "a@example.test", "s", html, text)
		}, html},
		"SendWithReplyTo": {func(s *SMTPSender) error {
			return s.SendWithReplyTo(context.Background(), "a@example.test", "b@example.test", "s", html, text)
		}, html},
		"SendMessage": {func(s *SMTPSender) error {
			return s.SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: text, HTML: html})
		}, html},
		"SendMessage without HTML": {func(s *SMTPSender) error {
			return s.SendMessage(context.Background(), Message{To: "a@example.test", Subject: "s", Text: text})
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			raw := receive(t, c.send)
			_, body, _ := strings.Cut(raw, "\n\n")
			for _, line := range strings.Split(body, "\n") {
				if len(line) > 76 {
					t.Fatalf("a line of %d octets: %.90q", len(line), line)
				}
			}
			m, err := mail.ReadMessage(strings.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			kind, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
			if err != nil {
				t.Fatal(err)
			}
			if c.html == "" {
				if kind != "text/plain" || m.Header.Get("Content-Transfer-Encoding") != "quoted-printable" {
					t.Errorf("headers of a letter without HTML: %v", m.Header)
				}
				got, err := io.ReadAll(quotedprintable.NewReader(m.Body))
				// The end of the last line is SMTP's own.
				if err != nil || strings.TrimSuffix(string(got), "\n") != text {
					t.Errorf("text changed on the way (err %v)", err)
				}
				return
			}
			parts := multipart.NewReader(m.Body, params["boundary"])
			for _, want := range []struct{ kind, body string }{{"text/plain", text}, {"text/html", c.html}} {
				p, err := parts.NextRawPart() // raw: NextPart hides the encoding header
				if err != nil {
					t.Fatal(err)
				}
				if p.Header.Get("Content-Transfer-Encoding") != "quoted-printable" || !strings.HasPrefix(p.Header.Get("Content-Type"), want.kind) {
					t.Errorf("headers of the %s part: %v", want.kind, p.Header)
				}
				got, err := io.ReadAll(quotedprintable.NewReader(p))
				if err != nil || string(got) != want.body {
					t.Errorf("%s changed on the way (err %v)", want.kind, err)
				}
			}
			if _, err := parts.NextRawPart(); err != io.EOF {
				t.Errorf("after the last part: %v", err)
			}
		})
	}
}
