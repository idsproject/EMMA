package handler

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/recaptcha"
	"github.com/idsproject/emma/internal/views/enrollment"
	"github.com/idsproject/emma/internal/views/model"
	"github.com/idsproject/emma/internal/web"
)

// EnrollmentHandler translates EnrollmentController ("/enrollment" pages)
// with EnrollmentConcern and RecaptchaHelper.
type EnrollmentHandler struct {
	crud
}

// NewEnrollmentHandler returns the EnrollmentController handler.
func NewEnrollmentHandler(d *Deps) *EnrollmentHandler {
	return &EnrollmentHandler{crud{Deps: d, scope: enrollment.Controller, builder: d.Enrollments, fallback: paths.EnrollmentIndex()}}
}

// Routes registers the EnrollmentController routes (config/routes.rb).
func (h *EnrollmentHandler) Routes(r chi.Router, page func(action string) func(http.Handler) http.Handler) {
	r.With(page("index")).Get("/enrollment", h.Index)
	r.With(page("index")).Get("/enrollment/index", h.Index)
	r.With(page("show_select")).Get("/enrollment/show_select", h.MenuSelect("show"))
	r.With(page("show")).Get("/enrollment/show", h.Show)
	r.With(page("show")).Get("/enrollment/show/{id}", h.Show)
	r.With(page("new")).Get("/enrollment/new", h.New)
	for _, m := range []string{http.MethodPut, http.MethodPatch, http.MethodPost} {
		r.With(page("create")).Method(m, "/enrollment/create", http.HandlerFunc(h.Create))
	}
	r.With(page("edit_select")).Get("/enrollment/edit_select", h.MenuSelect("edit"))
	r.With(page("edit")).Get("/enrollment/edit", h.Edit)
	r.With(page("edit")).Get("/enrollment/edit/{id}", h.Edit)
	for _, m := range []string{http.MethodPut, http.MethodPatch} {
		r.With(page("update")).Method(m, "/enrollment/update/{id}", http.HandlerFunc(h.Update))
	}
	r.With(page("delete_select")).Get("/enrollment/delete_select", h.MenuSelect("delete"))
	r.With(page("delete")).Get("/enrollment/delete", h.Delete)
	r.With(page("delete")).Get("/enrollment/delete/{id}", h.Delete)
	r.With(page("destroy")).Delete("/enrollment/destroy/{id}", h.Destroy)
	r.With(page("finalize")).Post("/enrollment/finalize", h.Finalize)
	r.Get("/enroll", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, paths.NewEnrollment(), http.StatusMovedPermanently)
	})
}

// anonOps are EnrollmentController::ANON_OPS (no authenticate_admin!).
var anonOps = []string{"new", "create"}

// prepare runs the EnrollmentController callbacks: authenticate_admin!
// (except for new/create) and `authorize_resource` (Enrollment). It
// reports false when a response has been sent; id is nil for an anonymous
// requester of new/create.
func (h *EnrollmentHandler) prepare(w http.ResponseWriter, r *http.Request) (*auth.Identity, bool) {
	action := web.RouteOf(r).Action
	id := auth.IdentityOf(r)
	if !slices.Contains(anonOps, action) {
		if id = h.Guards.AuthenticateAdmin(w, r, action); id == nil {
			return nil, false
		}
	}
	can := false
	if id != nil {
		can = id.Can(action, authz.ModelSubject(authz.Enrollment))
	} else {
		can = authz.New(h.Roles, nil).Can(action, authz.ModelSubject(authz.Enrollment))
	}
	if !can {
		h.accessDenied(w, r, authz.UnauthorizedMessage(h.Store, action, authz.Enrollment))
		return nil, false
	}
	return id, true
}

// ident is ModelConcern#identifier for enrollments.
func (h *EnrollmentHandler) ident(r *http.Request) string {
	p := params(r, "enrollment")
	for _, v := range []string{first(p["selected"]), first(p["enrollment_id"]), chi.URLParam(r, "id"), first(p["id"])} {
		if ids := identifierList(v, 0); len(ids) > 0 {
			return ids[0]
		}
	}
	return ""
}

