package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/auth/ratelimit"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/jobs"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/recaptcha"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/web"
)

// OrgDeps are the Orgs and enrollment slice dependencies of the handlers.
type OrgDeps struct {
	Orgs        *model.Builder
	Enrollments *model.Builder
	// Mailer renders the AccountMailer and EnrollmentMailer messages.
	Mails *mail.Mailer
	// Deliver is `deliver_later` (MailerJob).
	Deliver jobs.Deliverer
	// Recaptcha verifies the public enrollment form.
	Recaptcha *recaptcha.Verifier
	// EnrollLimiter throttles POST /enrollment/create per client IP.
	EnrollLimiter *ratelimit.Limiter
	// MailingListEmail and MailingListSite are Emma::Project
	// MAILING_LIST_EMAIL and MAILING_LIST_SITE.
	MailingListEmail string
	MailingListSite  string
}

// crud holds the ModelConcern / ResponseConcern behavior shared by the
// OrgController and EnrollmentController handlers.
type crud struct {
	*Deps
	// scope is the flash I18n scope (the controller name).
	scope string
	// builder renders the model pages.
	builder *model.Builder
	// fallback is ResponseConcern#default_fallback_location.
	fallback string
}

// errAccessDenied / errSubmit are shared with AccountHandler (account.go).

// render renders content in the layout with the controller's page controls.
func (c *crud) render(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, title string, content templ.Component, scripts ...string) {
	action := web.RouteOf(r).Action
	opt := layout.Options{Title: title, PageControls: c.builder.PageControls(id, action), Scripts: scripts}
	c.renderPage(w, r, status, opt, content)
}

// heading is the page heading with the controller's help popup.
func (c *crud) heading(action, title string, count *int) model.Heading {
	topic := c.scope
	if topic == "org" {
		topic = "organization"
	}
	switch {
	case action == "index":
		action = ""
	case action == "show" && c.scope == "org":
		// OrgDecorator#help_topic gives the show page the list_org topic.
		action = "list_org"
	}
	return model.Heading{Title: title, Count: count, Unit: "total", Help: c.Layout.HelpPopup(topic, action)}
}

// fallbackError is SessionConcern#fallback_error_handler.
func (c *crud) fallbackError(w http.ResponseWriter, r *http.Request, err error) {
	c.logger(r).Warn(c.scope+" request failed", "err", err)
	msg := err.Error()
	switch {
	case web.Format(r) == web.FormatJSON || web.Format(r) == web.FormatXML:
		errorBody(w, r, http.StatusNotFound, "ERROR", msg)
	case r.Method != http.MethodGet:
		web.FlashOf(r).Set(web.FlashAlert, web.FlashText(msg))
		c.redirectBack(w, r, paths.Root(), http.StatusFound)
	default:
		web.FlashOf(r).Now(web.FlashAlert, web.FlashLines(msg))
		c.renderPage(w, r, http.StatusNotFound, layout.Options{Title: msg}, model.TextsView(nil))
	}
}

// failureStatus is ResponseConcern#failure_status: JSON/XML bodies, an XHR
// flash header, or a flash.now message on HTML pages (it returns false when
// the caller must render the page).
func (c *crud) failureStatus(w http.ResponseWriter, r *http.Request, err error, status int) bool {
	msg := err.Error()
	switch {
	case web.Format(r) == web.FormatJSON || web.Format(r) == web.FormatXML:
		errorBody(w, r, status, "error", msg)
		return true
	case web.IsXHR(r):
		w.Header().Set("X-Flash-Message", msg)
		w.WriteHeader(status)
		return true
	}
	c.flashNowFailure(r, c.scope, web.RouteOf(r).Action, msg)
	return false
}

// failurePage is failure_status followed by rendering an empty page.
func (c *crud) failurePage(w http.ResponseWriter, r *http.Request, err error, status int) {
	if !c.failureStatus(w, r, err, status) {
		c.renderPage(w, r, status, layout.Options{Title: err.Error()}, model.TextsView(nil))
	}
}

// missingTemplate answers a format the action has no template for
// (ActionView::MissingTemplate rescued by failure_status: 404).
func (c *crud) missingTemplate(w http.ResponseWriter, r *http.Request, name string) {
	c.failurePage(w, r, msgError("Missing template "+name), http.StatusNotFound)
}

