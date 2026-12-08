package mail

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/views/content"
)

// Paragraph is ApplicationMailer::PARAGRAPH, the separator between
// paragraphs of the text format.
const Paragraph = "\n\n"

// Width is ApplicationMailer::WIDTH, the width of text format lines.
const Width = 80

// Options are the ApplicationMailer::MAIL_OPT overrides (to, from,
// subject, cc, bcc) taken from URL/form parameters.
type Options struct {
	To      string
	From    string
	Subject string
	CC      string
	BCC     string
}

// Mailer generates the ApplicationMailer messages: AccountMailer welcome
// emails and EnrollmentMailer request tickets. Message bodies come from the
// local templates of package content (section 4f), never from a remote URL.
type Mailer struct {
	Store *i18n.Store
	// Test annotates messages as tests (`!production_deployment?`).
	Test bool
	// ContactEmail is CONTACT_EMAIL (and HELP_EMAIL).
	ContactEmail string
	// EnrollEmail is ENROLL_EMAIL.
	EnrollEmail string
	tmpl        *template.Template
}

// NewMailer loads the message templates.
func NewMailer(store *i18n.Store, test bool, contactEmail, enrollEmail string) (*Mailer, error) {
	t, err := template.ParseFS(content.FS, "mail/*.html")
	if err != nil {
		return nil, fmt.Errorf("mail: templates: %w", err)
	}
	return &Mailer{Store: store, Test: test, ContactEmail: contactEmail, EnrollEmail: enrollEmail, tmpl: t}, nil
}

// elements is ApplicationMailer#email_elements: the "en.emma.mail.<key>"
// configuration with test annotations applied (interpolate_message!).
type elements struct {
	Subject     string
	Heading     string
	TestSubject string
	TestBody    template.HTML
}

func (m *Mailer) elements(key string) elements {
	cfg := m.Store.ConfigSection("mail", key)
	s := func(mp map[string]any, k string) string {
		v, _ := mp[k].(string)
		return v
	}
	e := elements{Subject: s(cfg, "subject"), Heading: s(cfg, "heading")}
	if !m.Test {
		return e
	}
	test, _ := cfg["testing"].(map[string]any)
	if h := s(test, "heading"); h != "" && e.Heading != "" {
		e.Heading = rubyFormat(h, e.Heading)
	}
	e.TestSubject = s(test, "subject")
	if body := s(test, "body"); body != "" {
		var parts []string
		for p := range strings.SplitSeq(body, Paragraph) {
			parts = append(parts, "<strong>"+htmlParagraph(p)+"</strong>")
		}
		e.TestBody = template.HTML(Paragraph + strings.Join(parts, Paragraph)) //nolint:gosec // escaped by htmlParagraph
	}
	return e
}

// rubyFormat is `format % value` for a single "%s".
func rubyFormat(format, value string) string {
	return strings.Replace(format, "%s", value, 1)
}

// htmlParagraph is HtmlHelper#html_paragraph for plain text.
func htmlParagraph(text string) string {
	return "<p>" + html.EscapeString(text) + "</p>"
}

// mailTo is ActionView mail_to(address).
func mailTo(address string) template.HTML {
	a := html.EscapeString(address)
	return template.HTML(`<a href="mailto:` + a + `">` + a + `</a>`) //nolint:gosec // escaped above
}

// JoinAddresses is ApplicationMailer#join_addresses: blank values removed,
// duplicates (case-insensitive) dropped, joined with "; ".
func JoinAddresses(values ...string) string {
	var out []string
	seen := map[string]bool{}
	for _, v := range values {
		for _, a := range Addresses(v) {
			if k := strings.ToLower(a); !seen[k] {
				seen[k] = true
				out = append(out, a)
			}
		}
	}
	return strings.Join(out, "; ")
}

func (m *Mailer) render(name string, data map[string]any, e elements) (Message, error) {
	data["Heading"] = e.Heading
	data["TestBody"] = e.TestBody
	var body bytes.Buffer
	if err := m.tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return Message{}, fmt.Errorf("mail: render %s: %w", name, err)
	}
	fragment := strings.TrimLeft(body.String(), "\n")
	page, err := renderLayout(template.HTML(fragment)) //nolint:gosec // rendered by html/template above
	if err != nil {
		return Message{}, err
	}
	return Message{HTML: page, Text: AsText(fragment)}, nil
}

func subject(opt Options, e elements, base string) string {
	s := opt.Subject
	if s == "" {
		s = base
	}
	if s != "" && e.TestSubject != "" {
		s = rubyFormat(e.TestSubject, s)
	}
	return s
}

// welcome is AccountMailer#new_welcome_email.
func (m *Mailer) welcome(key, template, to string, opt Options) (Message, error) {
	e := m.elements(key)
	msg, err := m.render(template, map[string]any{
		"ContactEmail": mailTo(m.ContactEmail),
		"HelpEmail":    mailTo(m.ContactEmail),
	}, e)
	if err != nil {
		return Message{}, err
	}
	msg.To = JoinAddresses(to, opt.To)
	msg.CC = JoinAddresses(opt.CC)
	msg.BCC = JoinAddresses(opt.BCC)
	msg.From = opt.From
	if msg.From == "" {
		msg.From = m.ContactEmail
	}
	msg.Subject = subject(opt, e, e.Subject)
	return msg, nil
}

// NewUserEmail is AccountMailer#new_user_email: the appropriate-use
// welcome message for a new EMMA user (to is User#email_address).
func (m *Mailer) NewUserEmail(to string, opt Options) (Message, error) {
	return m.welcome("new_user", "new_user.html", to, opt)
}