// notFound is config_term(:enrollment, :not_found, id:).
func (h *EnrollmentHandler) notFound(ident string) error {
	return msgError(h.Store.ConfigTerm(map[string]any{"id": ident}, "enrollment", "not_found"))
}

// findRecord is ModelConcern#find_record (Enrollment.find_record).
func (h *EnrollmentHandler) findRecord(ctx context.Context, ident string) (*data.Enrollment, error) {
	e, err := h.Models.Enrollments.InstanceFor(ctx, ident)
	if errors.Is(err, data.ErrRecordNotFound) {
		return nil, nil
	}
	return e, err
}

// Index is EnrollmentController#index (GET /enrollment): the list of
// enrollment requests (HTML, JSON or XML).
func (h *EnrollmentHandler) Index(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	format, ok := orgsFormat(w, r)
	if !ok {
		return
	}
	if h.ident(r) != "" {
		h.Redirector.Redirect(w, r, paths.ShowEnrollment(""), http.StatusFound)
		return
	}
	list, err := h.Models.Enrollments.List(r.Context())
	if err != nil {
		h.errorResponse(w, r, err, "")
		return
	}
	switch format {
	case web.FormatJSON:
		out := make([]any, 0, len(list))
		for i := range list {
			out = append(out, enrollment.JSON(&list[i], gateway.BaseURL(r)))
		}
		_ = web.JSON(w, http.StatusOK, out)
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("enrollments")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		b.Tag("count", len(list))
		for i := range list {
			enrollment.XML(b, &list[i])
		}
		b.Close("enrollments")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		title := h.builder.Config.PageTitle("index", "")
		total := len(list)
		recs := make([]model.Record, 0, len(list))
		for i := range list {
			recs = append(recs, enrollment.Record{Enrollment: &list[i]})
		}
		heading := h.heading("index", title, &total)
		if searchQuery(r) {
			heading.Unit = "matches"
		}
		page := &model.IndexPage{
			Heading: heading,
			Texts:   h.builder.Texts("index", nil, "description", "directions"),
			Table:   h.builder.NewTable(id, recs, paths.EnrollmentIndex(), title),
			Notes:   h.builder.Texts("index", nil, "notes"),
			Actions: h.builder.ActionLinks(id, "index"),
		}
		h.render(w, r, http.StatusOK, id, title, model.Index(page))
	}
}

// Show is EnrollmentController#show (GET /enrollment/show/(:id)).
func (h *EnrollmentHandler) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	ident := h.ident(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.ShowSelectEnrollment(), http.StatusFound)
		return
	}
	format, ok := orgsFormat(w, r)
	if !ok {
		return
	}
	e, err := h.findRecord(r.Context(), ident)
	if err == nil && e == nil {
		err = h.notFound(ident)
	}
	if err != nil {
		h.errorResponse(w, r, err, "")
		return
	}
	switch format {
	case web.FormatJSON:
		_ = web.JSON(w, http.StatusOK, enrollment.JSON(e, gateway.BaseURL(r)))
	case web.FormatXML:
		b := web.NewXMLBuilder()
		b.Open("enrollments")
		b.Tag("timestamp", time.Now().Format(time.RFC3339))
		enrollment.XML(b, e)
		b.Close("enrollments")
		_ = web.XML(w, http.StatusOK, b.Bytes())
	default:
		title := h.builder.Config.PageTitle("show", model.Quoted(e.LongName))
		page := &model.ShowPage{
			Model:   enrollment.Controller,
			Heading: h.heading("show", title, nil),
			Texts:   h.builder.Texts("show", nil, "description", "directions"),
			Pairs:   h.builder.NewPairs(id, enrollment.Record{Enrollment: e}, "show", 0),
			After:   h.finalizeButton(r, e),
			Notes:   h.builder.Texts("show", nil, "notes"),
			Actions: h.builder.ActionLinks(id, "show"),
		}
		h.render(w, r, http.StatusOK, id, title, model.Show(page))
	}
}

