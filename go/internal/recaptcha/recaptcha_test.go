package recaptcha_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/idsproject/emma/internal/recaptcha"
)

// TestActive is RecaptchaHelper#recaptcha_active?: never for administrators
// or without keys.
func TestActive(t *testing.T) {
	if recaptcha.New("", "").Active(false) {
		t.Error("unconfigured reCAPTCHA must be inactive")
	}
	v := recaptcha.New("site", "secret")
	if !v.Active(false) || v.Active(true) {
		t.Error("configured reCAPTCHA applies to non-administrators only")
	}
}

// TestVerify checks the siteverify exchange.
func TestVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("secret") == "secret" && r.PostForm.Get("response") == "ok" && r.PostForm.Get("remoteip") == "1.2.3.4" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false}`))
	}))
	defer srv.Close()
	v := recaptcha.New("site", "secret")
	v.VerifyURL = srv.URL
	ctx := context.Background()
	if err := v.Verify(ctx, "ok", "1.2.3.4"); err != nil {
		t.Errorf("valid token: %v", err)
	}
	if err := v.Verify(ctx, "bad", "1.2.3.4"); !errors.Is(err, recaptcha.ErrFailed) {
		t.Errorf("invalid token: %v", err)
	}
	if err := v.Verify(ctx, "", ""); !errors.Is(err, recaptcha.ErrFailed) {
		t.Errorf("missing token: %v", err)
	}
	v.VerifyURL = "http://127.0.0.1:1/none"
	if err := v.Verify(ctx, "ok", ""); !errors.Is(err, recaptcha.ErrUnreachable) {
		t.Errorf("unreachable: %v", err)
	}
}