// NewManEmail is AccountMailer#new_man_email: a welcome message for a new
// manager.
func (m *Mailer) NewManEmail(to string, opt Options) (Message, error) {
	return m.welcome("new_man", "new_org.html", to, opt)
}

// NewOrgEmail is AccountMailer#new_org_email: a welcome message for the
// manager of a new organization.
func (m *Mailer) NewOrgEmail(to string, opt Options) (Message, error) {
	return m.welcome("new_org", "new_org.html", to, opt)
}

// Request describes the enrollment request of an EnrollmentMailer ticket.
type Request struct {
	LongName string
	// Email, FirstName and LastName are Enrollment#requesting_user.
	Email     string
	FirstName string
	LastName  string
	// Notes is Enrollment#request_notes.
	Notes string
	// ShowURL and ListURL are show_enrollment_url and enrollment_index_url.
	ShowURL string
	ListURL string
}

var reNoteLines = regexp.MustCompile(`;?\n`)

// RequestEmail is EnrollmentMailer#request_email: the message that opens a
// help ticket for a new enrollment request (sent to ENROLL_EMAIL).
//
// The Rails mailer sent the message "From" the requester's own address;
// the Go service sends it from ENROLL_EMAIL (unless an administrator gave
// "from") with the requester as Reply-To, so that the relay never sends
// mail under an address supplied by an anonymous form.
func (m *Mailer) RequestEmail(req Request, opt Options) (Message, error) {
	e := m.elements("enroll_request")
	org := "[ORG]"
	if req.LongName != "" {
		org = rubyInspect(req.LongName)
	}
	name := requesterName(req)
	if name == "" {
		name = "[NAME]"
	}
	comments := "[NONE]"
	if strings.TrimSpace(req.Notes) != "" {
		comments = strings.Join(reNoteLines.Split(req.Notes, -1), Paragraph)
	}
	var paras []string
	for p := range strings.SplitSeq(comments, Paragraph) {
		paras = append(paras, htmlParagraph(p))
	}
	link := func(u string) template.HTML {
		a := html.EscapeString(u)
		return template.HTML(`<a target="_top" href="` + a + `">` + a + `</a>`) //nolint:gosec // escaped above
	}
	msg, err := m.render("enroll_request.html", map[string]any{
		"Org":      org,
		"Name":     name,
		"Show":     link(req.ShowURL),
		"List":     link(req.ListURL),
		"Comments": template.HTML(strings.Join(paras, "\n")), //nolint:gosec // escaped by htmlParagraph
	}, e)
	if err != nil {
		return Message{}, err
	}
	msg.To = JoinAddresses(opt.To)
	if msg.To == "" {
		msg.To = m.EnrollEmail
	}
	msg.CC = JoinAddresses(opt.CC)
	msg.BCC = JoinAddresses(opt.BCC)
	msg.From = opt.From
	if msg.From == "" {
		msg.From = m.EnrollEmail
		if headerSafe(req.Email) && strings.Contains(req.Email, "@") {
			msg.ReplyTo = req.Email
		}
	}
	base := e.Subject
	if req.LongName != "" {
		base = strings.Join(nonBlank(e.Subject, req.LongName), " - ")
	}
	msg.Subject = subject(opt, e, base)
	return msg, nil
}

func nonBlank(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// requesterName is EnrollmentMailer#name_from: "email (First Last)".
func requesterName(req Request) string {
	name := strings.Join(nonBlank(strings.TrimSpace(req.FirstName), strings.TrimSpace(req.LastName)), " ")
	addr := strings.TrimSpace(req.Email)
	switch {
	case name != "" && addr != "":
		return addr + " (" + name + ")"
	case addr != "":
		return addr
	}
	return name
}

// rubyInspect is String#inspect for display text.
func rubyInspect(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// blockElements are Sanitize::Config::DEFAULT[:whitespace_elements], each
// followed by a paragraph break in the text format
// (ApplicationMailer#sanitize).
var blockElements = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "br": true, "dd": true,
	"div": true, "dl": true, "dt": true, "footer": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hgroup": true, "hr": true, "li": true,
	"nav": true, "ol": true, "p": true, "pre": true, "section": true, "ul": true,
}

var reParagraphs = regexp.MustCompile(`\n\s*\n`)

// AsText is ApplicationMailer#as_text / #render_as_text: HTML converted to
// plain text with paragraphs separated by blank lines and lines wrapped at
// [Width] characters.
func AsText(src string) string {
	var b strings.Builder
	nodes, err := xhtml.ParseFragment(strings.NewReader(src), &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return ""
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			b.WriteString(n.Data)
		case xhtml.ElementNode, xhtml.DocumentNode:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			if blockElements[n.Data] {
				b.WriteString(Paragraph)
			}
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	var parts []string
	for _, p := range reParagraphs.Split(b.String(), -1) {
		if w := WrapLines(p, Width); w != "" {
			parts = append(parts, w)
		}
	}
	return strings.Join(parts, Paragraph)
}

// WrapLines is ApplicationMailer#wrap_lines: words re-flowed into lines of
// at most width characters.
func WrapLines(text string, width int) string {
	var lines [][]string
	lines = append(lines, nil)
	chars := 0
	for _, word := range strings.Fields(text) {
		n := len([]rune(word))
		if chars+n > width {
			lines = append(lines, nil)
			chars = 0
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], word)
		chars += n + 1
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.TrimRight(strings.Join(l, " "), " "))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