// accountMailParams are AccountMailer::URL_PARAMETERS (:welcome and
// ApplicationMailer::MAIL_OPT).
var accountMailParams = []string{"welcome", "to", "from", "subject", "cc", "bcc"}

// finalizeButton is EnrollmentDecorator#finalize_button: a button_to
// finalize_enrollment_path(id:) passing the AccountMailer URL parameters
// when "welcome" is given.
func (h *EnrollmentHandler) finalizeButton(r *http.Request, e *data.Enrollment) templ.Component {
	cfg := h.builder.Config
	q := url.Values{"id": {strconv.FormatInt(e.ID, 10)}}
	if r.URL.Query().Has("welcome") {
		for _, k := range accountMailParams {
			if v := r.URL.Query().Get(k); v != "" {
				q.Set(k, v)
			}
		}
	}
	return model.ButtonTo(cfg.ActionText("finalize", "label"), paths.FinalizeEnrollment(q), "finalize-button",
		cfg.ActionText("finalize", "tooltip"), h.Layout.CSRF.Token(r))
}

// MenuSelect is EnrollmentController#show_select / #edit_select /
// #delete_select: a menu of the enrollment requests (by name).
func (h *EnrollmentHandler) MenuSelect(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.prepare(w, r)
		if !ok {
			return
		}
		if !htmlFormat(r) {
			h.missingTemplate(w, r, "enrollment/"+target+"_select")
			return
		}
		list, err := h.Models.Enrollments.ListByName(r.Context())
		if err != nil {
			h.fallbackError(w, r, err)
			return
		}
		opts := make([]model.Option, 0, len(list))
		for i := range list {
			opts = append(opts, model.Option{Value: strconv.FormatInt(list[i].ID, 10), Label: data.EnrollmentLabel(&list[i])})
		}
		action := web.RouteOf(r).Action
		title := h.builder.Config.PageTitle(action, "")
		page := &model.MenuPage{
			Heading: h.heading(action, title, nil),
			Texts:   h.builder.Texts(action, nil),
			Action:  "/enrollment/" + target,
			MenuID:  "id-" + randomHex(),
			Prompt:  h.Store.ConfigTerm(nil, "enrollment", "select"),
			Options: opts,
			Actions: h.builder.ActionLinks(id, action),
		}
		h.render(w, r, http.StatusOK, id, title, model.Menu(page))
	}
}

// enrollmentInput returns the enrollment attributes of the request
// (current_params; "org_users[<subfield>]" parameters form the user entry).
// "admin_notes" is accepted only from administrators.
func enrollmentInput(r *http.Request, admin bool) (data.EnrollmentInput, bool) {
	attr := modelParams(r, "enrollment")
	var in data.EnrollmentInput
	present := false
	set := func(dst **string, k string) {
		if v, ok := attr[k]; ok {
			*dst = &v
			present = true
		}
	}
	set(&in.ShortName, "short_name")
	set(&in.LongName, "long_name")
	set(&in.IPDomain, "ip_domain")
	set(&in.RequestNotes, "request_notes")
	if admin {
		set(&in.AdminNotes, "admin_notes")
	}
	if v, ok := attr["org_users"]; ok {
		in.OrgUsers, in.HasOrgUsers = data.NormalizeUsersText(v), true
	} else {
		u := data.NewOrgUser()
		for _, sf := range model.UserSubfields {
			if v, ok := attr["org_users["+sf.Name+"]"]; ok {
				u.Set(sf.Name, v)
			}
		}
		if !u.Empty() {
			in.OrgUsers, in.HasOrgUsers = data.NormalizeUserFields(u), true
		}
	}
	if in.HasOrgUsers {
		present = true
	}
	return in, present
}

