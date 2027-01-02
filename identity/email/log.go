package email

import (
	"context"
	"log/slog"
)

// LogSender is a dev/test EmailSender that logs the message instead of sending
// it. It is the default when no SMTP host is configured.
//
// SECURITY: LogSender logs the full text body, which contains the magic-link
// token, and the recipient address. This is intentional for local development
// (you click the link from the log). NEVER wire LogSender in production — doing
// so writes single-use auth tokens and user emails to the log stream.
type LogSender struct {
	log *slog.Logger
}

// NewLogSender returns a LogSender. A nil logger falls back to slog.Default().
func NewLogSender(log *slog.Logger) *LogSender {
	if log == nil {
		log = slog.Default()
	}
	return &LogSender{log: log}
}

// Send logs the would-be email and returns nil. See the type doc for the
// production-use warning.
func (s *LogSender) Send(ctx context.Context, to, subject, htmlBody, textBody string) error {
	return s.SendWithReplyTo(ctx, to, "", subject, htmlBody, textBody)
}

// SendWithReplyTo is Send plus logging the replyTo field alongside (ReplyToSender).
// An empty replyTo logs an empty reply_to, matching Send's observable output.
func (s *LogSender) SendWithReplyTo(ctx context.Context, to, replyTo, subject, _, textBody string) error {
	s.log.InfoContext(ctx, "dev email (not sent — LogSender)",
		slog.String("to", to),
		slog.String("reply_to", replyTo),
		slog.String("subject", subject),
		slog.String("text_body", textBody),
	)
	return nil
}

// SendMessage logs the threading headers beside what SendWithReplyTo logs (MessageSender). It refuses what SMTPSender
// refuses, so a mistake shows in development. Of ListUnsubscribe it logs only whether one is set: the URL carries the
// recipient's token.
func (s *LogSender) SendMessage(ctx context.Context, m Message) error {
	if err := m.validate(); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "dev email (not sent — LogSender)",
		slog.String("to", m.To),
		slog.String("reply_to", m.ReplyTo),
		slog.String("subject", m.Subject),
		slog.String("message_id", m.MessageID),
		slog.String("in_reply_to", m.InReplyTo),
		slog.String("references", m.References),
		slog.Bool("list_unsubscribe", m.ListUnsubscribe != ""),
		slog.String("text_body", m.Text),
	)
	return nil
}
