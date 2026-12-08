// Package recaptcha is RecaptchaHelper and the verification of the
// "recaptcha" gem: the reCAPTCHA v2 invisible widget on forms that require
// it (the public enrollment form) and the server-side siteverify call.
package recaptcha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Recaptcha::Configuration defaults ("free" reCAPTCHA).
const (
	DefaultScriptURL = "https://www.recaptcha.net/recaptcha/api.js"
	DefaultVerifyURL = "https://www.recaptcha.net/recaptcha/api/siteverify"
)

// ResponseParam is the form parameter holding the widget's token.
const ResponseParam = "g-recaptcha-response"

// Callback is the JavaScript function the widget calls after verification
// (app/assets/javascripts/feature/model-form.js successfulRecaptcha).
const Callback = "successfulRecaptcha"

// FormClass is BaseDecorator::Form::RECAPTCHA_FORM_CLASS: forms whose
// submission waits for reCAPTCHA (model-form.js RECAPTCHA_FORM_CLASS).
const FormClass = "recaptcha-verification"

// Recaptcha::Helpers::DEFAULT_ERRORS.
const (
	MsgVerificationFailed = "reCAPTCHA verification failed, please try again."
	MsgUnreachable        = "Oops, we failed to validate your reCAPTCHA response. Please try again."
)

// ErrFailed is returned when verification fails (the user sees
// MsgVerificationFailed).
var ErrFailed = errors.New("recaptcha: verification failed")

// ErrUnreachable is returned when the verification service cannot be
// reached.
var ErrUnreachable = errors.New("recaptcha: service unreachable")

// Verifier holds the site configuration (RECAPTCHA_SITE_KEY,
// RECAPTCHA_SECRET_KEY).
type Verifier struct {
	SiteKey   string
	SecretKey string
	ScriptURL string
	VerifyURL string
	Client    *http.Client
}

// New returns a verifier; it is inactive unless both keys are set.
func New(siteKey, secretKey string) *Verifier {
	return &Verifier{
		SiteKey:   siteKey,
		SecretKey: secretKey,
		ScriptURL: DefaultScriptURL,
		VerifyURL: DefaultVerifyURL,
		Client:    &http.Client{Timeout: 3 * time.Second},
	}
}

// Configured reports whether both keys are set (Recaptcha.skip_env? is
// false).
func (v *Verifier) Configured() bool {
	return v != nil && v.SiteKey != "" && v.SecretKey != ""
}

// Active is RecaptchaHelper#recaptcha_active?: reCAPTCHA applies to
// everyone except administrators, when it is configured.
func (v *Verifier) Active(administrator bool) bool {
	return !administrator && v.Configured()
}

// Tags are the invisible reCAPTCHA tags (RecaptchaHelper#recaptcha with
// RECAPTCHA_INVISIBLE; the script element goes in <head>).
func (v *Verifier) Tags() string {
	return `<div data-size="invisible" data-sitekey="` + html.EscapeString(v.SiteKey) +
		`" data-badge="inline" data-callback="` + Callback + `" class="g-recaptcha recaptcha recaptcha-invisible"></div>`
}

// reply is the siteverify response.
type reply struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify is verify_recaptcha: it posts the token to siteverify.
func (v *Verifier) Verify(ctx context.Context, token, remoteIP string) error {
	if strings.TrimSpace(token) == "" {
		return ErrFailed
	}
	form := url.Values{"secret": {v.SecretKey}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.VerifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("recaptcha: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := v.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	var r reply
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &r) != nil || !r.Success {
		return ErrFailed
	}
	return nil
}