// formPage renders app/views/enrollment/{new,edit}.
func (h *EnrollmentHandler) formPage(w http.ResponseWriter, r *http.Request, status int, id *auth.Identity, e *data.Enrollment, edit bool) {
	cfg := h.builder.Config
	action := "new"
	target := paths.CreateEnrollment()
	title := cfg.PageTitle("new", "")
	if edit {
		action = "edit"
		target = paths.UpdateEnrollment(strconv.FormatInt(e.ID, 10))
		title = cfg.PageTitle("edit", model.Quoted(e.LongName))
	}
	rec := enrollment.Record{Enrollment: e}
	in := model.FormInput{
		Record: rec,
		Edit:   edit,
		URL:    target,
		CSRF:   h.Layout.CSRF.Token(r),
		Hidden: append([]model.Hidden{{Name: "redirect", Value: formRedirect(r)}}, mailHidden(r, "ticket")...),
	}
	var scripts []string
	if !edit && h.Recaptcha.Active(id.Administrator()) {
		in.Recaptcha = h.Recaptcha.Tags()
		scripts = append(scripts, h.Recaptcha.ScriptURL)
	}
	page := &model.FormPage{
		Heading: h.heading(web.RouteOf(r).Action, title, nil),
		Texts:   h.mailingListTexts(h.builder.Texts(action, map[string]any{"mailing_list_email": mailingListMarker}, "description", "directions")),
		Form:    h.builder.NewForm(id, in, rec.Subfields),
	}
	if !edit {
		if !h.Config.IsProduction() {
			if a := h.builder.Alert(action, "enroll_production", map[string]any{"production_enroll_link": h.productionEnrollLink()}); a != nil {
				page.After = append(page.After, *a)
			}
		}
		page.After = append(page.After, h.builder.Texts(action, nil, "notes")...)
	}
	h.render(w, r, status, id, title, model.FormView(page), scripts...)
}

// mailingListMarker stands for %{mailing_list_email} in the page texts until
// mailingListTexts replaces it.
const mailingListMarker = "\x00mailing-list\x00"

// mailingListSentence matches the sentence holding the marker ("You will
// also be subscribed to the ... email list, if you are not already.").
var mailingListSentence = regexp.MustCompile(`\s*[^.>]*\x00mailing-list\x00[^.<]*\.`)

// mailingListTexts puts the MAILING_LIST_EMAIL link in place of the marker;
// while MAILING_LIST_EMAIL is unset the sentence that mentions the list is
// left out (the locale value names UVA's list, which IDS Network does not
// run).
func (h *EnrollmentHandler) mailingListTexts(texts []model.Text) []model.Text {
	for i := range texts {
		if h.MailingListEmail == "" {
			texts[i].Text = mailingListSentence.ReplaceAllString(texts[i].Text, "")
			continue
		}
		ml := html.EscapeString(h.MailingListEmail)
		link := `<a href="mailto:` + ml + `">` + ml + `</a>`
		if !texts[i].HTML {
			link = h.MailingListEmail
		}
		texts[i].Text = strings.ReplaceAll(texts[i].Text, mailingListMarker, link)
	}
	return texts
}

// productionEnrollLink is EnrollmentHelper#production_enroll_link.
func (h *EnrollmentHandler) productionEnrollLink() string {
	label := h.Store.ConfigTerm(nil, "enrollment", "enroll", "production", "link")
	href := strings.TrimSuffix(h.Config.ProductionURL, "/") + paths.Enroll()
	return `<a data-turbolinks="false" class="enroll-link production" rel="noopener" href="` +
		html.EscapeString(href) + `">` + html.EscapeString(label) + `</a>`
}

// New is EnrollmentController#new (anyone may request enrollment).
func (h *EnrollmentHandler) New(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "enrollment/new")
		return
	}
	e := &data.Enrollment{}
	in, _ := enrollmentInput(r, id.Administrator())
	h.Models.Enrollments.Assign(e, in)
	h.formPage(w, r, http.StatusOK, id, e, false)
}

// checkUnique is EnrollmentConcern#check_unique: neither an organization
// nor another enrollment request may have the same long_name or
// short_name.
func (h *EnrollmentHandler) checkUnique(ctx context.Context, values map[string]string, current *data.Enrollment) error {
	for _, k := range []string{"long_name", "short_name"} {
		v, ok := values[k]
		if !ok {
			continue
		}
		if current != nil {
			cur := current.LongName
			if k == "short_name" {
				cur = current.ShortName
			}
			if cur != nil && strings.EqualFold(v, *cur) {
				continue
			}
		}
		org, err := h.Models.Orgs.NameTaken(ctx, k, v)
		if err != nil {
			return err
		}
		enr, err := h.Models.Enrollments.NameTaken(ctx, k, v)
		if err != nil {
			return err
		}
		if org || enr {
			return errSubmit{msg: fmt.Sprintf("There is already an organization with %s %s", k, strconv.Quote(v))}
		}
	}
	return nil
}

