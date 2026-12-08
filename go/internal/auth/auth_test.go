package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestPasswords(t *testing.T) {
	h, err := HashPassword("secret", bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidPassword(h, "secret") || ValidPassword(h, "other") || ValidPassword("", "secret") || ValidPassword(h, "") {
		t.Error("ValidPassword")
	}
	if len(AuthenticatableSalt(h)) != 29 || !strings.HasPrefix(h, AuthenticatableSalt(h)) {
		t.Error("AuthenticatableSalt")
	}
	if _, err := HashPassword(strings.Repeat("x", 73), bcrypt.MinCost); err == nil {
		t.Error("over-long password accepted")
	}
	if BcryptCost < 11 {
		t.Error("bcrypt cost must be at least 11")
	}
}

func TestResetTokens(t *testing.T) {
	k := NewKeys([]byte("secret"))
	raw, digest, err := k.NewResetToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 20 || digest == raw || k.ResetTokenDigest(raw) != digest {
		t.Error("reset token digest")
	}
	if NewKeys([]byte("other")).ResetTokenDigest(raw) == digest {
		t.Error("digest must depend on the secret")
	}
	now := time.Now()
	sent := now.Add(-5 * time.Hour)
	old := now.Add(-7 * time.Hour)
	if !ResetPeriodValid(&sent, now) || ResetPeriodValid(&old, now) || ResetPeriodValid(nil, now) {
		t.Error("ResetPeriodValid (6 hours)")
	}
}

func TestRememberCookie(t *testing.T) {
	k := NewKeys([]byte("secret"))
	now := time.Now().UTC()
	v, err := k.RememberCookieValue(42, "salt", now)
	if err != nil {
		t.Fatal(err)
	}
	id, tok, at, ok := k.ParseRememberCookie(v)
	if !ok || id != 42 || tok != "salt" || at.Sub(now).Abs() > time.Millisecond {
		t.Fatalf("parse: %v %d %q %v", ok, id, tok, at)
	}
	if _, _, _, ok := k.ParseRememberCookie(v + "x"); ok {
		t.Error("tampered cookie accepted")
	}
	created := now.Add(-time.Minute)
	if !RememberValid(&created, "salt", tok, at, now) {
		t.Error("valid cookie refused")
	}
	if RememberValid(nil, "salt", tok, at, now) || RememberValid(&created, "other", tok, at, now) ||
		RememberValid(&created, "salt", tok, at, now.Add(RememberFor+time.Second)) || RememberValid(&created, "", "", at, now) {
		t.Error("invalid cookie accepted")
	}
}

func TestLocalPath(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://emma.example/x", nil)
	tests := map[string]string{
		"/account/list_all":                    "/account/list_all",
		"http://emma.example/account/show/1?a": "/account/show/1?a",
		"https://evil.example/":                "",
		"//evil.example/":                      "",
		`/\evil.example`:                       "",
		"javascript:alert(1)":                  "",
		"relative":                             "",
	}
	for in, want := range tests {
		if got := LocalPath(r, in); got != want {
			t.Errorf("LocalPath(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestSessionUserID(t *testing.T) {
	id, salt, ok := sessionUserID([]any{[]any{int64(5)}, "s"})
	if !ok || id != 5 || salt != "s" {
		t.Error("decode")
	}
	if _, _, ok := sessionUserID("bogus"); ok {
		t.Error("bogus accepted")
	}
}
