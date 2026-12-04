// Package mail sends the Devise mailer messages of the Auth slice (password
// reset instructions) by SMTP with html/template bodies.
//
// As in the Rails application (`perform_deliveries = application_deployed?`),
// a local instance (DEPLOYMENT=local) never sends mail: messages are only
// logged.
package mail

import (
	"bytes"
	"context"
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

// Message is an outgoing email.
type Message struct {
	To      string
	Subject string
	HTML    string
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

// Send implements Sender.
func (s SMTPSender) Send(_ context.Context, msg Message) error {
	if s.Host == "" {
		return ErrNoRelay
	}
	if strings.ContainsAny(msg.To, "\r\n") || strings.ContainsAny(msg.Subject, "\r\n") {
		return ErrHeader
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", s.From)
	fmt.Fprintf(&b, "To: %s\r\n", msg.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", msg.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n")
	b.WriteString(msg.HTML)
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	if err := smtp.SendMail(addr, nil, s.From, []string{msg.To}, b.Bytes()); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return nil
}

// LogSender only logs messages (local development).
type LogSender struct {
	Logger *slog.Logger
}

// Send implements Sender.
func (l LogSender) Send(_ context.Context, msg Message) error {
	l.Logger.Info("mail not sent (DEPLOYMENT=local)", "to", msg.To, "subject", msg.Subject, "body", msg.HTML)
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
	var page bytes.Buffer
	if err := layout.Execute(&page, map[string]any{"Lang": "en", "Body": template.HTML(body.String())}); err != nil { //nolint:gosec // body rendered by html/template above
		return Message{}, fmt.Errorf("mail: render: %w", err)
	}
	return Message{To: email, Subject: subject, HTML: page.String()}, nil
}