// enrollmentLimited applies the enrollment request rate limit (an addition
// beyond the Rails application): too many requests from one client IP
// answer 429 with Retry-After.
func (h *EnrollmentHandler) enrollmentLimited(w http.ResponseWriter, r *http.Request, id *auth.Identity) bool {
	if h.EnrollLimiter == nil || id.Administrator() {
		return false
	}
	ok, retry := h.EnrollLimiter.Allow("ip:" + gateway.ClientOf(r).IP)
	if ok {
		return false
	}
	h.logger(r).Warn("enrollment rate limit exceeded", "path", r.URL.Path)
	w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
	msg := "Too many attempts. Please wait and try again later."
	if !htmlFormat(r) || web.IsXHR(r) {
		h.failurePage(w, r, msgError(msg), http.StatusTooManyRequests)
		return true
	}
	web.FlashOf(r).Now(web.FlashAlert, web.FlashText(msg))
	h.formPage(w, r, http.StatusTooManyRequests, id, &data.Enrollment{}, false)
	return true
}

// Create is EnrollmentController#create (with EnrollmentConcern
// #create_record): reCAPTCHA verification for non-administrators, then the
// request is saved and (per the "ticket" parameter) a help ticket email is
// sent to ENROLL_EMAIL.
func (h *EnrollmentHandler) Create(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	if h.enrollmentLimited(w, r, id) {
		return
	}
	redir := h.postRedirect(r, paths.Welcome())
	in, _ := enrollmentInput(r, id.Administrator())
	e, err := h.createRecord(r, id, in)
	if err != nil {
		var submit errSubmit
		if errors.As(err, &submit) && redir != "" {
			redir = h.newWithParams(r)
		}
		var denied errAccessDenied
		if errors.As(err, &denied) {
			redir = redirectParam(r)
		}
		h.postError(w, r, err, redir)
		return
	}
	if h.sendHelpTicket(r) {
		h.enrollmentTicket(r, id, e)
	}
	if web.IsXHR(r) {
		_ = web.JSON(w, http.StatusOK, enrollment.JSON(e, gateway.BaseURL(r)))
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.EnrollmentLabel(e))
}

// newWithParams is `redir_params(action: :new)`: the new-request form with
// the submitted values, so that nothing has to be entered again.
func (h *EnrollmentHandler) newWithParams(r *http.Request) string {
	q := url.Values{}
	for k, v := range params(r, "") {
		if slices.Contains([]string{"_method", "authenticity_token", "commit", recaptcha.ResponseParam, "modal", "redirect", "utf8"}, k) {
			continue
		}
		q[k] = v
	}
	if enc := q.Encode(); enc != "" {
		return paths.NewEnrollment() + "?" + enc
	}
	return paths.NewEnrollment()
}

func (h *EnrollmentHandler) createRecord(r *http.Request, id *auth.Identity, in data.EnrollmentInput) (*data.Enrollment, error) {
	ctx := r.Context()
	if h.Recaptcha.Active(id.Administrator()) {
		token := first(params(r, "")[recaptcha.ResponseParam])
		if err := h.Recaptcha.Verify(ctx, token, gateway.ClientOf(r).IP); err != nil {
			h.logger(r).Info("reCAPTCHA verification failed", "err", err)
			msg := recaptcha.MsgVerificationFailed
			if errors.Is(err, recaptcha.ErrUnreachable) {
				msg = recaptcha.MsgUnreachable
			}
			return nil, errSubmit{msg: msg}
		}
	}
	if len(in.OrgUsers) == 0 {
		return nil, errSubmit{msg: "No contact information given"}
	}
	names := data.OrgAttr{}
	if in.LongName != nil {
		names["long_name"] = *in.LongName
	}
	if in.ShortName != nil {
		names["short_name"] = *in.ShortName
	}
	if err := data.NormalizeNames(names); err != nil {
		return nil, submitError(err)
	}
	if err := h.checkUnique(ctx, names, nil); err != nil {
		return nil, err
	}
	long, short := names["long_name"], names["short_name"]
	in.LongName, in.ShortName = &long, &short
	e := &data.Enrollment{}
	h.Models.Enrollments.Assign(e, in)
	return h.Models.Enrollments.Create(ctx, e)
}