// errorResponse is ResponseConcern#error_response.
func (c *crud) errorResponse(w http.ResponseWriter, r *http.Request, err error, redirect string) {
	if isModal(r) || !htmlFormat(r) || web.IsXHR(r) {
		c.failurePage(w, r, err, http.StatusNotFound)
		return
	}
	c.flashFailure(r, c.scope, web.RouteOf(r).Action, err.Error())
	var denied errAccessDenied
	if errors.As(err, &denied) {
		if redirect == "" {
			redirect = paths.Welcome()
		}
		c.Redirector.Redirect(w, r, redirect, http.StatusFound)
		return
	}
	if redirect == "" {
		redirect = c.fallback
	}
	c.redirectBack(w, r, redirect, http.StatusFound)
}

// postRedirect is ResponseConcern#post_redirect: params[:redirect] (this
// site only), else fallback, else the default location; "" unless HTML.
func (c *crud) postRedirect(r *http.Request, fallback string) string {
	if !htmlFormat(r) {
		return ""
	}
	if p := redirectParam(r); p != "" {
		return p
	}
	if fallback != "" {
		return fallback
	}
	return c.fallback
}

// postSuccess is post_response for success: the success flash with the item
// names, then a redirect (302 for GET/POST, 303 otherwise), or 204 without
// a redirect target.
func (c *crud) postSuccess(w http.ResponseWriter, r *http.Request, status int, redirect string, names ...string) {
	meth := web.RouteOf(r).Action
	if web.IsXHR(r) {
		if len(names) > 0 {
			w.Header().Set("X-Flash-Message", strings.Join(names, "\n"))
		}
		w.WriteHeader(status)
		return
	}
	if len(names) > 0 {
		c.flashSuccess(r, c.scope, meth, names...)
	}
	if redirect != "" {
		c.Redirector.Redirect(w, r, redirect, redirectStatus(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// postError is post_response for a failure (status :forbidden for
// CanCan::AccessDenied, :conflict for Record::SubmitError, :bad_request
// otherwise). Without an HTML redirect target the error escapes the action
// and is answered by the rescue_from handlers.
func (c *crud) postError(w http.ResponseWriter, r *http.Request, err error, redirect string) {
	meth := web.RouteOf(r).Action
	var denied errAccessDenied
	var submit errSubmit
	var dsubmit data.SubmitError
	isSubmit := errors.As(err, &submit) || errors.As(err, &dsubmit)
	msg := errorMessage(err)
	if web.IsXHR(r) {
		w.Header().Set("X-Flash-Message", msg)
		switch {
		case errors.As(err, &denied):
			w.WriteHeader(http.StatusForbidden)
		case isSubmit:
			w.WriteHeader(http.StatusConflict)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	}
	if redirect != "" && htmlFormat(r) {
		c.flashFailure(r, c.scope, meth, msg)
		c.Redirector.Redirect(w, r, redirect, redirectStatus(r))
		return
	}
	switch {
	case errors.As(err, &denied):
		if htmlFormat(r) {
			c.flashFailure(r, c.scope, meth, msg)
			c.Redirector.Redirect(w, r, paths.Welcome(), redirectStatus(r))
			return
		}
		errorBody(w, r, http.StatusUnauthorized, "error", msg)
	case !htmlFormat(r):
		errorBody(w, r, http.StatusNotFound, "ERROR", msg)
	default:
		c.fallbackError(w, r, err)
	}
}

// ===========================================================================
// MailConcern
// ===========================================================================

// mailParameter is MailConcern#mail_parameter?: in production mail is sent
// unless the parameter is false; elsewhere only if it is true.
func (d *Deps) mailParameter(r *http.Request, name string) bool {
	q := ""
	if v := params(r, "")[name]; len(v) > 0 {
		q = v[len(v)-1]
	}
	if d.Config.IsProduction() {
		return !config.IsFalse(q)
	}
	return config.IsTrue(q)
}

// mailOptions are `url_parameters.slice(*ApplicationMailer::MAIL_OPT)`.
//
// Only administrators may override message headers: in the Rails
// application any requester (including the anonymous enrollment form)
// could set to/from/cc/bcc/subject, which would let the service relay mail
// to arbitrary addresses.
func (d *Deps) mailOptions(r *http.Request, id *auth.Identity, withTo bool) mail.Options {
	if !id.Administrator() {
		return mail.Options{}
	}
	p := params(r, "")
	get := func(k string) string {
		if v := p[k]; len(v) > 0 {
			return strings.TrimSpace(v[len(v)-1])
		}
		return ""
	}
	o := mail.Options{From: get("from"), Subject: get("subject"), CC: get("cc"), BCC: get("bcc")}
	if withTo {
		o.To = get("to")
	}
	return o
}

// emailAddress is User#email_address.
func emailAddress(u *data.User) string {
	if u.PreferredEmail != nil && *u.PreferredEmail != "" {
		return *u.PreferredEmail
	}
	return u.Email
}

// deliver enqueues a rendered message (`deliver_later`); failures are
// logged, not reported to the requester.
func (d *Deps) deliver(r *http.Request, mailer, method string, msg mail.Message, err error) {
	ctx := context.WithoutCancel(r.Context())
	if err == nil {
		err = d.Deliver.DeliverLater(ctx, mailer, method, msg)
	}
	if err != nil {
		d.logger(r).Error("deliver_later failed", "mailer", mailer, "method", method, "err", err)
	}
}

// generateNewUserEmail is MailConcern#generate_new_user_email.
func (d *Deps) generateNewUserEmail(r *http.Request, id *auth.Identity, u *data.User) {
	msg, err := d.Mails.NewUserEmail(emailAddress(u), d.mailOptions(r, id, false))
	d.deliver(r, "AccountMailer", "new_user_email", msg, err)
}

// generateNewManEmail is MailConcern#generate_new_man_email.
func (d *Deps) generateNewManEmail(r *http.Request, id *auth.Identity, u *data.User) {
	msg, err := d.Mails.NewManEmail(emailAddress(u), d.mailOptions(r, id, false))
	d.deliver(r, "AccountMailer", "new_man_email", msg, err)
}

// generateNewOrgEmail is MailConcern#generate_new_org_email.
func (d *Deps) generateNewOrgEmail(r *http.Request, id *auth.Identity, u *data.User) {
	msg, err := d.Mails.NewOrgEmail(emailAddress(u), d.mailOptions(r, id, false))
	d.deliver(r, "AccountMailer", "new_org_email", msg, err)
}

// generateNewOrgEmails is MailConcern#generate_new_org_emails: a welcome
// email to every user of a new organization, and the new-organization email
// to its managers (to every user if none is a manager).
func (d *Deps) generateNewOrgEmails(r *http.Request, id *auth.Identity, users []data.User) {
	man := true
	for i := range users {
		if users[i].Role != nil && *users[i].Role == "manager" {
			man = false
		}
	}
	for i := range users {
		u := &users[i]
		if man || (u.Role != nil && *u.Role == "manager") {
			d.generateNewOrgEmail(r, id, u)
		}
		d.generateNewUserEmail(r, id, u)
	}
}

// sendWelcomeEmail is MailConcern#send_welcome_email?.
func (d *Deps) sendWelcomeEmail(r *http.Request) bool { return d.mailParameter(r, "welcome") }

// sendHelpTicket is MailConcern#send_help_ticket?.
func (d *Deps) sendHelpTicket(r *http.Request) bool { return d.mailParameter(r, "ticket") }

// expandIDs is Record::Identification#expand_ids: comma lists and ranges
// ("3-7", "-3", "3-", "*", "$") over a table whose highest id maxID
// returns. It returns false for a non-numeric identifier, which is then
// looked up by name.
func expandIDs(ctx context.Context, items []string, maxID func(context.Context) (int64, error)) ([]int64, bool) {
	var highest int64 = -1
	getMax := func() int64 {
		if highest < 0 {
			highest = 0
			if n, err := maxID(ctx); err == nil {
				highest = n
			}
		}
		return highest
	}
	var out []int64
	addRange := func(a, b int64) {
		a = max(a, 1)
		for i := a; i <= b && len(out) < 100000; i++ {
			out = append(out, i)
		}
	}
	for _, it := range items {
		it = strings.TrimSpace(it)
		switch {
		case it == "*":
			addRange(1, getMax())
		case it == "$":
			out = append(out, getMax())
		case reDigits.MatchString(it):
			n, _ := strconv.ParseInt(it, 10, 64)
			out = append(out, n)
		case reRange.MatchString(it):
			m := reRange.FindStringSubmatch(it)
			lo, hi := int64(1), getMax()
			if m[1] != "" {
				lo, _ = strconv.ParseInt(m[1], 10, 64)
			}
			if m[2] != "" && m[2] != "*" && m[2] != "$" {
				hi, _ = strconv.ParseInt(m[2], 10, 64)
			}
			addRange(lo, hi)
		default:
			return nil, false
		}
	}
	return out, true
}

// withoutFormatID is ParamsHelper#without_id for redirect_to: the query
// parameters minus :id, with the format suffix only when the request gave
// the format explicitly (params[:format]).
func withoutFormatID(r *http.Request, path string) string {
	q := r.URL.Query()
	q.Del("id")
	if f, ok := web.ExplicitFormat(r); ok && f != web.FormatHTML {
		path += "." + f
		q.Del("format")
	}
	if enc := q.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}
