package mail_test

import (
	"os"
	"strings"
	"testing"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/locales"
)

func newMailer(t *testing.T) *mail.Mailer {
	t.Helper()
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	// The Rails recordings used the UVA defaults of project.en.yml.
	m, err := mail.NewMailer(store, true, "emmahelp@virginia.edu", "emmahelp@virginia.edu")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/golden/3/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// render is the recorded format: Subject, To, blank line, text part.
func render(m mail.Message) string {
	return "Subject: " + m.Subject + "\nTo: " + strings.ReplaceAll(m.To, "; ", ", ") + "\n\n" + m.Text + "\n\n"
}

// TestNewUserEmail compares AccountMailer#new_user_email (test annotations
// on) with the message recorded from the Rails application.
func TestNewUserEmail(t *testing.T) {
	m, err := newMailer(t).NewUserEmail("test_dso_1@one_university.edu", mail.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := render(m), golden(t, "mail_new_user.txt"); got != want {
		t.Errorf("text part differs from Rails:\n got: %q\nwant: %q", got, want)
	}
	if m.From != "emmahelp@virginia.edu" {
		t.Errorf("From = %q", m.From)
	}
	if !strings.Contains(m.HTML, `<a href="mailto:emmahelp@virginia.edu">emmahelp@virginia.edu</a>`) ||
		!strings.Contains(m.HTML, "<h1>TESTING - EMMA Appropriate Use Guidelines</h1>") ||
		!strings.Contains(m.HTML, "<strong><p>(NOTE: This is a test message.)</p></strong>") {
		t.Errorf("HTML part: %s", m.HTML)
	}
}

// TestRequestEmail compares EnrollmentMailer#request_email with the message
// recorded from the Rails application (fixture enrollment "one").
func TestRequestEmail(t *testing.T) {
	m, err := newMailer(t).RequestEmail(mail.Request{
		LongName: "University of One", Email: "user@one_university.edu", FirstName: "Guy", LastName: "Caballero",
		Notes: "line_1; line_2; line_3", ShowURL: "http://localhost/enrollment/show/980190962", ListURL: "http://localhost/enrollment",
	}, mail.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := render(m), golden(t, "mail_enroll_request.txt"); got != want {
		t.Errorf("text part differs from Rails:\n got: %q\nwant: %q", got, want)
	}
	if m.From != "emmahelp@virginia.edu" || m.ReplyTo != "user@one_university.edu" {
		t.Errorf("From %q Reply-To %q", m.From, m.ReplyTo)
	}
	if !strings.Contains(m.HTML, `<a target="_top" href="http://localhost/enrollment/show/980190962">`) ||
		!strings.Contains(m.HTML, "&#34;University of One&#34;") {
		t.Errorf("HTML part: %s", m.HTML)
	}
}

// TestProductionMessages checks that production messages have no test
// annotations.
func TestProductionMessages(t *testing.T) {
	store, err := i18n.Load(locales.FS)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.NewMailer(store, false, "c@x.org", "e@x.org")
	if err != nil {
		t.Fatal(err)
	}
	msg, err := m.NewOrgEmail("u@x.org", mail.Options{CC: "a@x.org; A@x.org"})
	if err != nil {
		t.Fatal(err)
	}
	if msg.Subject != "Welcome to EMMA" || strings.Contains(msg.HTML, "TESTING") || msg.CC != "a@x.org" {
		t.Errorf("production message: %+v", msg)
	}
	if strings.Contains(msg.HTML, "uvacreate") {
		t.Error("message content must not come from the UVA site")
	}
}

// TestWrapLines translates ApplicationMailer#wrap_lines.
func TestWrapLines(t *testing.T) {
	got := mail.WrapLines("aaa bbb   ccc\n ddd", 7)
	if got != "aaa bbb\nccc ddd" {
		t.Errorf("WrapLines = %q", got)
	}
}

// TestEncode checks the multipart message and header-injection refusal.
func TestEncode(t *testing.T) {
	b, err := mail.Encode(mail.Message{To: "a@x.org; b@x.org", BCC: "hidden@x.org", Subject: "S", Text: "t", HTML: "<p>h</p>"}, "f@x.org")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"To: a@x.org, b@x.org\r\n", "multipart/alternative", "Content-Type: text/plain", "Content-Type: text/html"} {
		if !strings.Contains(s, want) {
			t.Errorf("encoded message lacks %q", want)
		}
	}
	if strings.Contains(s, "hidden@x.org") {
		t.Error("BCC must not appear in headers")
	}
	if _, err := mail.Encode(mail.Message{To: "a@x.org\r\nBcc: x@y", Subject: "S"}, "f@x.org"); err == nil {
		t.Error("header injection must be refused")
	}
}