// enrollmentTicket is MailConcern#generate_enrollment_ticket.
func (h *EnrollmentHandler) enrollmentTicket(r *http.Request, id *auth.Identity, e *data.Enrollment) {
	user := data.RequestingUser(e)
	base := gateway.BaseURL(r)
	req := mail.Request{
		LongName:  data.EnrollmentLabel(e),
		Email:     user.Get("email"),
		FirstName: user.Get("first_name"),
		LastName:  user.Get("last_name"),
		ShowURL:   base + paths.ShowEnrollment(strconv.FormatInt(e.ID, 10)),
		ListURL:   base + paths.EnrollmentIndex(),
	}
	if e.RequestNotes != nil {
		req.Notes = *e.RequestNotes
	}
	msg, err := h.Mails.RequestEmail(req, h.mailOptions(r, id, true))
	h.deliver(r, "EnrollmentMailer", "request_email", msg, err)
}

// Edit is EnrollmentController#edit (GET /enrollment/edit/(:id)).
func (h *EnrollmentHandler) Edit(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	ident := h.ident(r)
	if ident == "" {
		h.Redirector.Redirect(w, r, paths.EditSelectEnrollment(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "enrollment/edit")
		return
	}
	e, err := h.findRecord(r.Context(), ident)
	if err == nil && e == nil {
		err = h.notFound(ident)
	}
	if err != nil {
		h.errorResponse(w, r, err, paths.EditSelectEnrollment())
		return
	}
	h.formPage(w, r, http.StatusOK, id, e, true)
}

// Update is EnrollmentController#update (with EnrollmentConcern
// #update_record).
func (h *EnrollmentHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	redir := h.postRedirect(r, paths.EditSelectEnrollment())
	ctx := r.Context()
	ident := chi.URLParam(r, "id")
	if v := modelParams(r, "enrollment")["id"]; v != "" {
		ident = v
	}
	e, err := h.findRecord(ctx, ident)
	if err == nil && e == nil {
		err = h.notFound(ident)
	}
	if err != nil {
		h.postError(w, r, err, redirectParam(r))
		return
	}
	in, _ := enrollmentInput(r, id.Administrator())
	names := map[string]string{}
	if in.LongName != nil {
		names["long_name"] = strings.TrimSpace(*in.LongName)
	}
	if in.ShortName != nil {
		names["short_name"] = strings.TrimSpace(*in.ShortName)
	}
	if err := h.checkUnique(ctx, names, e); err != nil {
		h.postError(w, r, err, redirectParam(r))
		return
	}
	h.Models.Enrollments.Assign(e, in)
	updated, err := h.Models.Enrollments.Update(ctx, e)
	if err != nil {
		h.postError(w, r, err, redirectParam(r))
		return
	}
	if web.IsXHR(r) {
		_ = web.JSON(w, http.StatusOK, enrollment.JSON(updated, gateway.BaseURL(r)))
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, data.EnrollmentLabel(updated))
}

// Delete is EnrollmentController#delete (GET /enrollment/delete/(:id)).
func (h *EnrollmentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	raw := rawIdentifier(r, "enrollment")
	if raw == "" {
		h.Redirector.Redirect(w, r, paths.DeleteSelectEnrollment(), http.StatusFound)
		return
	}
	if !htmlFormat(r) {
		h.missingTemplate(w, r, "enrollment/delete")
		return
	}
	ctx := r.Context()
	items := identifierList(raw, 0)
	var list []data.Enrollment
	var err error
	if ids, ok := expandIDs(ctx, items, h.Models.Enrollments.MaxID); ok {
		list, err = h.Models.Enrollments.ListByIDs(ctx, ids)
	} else {
		var e *data.Enrollment
		if e, err = h.findRecord(ctx, raw); err == nil && e != nil {
			list = []data.Enrollment{*e}
		}
	}
	if err != nil {
		h.errorResponse(w, r, err, paths.DeleteSelectEnrollment())
		return
	}
	if len(list) == 0 && !strings.Contains(auth.PreviousOperationPath(r), "/destroy") {
		h.errorResponse(w, r, msgError(h.Store.ConfigTerm(map[string]any{"id": rubyArray(items)}, "enrollment", "no_match")), paths.DeleteSelectEnrollment())
		return
	}
	name := strings.Join(items, ", ")
	if len(list) == 1 {
		name = model.Quoted(list[0].LongName)
	}
	var selected []model.SelectedItem
	ids := make([]string, 0, len(list))
	for i := range list {
		e := &list[i]
		ids = append(ids, strconv.FormatInt(e.ID, 10))
		selected = append(selected, model.SelectedItem{
			Title:   h.Store.ConfigTerm(map[string]any{"item": e.ID}, "enrollment", "selected", "title"),
			PanelID: "selected-details-" + randomHex(),
			Row:     i,
			ListID:  "enrollment-" + strconv.FormatInt(e.ID, 10),
			Pairs:   h.builder.NewPairs(id, enrollment.Record{Enrollment: e}, "delete", i+1),
		})
	}
	h.deletePage(w, r, id, name, selected, paths.DestroyEnrollment(strings.Join(ids, ",")))
}

// Destroy is EnrollmentController#destroy (DELETE /enrollment/destroy/:id).
func (h *EnrollmentHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	_, ok := h.prepare(w, r)
	if !ok {
		return
	}
	redir := h.postRedirect(r, paths.DeleteSelectEnrollment())
	ctx := r.Context()
	var done, fails []string
	for _, item := range identifierList(chi.URLParam(r, "id"), 0) {
		n, ok := data.PositiveID(reLeadingInt.FindString(item))
		if !ok {
			continue
		}
		e, err := h.Models.Enrollments.Get(ctx, n)
		switch {
		case errors.Is(err, data.ErrRecordNotFound):
		case err != nil:
			h.postError(w, r, err, redir)
			return
		default:
			if deleted, err := h.Models.Enrollments.Delete(ctx, e.ID); err != nil || !deleted {
				fails = append(fails, data.EnrollmentLabel(e))
			} else {
				done = append(done, data.EnrollmentLabel(e))
			}
		}
	}
	if len(fails) > 0 {
		h.postError(w, r, errSubmit{msg: "destroy: " + strings.Join(fails, "; ")}, redir)
		return
	}
	h.postSuccess(w, r, http.StatusOK, redir, done...)
}

// Finalize is EnrollmentController#finalize (POST /enrollment/finalize):
// the request becomes a new Org with its User(s) and is removed; with
// "welcome" the new users get their welcome emails.
func (h *EnrollmentHandler) Finalize(w http.ResponseWriter, r *http.Request) {
	id, ok := h.prepare(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ident := h.ident(r)
	e, err := h.findRecord(ctx, ident)
	if err == nil && e == nil {
		err = h.notFound(ident)
	}
	if err != nil {
		h.postError(w, r, err, redirectParam(r))
		return
	}
	res, skipped, err := h.Models.Enrollments.Complete(ctx, e)
	if err != nil {
		h.postError(w, r, err, redirectParam(r))
		return
	}
	for _, s := range skipped {
		h.logger(r).Warn("complete_enrollment: user not created", "user", s)
	}
	if len(res.Users) > 0 && h.sendWelcomeEmail(r) {
		h.generateNewOrgEmails(r, id, res.Users)
	}
	if web.IsXHR(r) {
		_ = web.JSON(w, http.StatusOK, enrollment.JSON(e, gateway.BaseURL(r)))
		return
	}
	h.postSuccess(w, r, http.StatusOK, paths.EnrollmentIndex(), data.EnrollmentLabel(e))
}
