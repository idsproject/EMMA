package handler

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/auth/oidc"
	"github.com/idsproject/emma/internal/auth/ratelimit"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/web"
)

// AuthDeps are the Auth slice dependencies of the handlers.
type AuthDeps struct {
	Auth     *auth.Authenticator
	Guards   auth.Guards
	Roles    *authz.Roles
	Accounts *account.Builder
	Mailer   mail.Sender
	// OIDC is nil unless OIDC_ENABLED=true.
	OIDC *oidc.Client
	// SignInLimiter throttles POST /users/sign_in and POST /users/password.
	SignInLimiter *ratelimit.Limiter
	// MailerSender is MAILER_SENDER.
	MailerSender string
}

// msgError is an error whose text is a configured (locale) message.
type msgError string

func (e msgError) Error() string { return string(e) }

// now returns the current time.
func (d *Deps) now() time.Time { return time.Now().UTC() }

// maxFormMemory bounds request bodies parsed for parameters.
const maxFormMemory = 1 << 20

// systemParams are ParamsHelper::IGNORED_PARAMS (with the form keys of
// ModelConcern::IGNORED_FORM_KEYS).
var systemParams = []string{
	"controller", "action", "format", "_method", "authenticity_token", "commit",
	"g-recaptcha-response", "modal", "redirect", "utf8",
	"page", "start", "offset", "limit", "field-group", "cancel",
}

// params returns the request parameters (query and body), with nested
// "<model>[field]" parameters flattened into the top level, as
// ModelConcern#current_params does with extract_model_data!.
func params(r *http.Request, model string) url.Values {
	out := url.Values{}
	for k, v := range r.URL.Query() {
		out[k] = v
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		ct := r.Header.Get("Content-Type")
		switch {
		case strings.HasPrefix(ct, "multipart/form-data"):
			if r.MultipartForm == nil {
				r.Body = http.MaxBytesReader(nil, r.Body, 8*maxFormMemory)
				_ = r.ParseMultipartForm(maxFormMemory) //nolint:gosec // G120: body bounded above
			}
			if r.MultipartForm != nil {
				for k, v := range r.MultipartForm.Value {
					out[k] = v
				}
			}
		default:
			if r.PostForm == nil {
				r.Body = http.MaxBytesReader(nil, r.Body, maxFormMemory)
				_ = r.ParseForm() //nolint:gosec // G120: body bounded by MaxBytesReader above
			}
			for k, v := range r.PostForm {
				out[k] = v
			}
		}
	}
	if model != "" {
		prefix := model + "["
		for k, v := range out {
			if strings.HasPrefix(k, prefix) && strings.HasSuffix(k, "]") {
				out[strings.TrimSuffix(strings.TrimPrefix(k, prefix), "]")] = v
				delete(out, k)
			}
		}
	}
	return out
}

// modelParams is ModelConcern#current_params: params without system keys
// and with blank values removed.
func modelParams(r *http.Request, model string) map[string]string {
	p := params(r, model)
	out := map[string]string{}
	for k, v := range p {
		if slices.Contains(systemParams, k) || len(v) == 0 {
			continue
		}
		val := strings.TrimSpace(v[len(v)-1])
		if val == "" {
			continue
		}
		out[k] = val
	}
	if sel, ok := out["selected"]; ok {
		out["id"] = sel
		delete(out, "selected")
	}
	return out
}

// identifierList is ParamsHelper#identifier_list: comma-separated values
// with CURRENT replaced by the current user's id.
func identifierList(raw string, current int64) []string {
	var out []string
	for v := range strings.SplitSeq(raw, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.EqualFold(v, currentID) && current != 0 {
			v = strconv.FormatInt(current, 10)
		}
		out = append(out, v)
	}
	return out
}

// currentID is ParamsHelper::CURRENT_ID.
const currentID = "CURRENT"

// flashTemplate is FlashHelper#flash_template for an AccountController-like
// scope: the first of emma.page.<scope>.action.<meth>.<topic>,
// emma.page.<scope>.<meth>.<topic>, ..., emma.error.<topic>, interpolated
// with %{name} (success) or %{error} (failure).
func (d *Deps) flashTemplate(scope, meth, topic, msg string) string {
	keys := []string{
		"emma.page." + scope + ".action." + meth + "." + topic,
		"emma.page." + scope + "." + meth + "." + topic,
		"emma.page." + scope + ".error." + topic,
		"emma.page." + scope + "." + topic,
		"emma.error." + scope + "." + meth + "." + topic,
		"emma.error." + meth + "." + topic,
		"emma.error." + scope + "." + topic,
		"emma.error." + topic,
	}
	key := "name"
	if topic == "failure" {
		key = "error"
	}
	if v, ok := d.Store.ConfigEntry(keys, map[string]any{key: msg}); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return msg
}

// flashSuccess is FlashHelper#flash_success (flash[:notice] for the next
// request).
func (d *Deps) flashSuccess(r *http.Request, scope, meth string, msgs ...string) {
	web.FlashOf(r).Set(web.FlashNotice, d.flashTemplate(scope, meth, "success", web.FlashLines(msgs...)))
}

// flashFailure is FlashHelper#flash_failure (flash[:alert] for the next
// request).
func (d *Deps) flashFailure(r *http.Request, scope, meth string, msgs ...string) {
	web.FlashOf(r).Set(web.FlashAlert, d.flashTemplate(scope, meth, "failure", web.FlashLines(msgs...)))
}

// flashNowFailure is FlashHelper#flash_now_failure (this response only).
func (d *Deps) flashNowFailure(r *http.Request, scope, meth string, msgs ...string) {
	web.FlashOf(r).Now(web.FlashAlert, d.flashTemplate(scope, meth, "failure", web.FlashLines(msgs...)))
}

// redirectBack is redirect_back_or_to: the same-site Referer, else fallback.
func (d *Deps) redirectBack(w http.ResponseWriter, r *http.Request, fallback string, status int) {
	if ref := auth.LocalPath(r, r.Referer()); ref != "" {
		fallback = ref
	}
	d.Redirector.Redirect(w, r, fallback, status)
}

// errorBody writes `render json: {error: msg}` / `render xml: {error: msg}`
// (SerializationConcern) with status.
func errorBody(w http.ResponseWriter, r *http.Request, status int, key, msg string) {
	if web.Format(r) == web.FormatXML {
		b := web.NewXMLBuilder()
		b.Tag(key, msg)
		_ = web.XML(w, status, b.Bytes())
		return
	}
	_ = web.JSON(w, status, map[string]string{key: msg})
}

// accessDenied is SessionConcern#access_denied_handler.
func (d *Deps) accessDenied(w http.ResponseWriter, r *http.Request, msg string) {
	switch web.Format(r) {
	case web.FormatJSON, web.FormatXML:
		errorBody(w, r, http.StatusUnauthorized, "error", msg)
	default:
		web.FlashOf(r).Set(web.FlashAlert, web.FlashText(msg))
		d.redirectBack(w, r, "/", http.StatusFound)
	}
}

// requireFormat answers 406 unless the request format is one of offered
// (respond_to); it returns the negotiated format.
func requireFormat(w http.ResponseWriter, r *http.Request, offered ...string) (string, bool) {
	f, ok := web.Negotiate(r, offered...)
	if !ok {
		web.NotAcceptable(w)
	}
	return f, ok
}

// htmlFormat reports whether the response is HTML (request.format.html?,
// including "*/*", which respond_to answers with the first format, HTML).
func htmlFormat(r *http.Request) bool {
	f := web.Format(r)
	return f == web.FormatHTML || f == web.FormatAny
}
