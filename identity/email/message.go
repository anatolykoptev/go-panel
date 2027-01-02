package email

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/textproto"
	"net/url"
	"strings"
)

// Message is one letter with its threading headers. MessageID, InReplyTo and References are written as given, so they
// carry their angle brackets: "<id@host>". An id needs no "@", because received letters come without one.
type Message struct {
	To      string // one address without a name
	ReplyTo string // optional: one address or a comma-separated list, names allowed
	Subject string
	Text    string
	HTML    string // optional: without it the letter is plain text only
	// MessageID is generated when empty. A caller that may repeat a send sets it, so both copies are one letter.
	MessageID string
	// InReplyTo and References hold ids separated by spaces, the oldest first.
	InReplyTo, References string
	// ListUnsubscribe is an https URL that unsubscribes on one POST without a session (RFC 8058). Set it only on mail a
	// person can opt out of: it adds List-Unsubscribe and List-Unsubscribe-Post. Empty adds neither.
	ListUnsubscribe string
}

// MessageSender is an optional EmailSender extension for a letter that belongs to a correspondence. Both SMTPSender and
// LogSender implement it; type-assert for it as for ReplyToSender.
type MessageSender interface {
	SendMessage(ctx context.Context, m Message) error
}

// maxHeaderLine is the longest line RFC 5322 allows, without its CRLF.
const maxHeaderLine = 998

// validate refuses what would break the header or the envelope.
func (m Message) validate() error {
	for _, h := range []string{m.To, m.ReplyTo, m.Subject, m.MessageID, m.InReplyTo, m.References} {
		if strings.ContainsAny(h, "\r\n") {
			return errors.New("identity/email: header value contains CR/LF")
		}
	}
	if a, err := mail.ParseAddress(m.To); err != nil || a.Address != m.To {
		return errors.New("identity/email: To is not one bare address")
	}
	if m.ReplyTo != "" {
		if _, err := mail.ParseAddressList(m.ReplyTo); err != nil || !printableASCII(m.ReplyTo) || len(m.ReplyTo) > maxHeaderLine-len("Reply-To: ") {
			return errors.New("identity/email: Reply-To is not a list of addresses in ASCII")
		}
	}
	if printableASCII(m.Subject) && len(m.Subject) > maxHeaderLine-len("Subject: ") {
		return errors.New("identity/email: subject is too long for a header line") // any other is encoded and folded
	}
	if m.MessageID != "" && !validMessageID(m.MessageID) {
		return errors.New("identity/email: Message-ID is not one id in angle brackets")
	}
	for _, id := range strings.Fields(m.InReplyTo + " " + m.References) {
		if !validMessageID(id) {
			return errors.New("identity/email: In-Reply-To or References holds something other than ids in angle brackets")
		}
	}
	return checkListUnsubscribe(m.ListUnsubscribe)
}

// checkListUnsubscribe accepts nothing, or an https URL in printable ASCII with nothing that would end the "<...>" around it.
func checkListUnsubscribe(u string) error {
	if u == "" {
		return nil
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || p.Host == "" || len(u) > maxHeaderLine-len("List-Unsubscribe: <>") ||
		strings.ContainsAny(u, "<>, ") || !printableASCII(u) {
		return errors.New("identity/email: ListUnsubscribe is not an https URL that fits one header line")
	}
	return nil
}

// validMessageID accepts "<...>" in printable ASCII, short enough for a header line of its own.
func validMessageID(id string) bool {
	return len(id) > len("<>") && len(id) <= maxHeaderLine-len("In-Reply-To: ") &&
		id[0] == '<' && id[len(id)-1] == '>' &&
		!strings.ContainsAny(id[1:len(id)-1], "<> ") && printableASCII(id)
}

func printableASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}

// ErrDeliveryUnknown: the connection failed after the message was handed over and before the server answered, so the
// letter may or may not arrive. Sending it again can deliver it twice.
var ErrDeliveryUnknown = errors.New("identity/email: delivery unknown")

// afterData is the error of a failure at the end of the message, where the final dot may or may not have left. A server
// reply is a definite refusal; anything else leaves the outcome unknown.
func afterData(err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return fmt.Errorf("identity/email: close data: %w", err)
	}
	return fmt.Errorf("identity/email: close data: %w: %w", ErrDeliveryUnknown, err)
}

// SendMessage sends m over the same TLS-only session as Send. A nil error means the server accepted the letter, even
// if closing the session failed afterwards. A header value that holds CR or LF, or is not what its field asks for, is
// refused before a connection is made. The end of the context stops a send at any point; once the whole message
// is handed over that is ErrDeliveryUnknown.
func (s *SMTPSender) SendMessage(ctx context.Context, m Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.validate(); err != nil {
		return err
	}
	msg, err := composeMessage(s.headerFrom(), m, false)
	if err != nil {
		return err
	}
	return s.deliver(ctx, m.To, msg)
}
