// Package mail sends the EMMA email messages (Devise password reset
// instructions, AccountMailer welcome messages and EnrollmentMailer request
// tickets) by SMTP, with html/template bodies and a plain-text alternative.
//
// As in the Rails application (`perform_deliveries = application_deployed?`),
// a local instance (DEPLOYMENT=local) never sends mail: messages are only
// logged.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Message is an outgoing email. Address fields may hold several addresses
// separated by "; " or ", " (ApplicationMailer#join_addresses).
type Message struct {
	From    string
	To      string
	CC      string
	BCC     string
	ReplyTo string
	Subject string
	// Text is the text/plain part (omitted when empty).
	Text string
	HTML string
}

// Sender delivers messages.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// SMTPSender sends through an SMTP relay (config.action_mailer.smtp_settings:
// SMTP_DOMAIN and SMTP_PORT, sender MAILER_SENDER).
type SMTPSender struct {
	Host string
	Port int
	From string
}

// ErrNoRelay is returned when no SMTP relay is configured.
var ErrNoRelay = errors.New("mail: SMTP_DOMAIN is not set")

// ErrHeader is returned for header values containing line breaks.
var ErrHeader = errors.New("mail: invalid header value")

// ErrNoRecipient is returned for a message without recipients.
var ErrNoRecipient = errors.New("mail: no recipient")

// Addresses splits an address list ("a@x; b@y", "a@x, b@y").
func Addresses(list string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ',' }) {
		if a := strings.TrimSpace(part); a != "" {
			out = append(out, a)
		}
	}
	return out
}

func headerSafe(values ...string) bool {
	for _, v := range values {
		if strings.ContainsAny(v, "\r\n") {
			return false
		}
	}
	return true
}

// Send implements Sender.
func (s SMTPSender) Send(_ context.Context, msg Message) error {
	if s.Host == "" {
		return ErrNoRelay
	}
	from := msg.From
	if from == "" {
		from = s.From
	}
	if !headerSafe(from, msg.To, msg.CC, msg.BCC, msg.ReplyTo, msg.Subject) {
		return ErrHeader
	}
	var rcpt []string
	for _, list := range []string{msg.To, msg.CC, msg.BCC} {
		rcpt = append(rcpt, Addresses(list)...)
	}
	if len(rcpt) == 0 {
		return ErrNoRecipient
	}
	body, err := Encode(msg, from)
	if err != nil {
		return err
	}
	envelope := from
	if a := Addresses(from); len(a) > 0 {
		envelope = a[0]
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	if err := smtp.SendMail(addr, nil, envelope, rcpt, body); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return nil
}

// Encode renders msg as an RFC 5322 message: text/html alone, or
// multipart/alternative with the text part first (as ActionMailer does
// with `format.text; format.html`). BCC is never written as a header.
func Encode(msg Message, from string) ([]byte, error) {
	if !headerSafe(from, msg.To, msg.CC, msg.ReplyTo, msg.Subject) {
		return nil, ErrHeader
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(Addresses(msg.To), ", "))
	if msg.CC != "" {
		fmt.Fprintf(&b, "Cc: %s\r\n", strings.Join(Addresses(msg.CC), ", "))
	}
	if msg.ReplyTo != "" {
		fmt.Fprintf(&b, "Reply-To: %s\r\n", msg.ReplyTo)
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", msg.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	if msg.Text == "" {
		b.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
		b.WriteString(msg.HTML)
		return b.Bytes(), nil
	}
	var r [12]byte
	_, _ = rand.Read(r[:])
	boundary := "--==_mimepart_" + hex.EncodeToString(r[:])
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	for _, part := range []struct{ typ, body string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n", boundary, part.typ)
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(part.body, "\r\n", "\n"), "\n", "\r\n"))
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

// LogSender only logs messages (local development).
type LogSender struct {
	Logger *slog.Logger
}

// Send implements Sender.
func (l LogSender) Send(_ context.Context, msg Message) error {
	l.Logger.Info("mail not sent (DEPLOYMENT=local)", "from", msg.From, "to", msg.To, "cc", msg.CC, "bcc", msg.BCC,
		"subject", msg.Subject, "text", msg.Text, "body", msg.HTML)
	return nil
}

// layout is app/views/layouts/mailer.html.erb.
var layout = template.Must(template.New("mailer").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
  <head>
    <meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
    <title>E-mail</title>
    <style>
      /* Email styles need to be inline */
    </style>
  </head>

  <body>
    {{.Body}}
  </body>
</html>
`))

// renderLayout wraps body (already-safe HTML) in the mailer layout.
func renderLayout(body template.HTML) (string, error) {
	var page bytes.Buffer
	if err := layout.Execute(&page, map[string]any{"Lang": "en", "Body": body}); err != nil {
		return "", fmt.Errorf("mail: render: %w", err)
	}
	return page.String(), nil
}

// resetInstructions is app/views/devise/mailer/reset_password_instructions.html.erb.
var resetInstructions = template.Must(template.New("reset").Parse(`<p>Hello {{.Name}}!</p>

<p>
  Someone has requested a link to change your password.
  You can do this through the link below.
</p>

<p><a href="{{.URL}}">Change my password</a></p>

<p>
  If you didn't request this, please ignore this email.
</p>
<p>
  Your password won't change until you access the link above and create a new
  one.
</p>
`))

// ResetPasswordInstructions renders the password reset message for email
// with the edit-password link url (Devise::Mailer#reset_password_instructions).
func ResetPasswordInstructions(email, subject, url string) (Message, error) {
	var body bytes.Buffer
	if err := resetInstructions.Execute(&body, map[string]string{"Name": email, "URL": url}); err != nil {
		return Message{}, fmt.Errorf("mail: render: %w", err)
	}
	page, err := renderLayout(template.HTML(body.String())) //nolint:gosec // body rendered by html/template above
	if err != nil {
		return Message{}, err
	}
	return Message{To: email, Subject: subject, HTML: page}, nil
}
