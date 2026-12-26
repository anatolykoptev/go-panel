package email

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"strings"
)

// Message is one letter with its threading headers. MessageID, InReplyTo and References are header values as they are
// written, angle brackets included; References separates ids with spaces.
type Message struct {
	To      string
	ReplyTo string
	Subject string
	Text    string
	HTML    string // optional: without it the letter is plain text only
	// MessageID is generated when empty. A caller that may repeat a send sets it, so both copies are one letter.
	MessageID  string
	InReplyTo  string
	References string
}

// ErrDeliveryUnknown: the connection failed after the message was handed over and before the server answered, so the
// letter may or may not arrive. Sending it again can deliver it twice.
var ErrDeliveryUnknown = errors.New("identity/email: delivery unknown")

// afterData is the error of a failure while the message was being handed over. A server reply is a definite refusal;
// anything else leaves the outcome unknown.
func afterData(step string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return fmt.Errorf("identity/email: %s: %w", step, err)
	}
	return fmt.Errorf("identity/email: %s: %w: %w", step, ErrDeliveryUnknown, err)
}

// SendMessage sends m over the same TLS-only session as Send. A nil error means the server accepted the letter, even
// if closing the session failed afterwards. Every header value is refused when it holds CR or LF. The context only
// stops a send that has not started: net/smtp has no context-aware API.
func (s *SMTPSender) SendMessage(ctx context.Context, m Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, h := range []string{m.MessageID, m.InReplyTo, m.References} {
		if strings.ContainsAny(h, "\r\n") {
			return errors.New("identity/email: header value contains CR/LF")
		}
	}
	msg, err := composeMessage(s.headerFrom(), m, true)
	if err != nil {
		return err
	}
	accepted, err := s.deliver(m.To, msg)
	if accepted {
		return nil
	}
	return err
}
