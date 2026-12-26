package email

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// stallingServer accepts connections, answers the given lines one per turn and then
// falls silent without closing.
func stallingServer(t *testing.T, answers ...string) SMTPConfig {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() })
			go func() {
				in := bufio.NewReader(conn)
				for _, a := range answers {
					_, _ = conn.Write([]byte(a + "\r\n"))
					_, _ = in.ReadString('\n')
				}
			}()
		}
	}()
	return SMTPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, From: "noreply@example.test"}
}

// TestSend_ServerFallsSilent: no sender waits for ever on a server that stops
// answering, and each says that it was time that ran out.
//
// Falsification: drop the AfterFunc of dialSMTP -> hangs; drop c.Hello -> the error of
// the second server is about STARTTLS.
func TestSend_ServerFallsSilent(t *testing.T) {
	const short, patience = 150 * time.Millisecond, 5 * time.Second
	servers := map[string][]string{
		"after accept":   nil,
		"after EHLO":     {"220 ready"},
		"after STARTTLS": {"220 ready", "250-hello\r\n250 STARTTLS"},
	}
	sends := map[string]func(*SMTPSender, context.Context) error{
		"Send": func(s *SMTPSender, ctx context.Context) error {
			return s.Send(ctx, "a@example.test", "s", "<p>h</p>", "h")
		},
		"SendMessage": func(s *SMTPSender, ctx context.Context) error {
			return s.SendMessage(ctx, Message{To: "a@example.test", Subject: "s", Text: "t"})
		},
	}
	for where, answers := range servers {
		for how, send := range sends {
			for limit, byContext := range map[string]bool{"Timeout": false, "context deadline": true} {
				t.Run(where+"/"+how+"/"+limit, func(t *testing.T) {
					cfg, ctx := stallingServer(t, answers...), context.Background()
					if byContext {
						var cancel context.CancelFunc
						ctx, cancel = context.WithTimeout(ctx, short)
						defer cancel()
					} else {
						cfg.Timeout = short
					}
					done := make(chan error, 1)
					go func() { done <- send(NewSMTPSender(cfg), ctx) }()
					select {
					case err := <-done:
						if !errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, ErrDeliveryUnknown) {
							t.Errorf("err = %v, want a timeout before the message was handed over", err)
						}
					case <-time.After(patience):
						t.Fatal("still waiting")
					}
				})
			}
		}
	}
}

// A visitor who closes the page does not stop the older senders; SendMessage obeys.
//
// Falsification: pass ctx itself to deliver in SendWithReplyTo.
func TestSend_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	stop, seen := cancel, error(nil)
	s := senderOn(&fakeSMTPClient{})
	s.dial = func(ctx context.Context, _ SMTPConfig) (smtpClient, bool, error) {
		stop()
		seen = ctx.Err()
		return &fakeSMTPClient{}, true, nil
	}
	if err := s.Send(ctx, "a@example.test", "s", "<p>h</p>", "h"); err != nil || seen != nil {
		t.Errorf("Send: err %v, its context %v", err, seen)
	}

	stop = cancel2
	if _ = s.SendMessage(ctx2, Message{To: "a@example.test", Subject: "s", Text: "t"}); !errors.Is(seen, context.Canceled) {
		t.Errorf("SendMessage does not pass the cancellation on: %v", seen)
	}
}
